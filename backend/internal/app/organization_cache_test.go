package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

func TestTagOrganizationCacheLifecycle(t *testing.T) {
	ctx := context.Background()
	a := governanceTestApp(t)
	ids, _ := seedTopicMovies(t, a, 20)
	var count atomic.Int64
	topicFixtureProvider(t, a, func(bool) { count.Add(1) })
	run := func(id string, force bool, wantHits int, wantCalls int64) {
		t.Helper()
		count.Store(0)
		_, err := a.store.CreateSelectedOrganization(ctx, id, contracts.TagOrganizationRequest{RequestID: id, MovieIDs: ids, ForceRefresh: force}, "en")
		if err != nil {
			t.Fatal(err)
		}
		a.runTagOrganization(ctx, id)
		job, err := a.store.GetTagOrganization(ctx, id)
		if err != nil || job.Status != "completed" || job.ReusedTags != wantHits || count.Load() != wantCalls || job.Succeeded != 20 {
			t.Fatalf("job=%+v calls=%d err=%v", job, count.Load(), err)
		}
	}
	run("initial", false, 0, 3)
	a = &App{cfg: a.cfg, store: a.store}
	preview, err := a.PreviewTagOrganization(ctx, contracts.TagOrganizationRequest{Scope: "selected", Locale: "en", MovieIDs: ids})
	if err != nil || preview.Tags != 20 || count.Load() != 3 {
		t.Fatal(preview, err)
	}
	run("warm", false, 20, 0)
	items, err := a.store.TagOrganizationItems(ctx, "warm", false, 20, 0)
	if err != nil || len(items) != 20 || len(items[0].Evidence) != 1 {
		t.Fatal("lost evidence", err)
	}
	if err = a.store.PatchMovieUserPrefs(ctx, ids[0], contracts.PatchMovieInput{UserTagsSet: true, UserTags: []string{"Personal"}}); err != nil {
		t.Fatal(err)
	}
	if err = a.store.PatchMovieUserPrefs(ctx, ids[1], contracts.PatchMovieInput{MetadataTagsSet: true, MetadataTags: []string{"Theme", "New"}}); err != nil {
		t.Fatal(err)
	}
	run("changed", false, 18, 2)
	v, _ := a.store.TopicMovieInput(ctx, ids[0])
	if len(v.UserTags) != 1 || v.UserTags[0] != "Personal" {
		t.Fatal(v)
	}
	run("forced", true, 0, 3)
	a.cfg.AIProvider.Model = "other"
	run("model", false, 0, 3)
	if err = a.store.SaveTopicVocabulary(ctx, []storage.TopicDefinition{{Name: "Another"}}); err != nil {
		t.Fatal(err)
	}
	run("vocabulary", false, 0, 3)
}
func TestTagOrganizationCacheInvalidatedDuringVocabulary(t *testing.T) {
	ctx := context.Background()
	a := governanceTestApp(t)
	ids, _ := seedTopicMovies(t, a, 2)
	var first atomic.Bool
	first.Store(true)
	scaleTopicProvider(t, a, func(vocabulary bool, source topicScaleRequest) (any, int) {
		if vocabulary {
			name := "Theme"
			if !first.Swap(false) {
				name = "More"
				if len(source.Movies) != 1 {
					t.Error("replayed cached input during vocabulary")
				}
			}
			return map[string]any{"topics": []storage.TopicDefinition{{Name: name}}}, 200
		}
		return scaleTopicClassification(source), 200
	})
	for i, id := range []string{"one", "two"} {
		if _, err := a.store.CreateTagOrganization(ctx, id, id, "manual", "en", ids[:i+1]); err != nil {
			t.Fatal(err)
		}
		a.runTagOrganization(ctx, id)
		job, err := a.store.GetTagOrganization(ctx, id)
		if err != nil || job.Succeeded != i+1 || job.ReusedTags != 0 {
			t.Fatal(job, err)
		}
	}
}

// Count actual HTTP requests for distinct fields, including the first cold job.
func TestOrganizationMixedCacheAndRefresh(t *testing.T) {
	ctx := context.Background()
	a := governanceTestApp(t)
	const n = 60
	ids, _ := seedTopicMovies(t, a, n)
	for i, id := range ids {
		if err := a.store.SaveMovieMetadata(ctx, scraper.Metadata{MovieID: id, Title: fmt.Sprintf("Title %d", i), Summary: fmt.Sprintf("Summary %d", i), Tags: []string{"Theme"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.store.SaveTopicVocabulary(ctx, []storage.TopicDefinition{{Name: "Theme"}}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 {
			t.Error("bad request")
			return
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(req.Messages[1].Content, "<source>"), "</source>")
		var result any
		switch {
		case strings.Contains(req.Messages[0].Content, "vocabulary v"):
			result = map[string]any{"topics": []any{}}
		case strings.Contains(req.Messages[0].Content, "classification v"):
			var source topicScaleRequest
			if err := json.Unmarshal([]byte(raw), &source); err != nil {
				t.Error(err)
				return
			}
			result = scaleTopicClassification(source)
		default:
			var batch translationBatch
			if err := json.Unmarshal([]byte(raw), &batch); err != nil || len(batch.Items) < 2 {
				t.Error("unexpected single translation")
				return
			}
			for i := range batch.Items {
				batch.Items[i].Text = "Translated " + batch.Items[i].Text
			}
			result = batch
		}
		content, _ := json.Marshal(result)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}}}})
	}))
	defer srv.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: srv.URL, Model: "fixture"}
	run := func(id string, force bool, want int64, hits int) {
		t.Helper()
		calls.Store(0)
		req := contracts.TagOrganizationRequest{MovieIDs: ids, RequestID: id, ForceRefresh: force, Tasks: []string{"tags", "title", "summary"}}
		if _, err := a.store.CreateSelectedOrganization(ctx, id, req, "en"); err != nil {
			t.Fatal(err)
		}
		a.runTagOrganization(ctx, id)
		job, err := a.store.GetTagOrganization(ctx, id)
		t.Logf("%s calls=%d tags=%d fields=%d", id, calls.Load(), job.ReusedTags, job.ReusedTranslations)
		if err != nil || job.Succeeded != n || job.Status != "completed" || job.ReusedTags != hits || job.ReusedTranslations != hits*2 || calls.Load() != want {
			t.Fatal(job, err)
		}
	}
	run("cold", false, 29, 0)
	run("warm", false, 0, n)
	run("force", true, 29, 0)
}
