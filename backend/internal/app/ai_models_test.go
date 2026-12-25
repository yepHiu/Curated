package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

func TestAIProviderListsDraftModels(t *testing.T) {
	a := &App{cfg: config.Default()}
	a.cfg.AIProvider.APIKey = "saved"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Error("expected GET")
		}
		if r.URL.Path == "/v1/models" {
			if r.Header.Get("Authorization") != "Bearer draft" {
				t.Error("missing draft key")
			}
			ioBody := []byte(`{"data":[{"id":"z"},{"id":" a "},{"id":"z"},{"id":""}]}`)
			_, _ = w.Write(ioBody)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("used stored key")
		}
		if r.URL.Path == "/bad/models" {
			_, _ = w.Write([]byte("not JSON"))
			return
		}
		http.Error(w, "private upstream message", 401)
	}))
	defer server.Close()
	got := a.ListAIModels(context.Background(), contracts.AIModelsRequest{BaseURL: server.URL + "/v1/", APIKey: "draft"})
	if !slices.Equal(got.Models, []string{"a", "z"}) {
		t.Fatalf("catalog: %+v", got)
	}
	for base, want := range map[string]string{server.URL: "authentication", server.URL + "/bad": "invalid_response", "file:///bad": "configuration"} {
		if got := a.ListAIModels(context.Background(), contracts.AIModelsRequest{BaseURL: base}); got.ErrorCode != want {
			t.Errorf("got %+v, want %s", got, want)
		}
	}
}
