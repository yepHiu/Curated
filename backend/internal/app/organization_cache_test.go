package app

import (
	"context"
	"sync/atomic"
	"testing"

	"curated-backend/internal/contracts"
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
