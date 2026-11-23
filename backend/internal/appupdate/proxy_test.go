package appupdate

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/proxyenv"
	"go.uber.org/zap"
)

func TestUpdateClientUsesChangedProxyWithoutRestart(t *testing.T) {
	t.Cleanup(func() { proxyenv.Sync(config.ProxyConfig{}, nil) })
	service := NewService(nil, zap.NewNop())
	defer service.httpClient.CloseIdleConnections()
	for _, label := range []string{"first", "second"} {
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, label) }))
		proxyenv.Sync(config.ProxyConfig{Mode: "manual", URL: proxy.URL}, nil)
		resp, err := service.httpClient.Get("http://github-update.invalid/releases/latest")
		if err != nil {
			proxy.Close()
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		proxy.Close()
		if string(body) != label {
			t.Fatalf("stale update proxy: %s", body)
		}
	}
}
