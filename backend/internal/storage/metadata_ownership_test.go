package storage

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
)

func TestMetadataOwnership_ProtectClearUnlockAndAllNineFields(t *testing.T) {
	ctx := context.Background()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "scan-1",
		Path:     filepath.Join(t.TempDir(), "ABC-101.mp4"),
		FileName: "ABC-101.mp4",
		Number:   "ABC-101",
	})
	if err != nil {
		t.Fatalf("persist movie: %v", err)
	}
	movieID := outcome.MovieID

	// Initial scrape writes all 9 fields.
	err = store.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{
		BatchID:     "batch-1",
		TriggerKind: "scan",
		TaskID:      "t-1",
	}, scraper.Metadata{
		MovieID:        movieID,
		Number:         "ABC-101",
		Title:          "Scraped Title 1",
		Studio:         "Studio A",
		Summary:        "Summary 1",
		ReleaseDate:    "2026-01-01",
		RuntimeMinutes: 120,
		Director:       "Director A",
		Rating:         4.2,
		Tags:           []string{"Drama", "SciFi"},
		Actors:         []string{"Actor A"},
		Provider:       "mocksrc",
	})
	if err != nil {
		t.Fatalf("initial scrape: %v", err)
	}

	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("get detail: %v", err)
	}
	if len(detail.FieldProvenance) != len(contracts.MovieTrackedMetadataFields) {
		t.Fatalf("expected %d provenance rows, got %d", len(contracts.MovieTrackedMetadataFields), len(detail.FieldProvenance))
	}

	// Manually clear title (protected empty), confirm director, manually edit tags & actors.
	if err := store.SetMovieFieldProtection(ctx, movieID, "title", "clear"); err != nil {
		t.Fatalf("clear title: %v", err)
	}
	if err := store.SetMovieFieldProtection(ctx, movieID, "director", "confirm"); err != nil {
		t.Fatalf("confirm director: %v", err)
	}
	if err := store.PatchMovieUserPrefs(ctx, movieID, contracts.PatchMovieInput{
		MetadataTagsSet: true,
		MetadataTags:    []string{"MyTag"},
		ActorsSet:       true,
		Actors:          []string{"Manual Actor"},
	}); err != nil {
		t.Fatalf("patch tags/actors: %v", err)
	}

	// Re-scrape with brand new values for every field.
	err = store.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{
		BatchID:     "batch-2",
		TriggerKind: "manual_refresh",
		TaskID:      "t-2",
	}, scraper.Metadata{
		MovieID:        movieID,
		Number:         "ABC-101",
		Title:          "Scraped Title 2",
		Studio:         "Studio B",
		Summary:        "Summary 2",
		ReleaseDate:    "2026-06-15",
		RuntimeMinutes: 140,
		Director:       "Director B",
		Rating:         4.9,
		Tags:           []string{"NewScrapedTag"},
		Actors:         []string{"Scraped Actor B"},
		Provider:       "mocksrc2",
	})
	if err != nil {
		t.Fatalf("second scrape: %v", err)
	}

	after, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("get detail after rescrape: %v", err)
	}
	// Protected fields kept (including intentionally cleared title!).
	if after.Title != "" {
		t.Fatalf("expected cleared title to stay empty, got %q", after.Title)
	}
	if after.Director != "Director A" {
		t.Fatalf("expected confirmed director to stay Director A, got %q", after.Director)
	}
	if !slices.Equal(after.Tags, []string{"MyTag"}) {
		t.Fatalf("expected protected metadata tags [MyTag], got %v", after.Tags)
	}
	if !slices.Equal(after.Actors, []string{"Manual Actor"}) {
		t.Fatalf("expected protected actors [Manual Actor], got %v", after.Actors)
	}
	// Unprotected fields updated.
	if after.Studio != "Studio B" || after.Summary != "Summary 2" || after.ReleaseDate != "2026-06-15" || after.RuntimeMinutes != 140 || after.MetadataRating != 4.9 {
		t.Fatalf("unexpected unprotected field values: studio=%q summary=%q date=%q rt=%d rating=%v",
			after.Studio, after.Summary, after.ReleaseDate, after.RuntimeMinutes, after.MetadataRating)
	}

	// Verify batch-2 recorded 4 protected skips and 5 applied updates.
	batch, err := store.GetMetadataScrapeBatch(ctx, "batch-2")
	if err != nil {
		t.Fatalf("get batch-2: %v", err)
	}
	if batch.Batch.AppliedCount != 5 || batch.Batch.SkippedCount != 4 {
		t.Fatalf("unexpected batch-2 counts: applied=%d skipped=%d", batch.Batch.AppliedCount, batch.Batch.SkippedCount)
	}

	// Unlock title only; director/tags/actors stay protected.
	if err := store.SetMovieFieldProtection(ctx, movieID, "title", "unlock"); err != nil {
		t.Fatalf("unlock title: %v", err)
	}
	if err := store.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{BatchID: "batch-3"}, scraper.Metadata{
		MovieID: movieID, Number: "ABC-101", Title: "Scraped Title 3", Director: "Director C", Provider: "mocksrc3",
	}); err != nil {
		t.Fatalf("third scrape: %v", err)
	}
	final, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("get detail final: %v", err)
	}
	if final.Title != "Scraped Title 3" {
		t.Fatalf("expected unlocked title to update to Scraped Title 3, got %q", final.Title)
	}
	if final.Director != "Director A" {
		t.Fatalf("expected director to remain protected, got %q", final.Director)
	}
}

