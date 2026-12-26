package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

func TestOrganizationTranslationOnlyWorker(t *testing.T) {
	a := governanceTestApp(t)
	ids, _ := seedTopicMovies(t, a, 20)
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
		var req struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var batch translationBatch
		raw := strings.TrimSuffix(strings.TrimPrefix(req.Messages[1].Content, "<source>"), "</source>")
		if err := json.Unmarshal([]byte(raw), &batch); err != nil || len(batch.Items) != 10 {
			t.Error("expected ten titles")
			return
		}
		for i := range batch.Items {
			batch.Items[i] = translationItem{strconv.Itoa(i + 1), "Translated title"}
		}
		content, _ := json.Marshal(batch)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(content)}}}})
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
	if err != nil || job.Status != "completed" || job.Succeeded != 20 || calls.Load() != 2 {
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

func TestOrganizationTranslationMissingFieldFallsBackAlone(t *testing.T) {
	a := governanceTestApp(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		content := `{"items":[{"id":"2","text":"second"}]}`
		if calls == 2 {
			var req struct{ Messages []llm.ChatMessage }
			_ = json.NewDecoder(r.Body).Decode(&req)
			if !strings.Contains(req.Messages[1].Content, "source-a") {
				t.Error("retried wrong field")
			}
			content = "first"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	inputs := []storage.OrganizationTranslationInput{{Available: true, Kind: "summary", Source: "source-a"}, {Available: true, Kind: "summary", Source: "source-b"}}
	results := a.translateOrganizationWindow(context.Background(), inputs, "en")
	if calls != 2 || results[0].text != "first" || results[1].text != "second" {
		t.Fatal(calls, results)
	}
}

func TestOrganizationTranslationCacheAndManualOverride(t *testing.T) {
	a := governanceTestApp(t)
	ctx := context.Background()
	ids, _ := seedTopicMovies(t, a, 3)
	for _, id := range ids {
		if err := a.store.SaveMovieMetadata(ctx, scraper.Metadata{MovieID: id, Title: "Same", Summary: "Same"}); err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "Localized"}}}})
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	run := func(id, locale string, movies []string, force bool, fields []string, expected, reused, failed int) {
		t.Helper()
		calls.Store(0)
		if _, err := a.store.CreateSelectedOrganization(ctx, id, contracts.TagOrganizationRequest{RequestID: id, MovieIDs: movies, Tasks: fields, ForceRefresh: force}, locale); err != nil {
			t.Fatal(err)
		}
		a.runTagOrganization(ctx, id)
		job, err := a.store.GetTagOrganization(ctx, id)
		if err != nil || job.Processed != len(movies) || job.Failed != failed || int(calls.Load()) != expected || job.ReusedTranslations != reused {
			t.Fatalf("%+v calls=%d err=%v", job, calls.Load(), err)
		}
	}
	both := []string{"title", "summary"}
	title := []string{"title"}
	run("initial", "en", ids[:2], false, both, 2, 2, 0)
	a = &App{cfg: a.cfg, store: a.store}
	preview, err := a.PreviewTagOrganization(ctx, contracts.TagOrganizationRequest{Scope: "selected", Locale: "en", MovieIDs: ids})
	if err != nil || preview.Title != 3 || preview.Summary != 3 || preview.Tags != 0 || calls.Load() != 2 {
		t.Fatal(preview, err)
	}
	run("third", "en", ids[2:], false, both, 0, 2, 0)
	run("warm", "en", ids, false, both, 0, 6, 0)
	run("locale", "ja", ids, false, title, 1, 2, 0)
	run("force", "ja", ids[:1], true, title, 1, 0, 0)
	if err := a.store.PatchMovieUserPrefs(ctx, ids[0], contracts.PatchMovieInput{UserTitleSet: true, UserTitle: "Keep this edit"}); err != nil {
		t.Fatal(err)
	}
	protectedPreview, err := a.PreviewTagOrganization(ctx, contracts.TagOrganizationRequest{Scope: "selected", Locale: "ja", MovieIDs: ids[:1]})
	if err != nil || protectedPreview.ProtectedTitle != 1 {
		t.Fatalf("expected protectedTitle=1, got %+v err=%v", protectedPreview, err)
	}
	run("edited", "ja", ids[:1], false, title, 0, 0, 1)
	editedItems, err := a.store.TagOrganizationItems(ctx, "edited", false, 10, 0)
	if err != nil || len(editedItems) != 1 || editedItems[0].Reason != "TRANSLATION_FIELD_PROTECTED" || len(editedItems[0].Translations) != 1 || editedItems[0].Translations[0].Reason != "TRANSLATION_FIELD_PROTECTED" {
		t.Fatalf("expected TRANSLATION_FIELD_PROTECTED, got %+v err=%v", editedItems, err)
	}
	detail, err := a.GetMovieDetail(ctx, ids[0])
	if err != nil || detail.Title != "Keep this edit" {
		t.Fatal("manual edit overwritten", err)
	}
	if err = a.store.SetMovieFieldProtection(ctx, ids[0], "title", "unlock"); err != nil {
		t.Fatal(err)
	}
	unlockedPreview, err := a.PreviewTagOrganization(ctx, contracts.TagOrganizationRequest{Scope: "selected", Locale: "ja", MovieIDs: ids[:1]})
	if err != nil || unlockedPreview.ProtectedTitle != 0 {
		t.Fatalf("expected protectedTitle=0 after unlock, got %+v err=%v", unlockedPreview, err)
	}
	run("unlocked", "ja", ids[:1], false, title, 0, 1, 0)
}
