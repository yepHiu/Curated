package proxyenv

import (
	"context"
	"golang.org/x/sys/windows"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsSystemProxyConfigurationRead(t *testing.T) {
	var cfg windowsProxyConfig
	ok, _, err := getIEProxy.Call(uintptr(unsafe.Pointer(&cfg)))
	defer freeWindowsString(cfg.AutoConfigURL)
	defer freeWindowsString(cfg.Proxy)
	defer freeWindowsString(cfg.Bypass)
	if ok == 0 {
		t.Fatalf("read current account's system proxy: %v", err)
	}
}

func TestWindowsNativePACResolution(t *testing.T) {
	pac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Write([]byte(`function FindProxyForURL(url, host) { if (host === "direct.example") return "DIRECT"; return "PROXY 127.0.0.1:7897"; }`))
	}))
	defer pac.Close()
	pacURL, err := windows.UTF16PtrFromString(pac.URL + "/proxy.pac")
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"proxy.example", "direct.example"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
		got, err := resolveWindowsAutoProxy(req, windowsProxyConfig{AutoConfigURL: pacURL})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if host == "direct.example" {
			if got != nil {
				t.Fatalf("DIRECT returned %v", got)
			}
		} else if got == nil || got.String() != "http://127.0.0.1:7897" {
			t.Fatalf("PAC returned %v", got)
		}
	}
}