func TestMetadataScrapeUndo_ConflictDetectionIncludingSameValueEditAndIdempotency(t *testing.T) {
	ctx := context.Background()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "undo.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID: "scan-1", Path: filepath.Join(t.TempDir(), "ABC-202.mp4"), FileName: "ABC-202.mp4", Number: "ABC-202",
	})
	if err != nil {
		t.Fatalf("persist movie: %v", err)
	}
	movieID := outcome.MovieID

	if err := store.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{BatchID: "base"}, scraper.Metadata{
		MovieID: movieID, Number: "ABC-202", Title: "Old Title", Studio: "Old Studio", Summary: "Old Summary",
		Tags: []string{"OldTag"}, Actors: []string{"OldActor"}, Provider: "p1",
	}); err != nil {
		t.Fatalf("base scrape: %v", err)
	}

	// Scrape batch updates studio and summary.
	if err := store.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{BatchID: "to-undo"}, scraper.Metadata{
		MovieID: movieID, Number: "ABC-202", Title: "Old Title", Studio: "New Studio", Summary: "New Summary",
		Tags: []string{"NewTag"}, Actors: []string{"OldActor"}, Provider: "p2",
	}); err != nil {
		t.Fatalf("to-undo scrape: %v", err)
	}

	// Simulate manual edit on studio (and even back to "New Studio"!) -> revision bumps, undo must detect conflict.
	if err := store.PatchMovieUserPrefs(ctx, movieID, contracts.PatchMovieInput{UserStudioSet: true, UserStudio: "Manual Studio"}); err != nil {
		t.Fatalf("manual studio edit 1: %v", err)
	}
	if err := store.PatchMovieUserPrefs(ctx, movieID, contracts.PatchMovieInput{UserStudioSet: true, UserStudio: "New Studio"}); err != nil {
		t.Fatalf("manual studio edit 2: %v", err)
	}

	res, err := store.RevertMetadataScrapeChanges(ctx, "to-undo", nil)
	if err != nil {
		t.Fatalf("revert batch: %v", err)
	}
	if res.RevertedCount != 2 || res.ConflictSkippedCount != 1 {
		t.Fatalf("expected 2 reverted (summary, metadata_tags) and 1 conflict (studio), got %+v", res)
	}

	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("get detail: %v", err)
	}
	if detail.Summary != "Old Summary" {
		t.Fatalf("expected summary reverted to Old Summary, got %q", detail.Summary)
	}
	if !slices.Equal(detail.Tags, []string{"OldTag"}) {
		t.Fatalf("expected metadata tags reverted to [OldTag], got %v", detail.Tags)
	}
	if detail.Studio != "New Studio" {
		t.Fatalf("expected conflicted studio kept as New Studio, got %q", detail.Studio)
	}

	// Repeat undo must be idempotent.
	res2, err := store.RevertMetadataScrapeChanges(ctx, "to-undo", nil)
	if err != nil {
		t.Fatalf("repeat revert: %v", err)
	}
	if res2.RevertedCount != 0 || res2.AlreadyRevertedCount != 2 || res2.ConflictSkippedCount != 1 {
		t.Fatalf("unexpected repeat revert result: %+v", res2)
	}
}
