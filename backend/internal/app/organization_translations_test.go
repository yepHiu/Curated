package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/config"
)

func TestOrganizationTranslationOnlyWorker(t *testing.T) {
	a := governanceTestApp(t)
	ids, _ := seedTopicMovies(t, a, 2)
	ctx := context.Background()
	var calls atomic.Int64
	bothStarted := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 2 {
			close(bothStarted)
		}
		select {
		case <-bothStarted:
		case <-time.After(5 * time.Second):
			t.Error("independent model calls did not overlap")
			http.Error(w, "timed out", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "Translated title"}}}})
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "translation-fixture"}
	a.cfg.AIGovernance.WritePerMinute = 10000
	id, err := a.store.CreateTagOrganization(ctx, "translate-only", "translate-only", "manual", "en", ids, "title")
	if err != nil {
		t.Fatal(err)
	}
	a.runTagOrganization(ctx, id)
	job, err := a.GetTagOrganization(ctx, id)
	if err != nil || job.Status != "completed" || job.Succeeded != 2 || calls.Load() != 2 {
		t.Fatalf("job %+v calls %d error %v", job, calls.Load(), err)
	}
	for _, mid := range ids {
		detail, err := a.GetMovieDetail(ctx, mid)
		if err != nil || detail.Title != "Translated title" {
			t.Fatalf("detail %+v %v", detail, err)
		}
	}
	a.runTagOrganization(ctx, id)
	if calls.Load() != 2 {
		t.Fatal("completed translations repeated")
	}
}

// Preserve the field checkpoint when the provider fails, then resume the same job.
func TestOrganizationProviderFailureCanResume(t *testing.T) {
	a := governanceTestApp(t)
	ids, _ := seedTopicMovies(t, a, 1)
	ctx := context.Background()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "Translated"}}}})
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	id, err := a.store.CreateTagOrganization(ctx, "provider-retry", "provider-retry", "manual", "en", ids, "title")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("provider unavailable", func(t *testing.T) {
		a.runTagOrganization(ctx, id)
		job, err := a.GetTagOrganization(ctx, id)
		if err != nil || job.Status != "blocked" || job.Error != "AI_ORGANIZATION_PROVIDER_FAILED" || job.Processed != 0 || calls.Load() != 1 {
			t.Fatalf("job=%+v calls=%d err=%v", job, calls.Load(), err)
		}
	})
	if err := a.store.RetryTagOrganization(ctx, id); err != nil {
		t.Fatal(err)
	}
	a.runTagOrganization(ctx, id)
	job, err := a.GetTagOrganization(ctx, id)
	if err != nil || job.Status != "completed" || calls.Load() != 2 {
		t.Fatalf("job=%+v calls=%d err=%v", job, calls.Load(), err)
	}
}
