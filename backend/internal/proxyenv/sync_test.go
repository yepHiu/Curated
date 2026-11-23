package proxyenv

import (
	"curated-backend/internal/config"
	"errors"
	"net/http"
	"net/url"
	"testing"
)

func TestPolicyModesAndLiveChanges(t *testing.T) {
	old := activeProxy.Load()
	oldSystem := systemResolver
	t.Cleanup(func() { activeProxy.Store(old); systemResolver = oldSystem })
	req, _ := http.NewRequest("GET", "https://api.github.com/releases", nil)
	t.Setenv("HTTPS_PROXY", "http://stale.invalid:9999")
	for _, cfg := range []config.ProxyConfig{
		{Enabled: true, URL: "https://127.0.0.1:7897", Username: "user", Password: "secret"},
		{Mode: "manual", URL: "http://127.0.0.1:7898"},
	} {
		Sync(cfg, nil)
		got, err := ProxyFromEnvironment(req)
		want, _ := buildProxyURL(cfg)
		if err != nil || got.String() != want.String() {
			t.Fatalf("proxy = %v, %v", got, err)
		}
	}
	Sync(config.ProxyConfig{Mode: "direct", Enabled: true, URL: "http://stale:7897"}, nil)
	if got, err := ProxyFromEnvironment(req); got != nil || err != nil {
		t.Fatalf("direct = %v, %v", got, err)
	}
	port := "7890"
	systemResolver = func(*http.Request) (*url.URL, error) { return url.Parse("http://127.0.0.1:" + port) }
	Sync(config.ProxyConfig{Mode: "system"}, nil)
	for _, next := range []string{"7890", "7891"} {
		port = next
		got, err := ProxyFromEnvironment(req)
		if err != nil || got.Port() != next {
			t.Fatalf("system proxy = %v, %v", got, err)
		}
	}
	systemResolver = func(*http.Request) (*url.URL, error) { return nil, errors.New("PAC failed") }
	if _, err := ProxyFromEnvironment(req); err == nil {
		t.Fatal("must not silently bypass failed PAC")
	}
	req, _ = http.NewRequest("GET", "http://localhost:8080", nil)
	if got, err := ProxyFromEnvironment(req); err != nil || got != nil {
		t.Fatalf("loopback = %v %v", got, err)
	}
}

func TestDraftDoesNotChangeSavedPolicy(t *testing.T) {
	old := activeProxy.Load()
	t.Cleanup(func() { activeProxy.Store(old) })
	Sync(config.ProxyConfig{Mode: "manual", URL: "http://127.0.0.1:7897"}, nil)
	draft, err := NewHTTPClientForProxy(config.ProxyConfig{Mode: "direct"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", "https://example.com", nil)
	got, err := draft.Transport.(*http.Transport).Proxy(req)
	if got != nil || err != nil {
		t.Fatalf("draft = %v %v", got, err)
	}
	saved, err := ProxyFromEnvironment(req)
	if err != nil || saved.Port() != "7897" {
		t.Fatalf("saved policy changed: %v %v", saved, err)
	}
}

func TestProxyCredentialsAndLoopbackNormalization(t *testing.T) {
	for _, tc := range []struct {
		cfg  config.ProxyConfig
		want string
	}{
		{config.ProxyConfig{Enabled: true, URL: "https://127.0.0.1:7897"}, "http://127.0.0.1:7897"},
		{config.ProxyConfig{Enabled: true, URL: "http://127.0.0.1:7897", Username: "user", Password: "secret"}, "http://user:secret@127.0.0.1:7897"},
		{config.ProxyConfig{Enabled: true, URL: "http://a:b@127.0.0.1:7897", Username: "ignored"}, "http://a:b@127.0.0.1:7897"},
	} {
		got, err := buildProxyURL(tc.cfg)
		if err != nil || got.String() != tc.want {
			t.Fatalf("got %v %v", got, err)
		}
	}
}
