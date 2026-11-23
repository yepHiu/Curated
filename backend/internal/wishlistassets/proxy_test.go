package wishlistassets

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSystemDirectResultRetainsImageIPGuard(t *testing.T) {
	base := &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return nil, nil }}
	guard := &imageTransport{base: base}
	request, _ := http.NewRequest("GET", "http://127.0.0.1/image.jpg", nil)
	_, err := guard.RoundTrip(request)
	if err == nil || !strings.Contains(err.Error(), "private image address") {
		t.Fatalf("system DIRECT bypassed image guard: %v", err)
	}
}

func TestSystemProxyCanUseConfiguredLocalProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "image") }))
	defer upstream.Close()
	proxyURL, _ := url.Parse(upstream.URL)
	base := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	guard := &imageTransport{base: base}
	request, _ := http.NewRequest("GET", "http://public-image.invalid/image.jpg", nil)
	response, err := guard.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if string(body) != "image" {
		t.Fatalf("proxy response %s", body)
	}
}
