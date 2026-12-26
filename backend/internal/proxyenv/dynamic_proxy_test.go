package proxyenv

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/config"
)

// TestDynamicProxyEnvironment 确保修改代理后下一次查询立即读取新值。
func TestDynamicProxyEnvironment(t *testing.T) {
	old := activeProxy.Swap(nil)
	t.Cleanup(func() { activeProxy.Store(old) })
	t.Setenv("NO_PROXY", "")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	request, _ := http.NewRequest(http.MethodGet, "https://javten.com/search", nil)
	first, err := ProxyFromEnvironment(request)
	if err != nil || first == nil || first.Port() != "7890" {
		t.Fatalf("first proxy %v %v", first, err)
	}
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7891")
	second, err := ProxyFromEnvironment(request)
	if err != nil || second == nil || second.Port() != "7891" {
		t.Fatalf("stale proxy %v %v", second, err)
	}
}

func TestSyncClosesIdleConnectionsAndSwitchesDynamicTransport(t *testing.T) {
	old := activeProxy.Load()
	t.Cleanup(func() { Sync(func() config.ProxyConfig {
		if old != nil {
			return *old
		}
		return config.ProxyConfig{Mode: config.ProxyModeDirect}
	}(), nil) })

	var hitsA, hitsB, hitsDirect atomic.Int32
	makeProxy := func(counter *atomic.Int32, label string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counter.Add(1)
			_, _ = io.WriteString(w, label)
		}))
	}
	proxyA := makeProxy(&hitsA, "proxy-a")
	defer proxyA.Close()
	proxyB := makeProxy(&hitsB, "proxy-b")
	defer proxyB.Close()
	direct := makeProxy(&hitsDirect, "direct")
	defer direct.Close()

	tr := DynamicTransport()
	origDial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "target.invalid:80" {
			addr = direct.Listener.Addr().String()
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	t.Cleanup(func() { tr.DialContext = origDial; tr.CloseIdleConnections() })

	client := &http.Client{Transport: tr, Timeout: 3 * time.Second}
	fetch := func(want string) {
		t.Helper()
		resp, err := client.Get("http://target.invalid/image.jpg")
		if err != nil {
			t.Fatalf("request failed (want %s): %v", want, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != want {
			t.Fatalf("routed to %q, want %q", string(body), want)
		}
	}

	Sync(config.ProxyConfig{Mode: config.ProxyModeManual, URL: proxyA.URL}, nil)
	fetch("proxy-a")
	Sync(config.ProxyConfig{Mode: config.ProxyModeManual, URL: proxyB.URL}, nil)
	fetch("proxy-b")
	Sync(config.ProxyConfig{Mode: config.ProxyModeDirect}, nil)
	fetch("direct")
	Sync(config.ProxyConfig{Mode: config.ProxyModeManual, URL: proxyA.URL}, nil)
	fetch("proxy-a")

	if hitsA.Load() != 2 || hitsB.Load() != 1 || hitsDirect.Load() != 1 {
		t.Fatalf("unexpected hit counts: proxyA=%d proxyB=%d direct=%d", hitsA.Load(), hitsB.Load(), hitsDirect.Load())
	}
	t.Logf("G5 dynamic transport switch: proxyA=%d proxyB=%d direct=%d", hitsA.Load(), hitsB.Load(), hitsDirect.Load())
}
