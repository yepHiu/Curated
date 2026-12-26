package proxyenv

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

var bridgeOnce sync.Once
var bridgeError error

// StartLegacyBridge gives SDK clients that cache ProxyFromEnvironment one stable
// process-local endpoint. The endpoint resolves the current Server policy per
// request, including PAC destinations. It is never exposed on the LAN and requires
// a random process credential. It lives for the lifetime of the Server process.
func StartLegacyBridge() error {
	bridgeOnce.Do(func() {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			bridgeError = fmt.Errorf("start SDK proxy bridge: %w", err)
			return
		}
		token := make([]byte, 32)
		if _, err := rand.Read(token); err != nil {
			listener.Close()
			bridgeError = err
			return
		}
		password := hex.EncodeToString(token)
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = ProxyFromEnvironment
		// Install once, before SDK initialization. Live mode changes only swap policy.
		http.DefaultTransport = transport
		bridgeTransport.Store(transport)
		handler := legacyBridgeHandler(password, transport)
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10}
		go server.Serve(listener)
		bridgeURL := "http://curated:" + password + "@" + listener.Addr().String()
		for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
			_ = os.Setenv(key, bridgeURL)
		}
		// Bypass decisions belong to the selected mode, not an inherited NO_PROXY.
		for _, key := range []string{"NO_PROXY", "no_proxy"} {
			_ = os.Setenv(key, "localhost,127.0.0.1,::1")
		}
	})
	return bridgeError
}

func legacyBridgeHandler(password string, transport *http.Transport) http.Handler {
	credential := "Basic " + base64.StdEncoding.EncodeToString([]byte("curated:"+password))
	forward := &httputil.ReverseProxy{
		Director:  func(r *http.Request) { r.Header.Del("Proxy-Authorization") },
		Transport: transport,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Server outbound proxy failed", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(credential)) != 1 {
			w.Header().Set("Proxy-Authenticate", `Basic realm="Curated internal"`)
			http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
			return
		}
		if r.Method != http.MethodConnect {
			if (r.URL.Scheme != "http" && r.URL.Scheme != "https") || r.URL.Host == "" {
				http.Error(w, "invalid proxy request", 400)
				return
			}
			forward.ServeHTTP(w, r)
			return
		}
		if _, _, err := net.SplitHostPort(r.Host); err != nil {
			http.Error(w, "invalid tunnel target", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		upstream, err := dialTunnel(ctx, r.Host, transport.Proxy)
		if err != nil {
			http.Error(w, "Server outbound proxy failed", http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		client, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer client.Close()
		if _, err := buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if err := buffer.Flush(); err != nil {
			return
		}
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, buffer); upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		client.Close()
		<-done
	})
}

type bufferedConnection struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConnection) Read(p []byte) (int, error) { return c.reader.Read(p) }

func dialTunnel(ctx context.Context, address string, resolve func(*http.Request) (*url.URL, error)) (net.Conn, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+address, nil)
	if err != nil {
		return nil, err
	}
	u, err := resolve(r)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if u == nil {
		return dialer.DialContext(ctx, "tcp", address)
	}
	if u.Scheme == "socks5" || u.Scheme == "socks5h" {
		d, err := proxy.FromURL(u, dialer)
		if err != nil {
			return nil, err
		}
		return d.(proxy.ContextDialer).DialContext(ctx, "tcp", address)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported proxy protocol")
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	failed := true
	defer func() {
		if failed {
			conn.Close()
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if u.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		conn = tlsConn
	}
	request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: make(http.Header)}
	if u.User != nil {
		secret, _ := u.User.Password()
		request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+secret)))
	}
	if err := request.Write(conn); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		return nil, fmt.Errorf("upstream proxy CONNECT returned %d", response.StatusCode)
	}
	conn.SetDeadline(time.Time{})
	failed = false
	return &bufferedConnection{Conn: conn, reader: reader}, nil
}
