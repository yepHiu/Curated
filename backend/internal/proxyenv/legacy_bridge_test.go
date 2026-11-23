package proxyenv

import (
	"bufio"
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/config"
)

func TestLegacyBridgeSwitchesWithoutRecreatingClient(t *testing.T) {
	old := activeProxy.Load()
	oldResolver := systemResolver
	t.Cleanup(func() { activeProxy.Store(old); systemResolver = oldResolver })
	upstream := func(label string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Proxy-Authorization") != "" {
				t.Error("internal credentials leaked")
			}
			io.WriteString(w, label)
		}))
	}
	manual, system := upstream("manual"), upstream("system")
	defer manual.Close()
	defer system.Close()
	direct := upstream("direct")
	defer direct.Close()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = ProxyFromEnvironment
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "target.invalid:80" {
			address = direct.Listener.Addr().String()
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	defer tr.CloseIdleConnections()
	bridge := httptest.NewServer(legacyBridgeHandler("test-secret", tr))
	defer bridge.Close()
	proxyURL, _ := url.Parse(bridge.URL)
	proxyURL.User = url.UserPassword("curated", "test-secret")
	clientTransport := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	defer clientTransport.CloseIdleConnections()
	client := &http.Client{Transport: clientTransport, Timeout: 3 * time.Second}
	systemResolver = func(*http.Request) (*url.URL, error) { return url.Parse(system.URL) }
	for _, mode := range []string{"manual", "system", "direct", "manual"} {
		Sync(config.ProxyConfig{Mode: mode, URL: manual.URL}, nil)
		resp, err := client.Get("http://target.invalid/resource")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != mode {
			t.Fatalf("%s routed to %q", mode, body)
		}
	}
	request, _ := http.NewRequest("GET", bridge.URL, nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusProxyAuthRequired {
		t.Fatal("bridge allowed unauthenticated request")
	}
}

func TestLegacyConnectTunnelAndUpstreamAuth(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		io.Copy(conn, conn)
	}()
	// The fake upstream accepts CONNECT, checks credentials, and echoes tunnel data.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("upstream:secret"))
		if r.Method != "CONNECT" || r.Header.Get("Proxy-Authorization") != want {
			http.Error(w, "auth", 407)
			return
		}
		client, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer client.Close()
		buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		buffer.Flush()
		io.Copy(client, buffer)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	u.User = url.UserPassword("upstream", "secret")
	for _, proxyURL := range []*url.URL{nil, u} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conn, err := dialTunnel(ctx, listener.Addr().String(), func(*http.Request) (*url.URL, error) { return proxyURL, nil })
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		io.WriteString(conn, "hello\n")
		line, err := bufio.NewReader(conn).ReadString('\n')
		conn.Close()
		cancel()
		if err != nil || strings.TrimSpace(line) != "hello" {
			t.Fatalf("tunnel: %q %v", line, err)
		}
	}
}

func TestLegacyBridgeHTTPSConnect(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "encrypted response")
	}))
	defer target.Close()
	bridgeTransport := &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return nil, nil }}
	bridge := httptest.NewServer(legacyBridgeHandler("connect-secret", bridgeTransport))
	defer bridge.Close()
	proxyURL, _ := url.Parse(bridge.URL)
	proxyURL.User = url.UserPassword("curated", "connect-secret")
	client := target.Client()
	client.Timeout = 3 * time.Second
	transport := client.Transport.(*http.Transport)
	transport.Proxy = http.ProxyURL(proxyURL)
	transport.DisableKeepAlives = true
	defer client.CloseIdleConnections()
	response, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "encrypted response" {
		t.Fatalf("CONNECT response %q: %v", body, err)
	}
}
