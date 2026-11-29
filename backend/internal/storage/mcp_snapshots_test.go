package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
)

func openMCPSnapshotTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	if err := store.Migrate(context.Background()); err != nil {
		_ = store.Close()
		t.Fatalf("Migrate: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func seedMCPSnapshotFixtures(t *testing.T, store *SQLiteStore) (movieID, comicID, photoID, actorName string) {
	t.Helper()
	ctx := context.Background()
	movieID = "movie-snap-1"
	comicID = "comic-snap-1"
	photoID = "photo-snap-1"
	actorName = "Alice Star"
	now := nowUTC()

	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO movies (id, code, title, summary, studio, added_at, location, resolution, year, is_favorite, created_at, updated_at)
		VALUES (?, 'SNAP-001', 'Original Movie', 'Scraped summary', 'StudioA', ?, '/tmp/snap-001.mp4', '1080p', 2025, 0, ?, ?)`,
		movieID, now, now, now,
	); err != nil {
		t.Fatalf("seed movie: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `INSERT INTO actors (name, normalized_name) VALUES (?, ?)`, actorName, "alice star"); err != nil {
		t.Fatalf("seed actor: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO comic_library_paths (id, path, title, created_at, updated_at) VALUES ('cp-1', '/tmp/comics', 'Comics', ?, ?)`, now, now,
	); err != nil {
		t.Fatalf("seed comic path: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO comic_books (id, library_path_id, location, source_file_name, title, page_count, added_at, updated_at)
		VALUES (?, 'cp-1', '/tmp/comics/c1.cbz', 'c1.cbz', 'Original Comic', 10, ?, ?)`, comicID, now, now,
	); err != nil {
		t.Fatalf("seed comic: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO photo_library_paths (id, path, title, created_at, updated_at) VALUES ('pp-1', '/tmp/photos', 'Photos', ?, ?)`, now, now,
	); err != nil {
		t.Fatalf("seed photo path: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO photo_books (id, library_path_id, location, source_file_name, title, page_count, added_at, updated_at)
		VALUES (?, 'pp-1', '/tmp/photos/p1', 'p1', 'Original Photo', 8, ?, ?)`, photoID, now, now,
	); err != nil {
		t.Fatalf("seed photo: %v", err)
	}
	return movieID, comicID, photoID, actorName
}

func TestMCPSnapshotWritesAndRollbackRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := openMCPSnapshotTestStore(t)
	movieID, comicID, photoID, actorName := seedMCPSnapshotFixtures(t, store)

	batch, err := store.CreateMCPSnapshotBatch(ctx, "sess-1", "Organize batch 1")
	if err != nil {
		t.Fatalf("CreateMCPSnapshotBatch: %v", err)
	}
	wctx := MCPSnapshotWriteContext{
		SessionID:        "sess-1",
		BatchID:          batch.ID,
		ToolName:         "mcp_update_movie_user_data",
		MaxWritesInBatch: 20,
	}

	fav := true
	r1, err := store.MCPSnapshotUpdateMovieUserData(ctx, wctx, MCPMovieUserDataPatch{
		MovieID:       movieID,
		Favorite:      &fav,
		UserRatingSet: true,
		UserRating:    4.5,
		UserTitleSet:  true,
		UserTitle:     "Translated Title",
		AddUserTags:   []string{"Sci-Fi", "Classic"},
	})
	if err != nil {
		t.Fatalf("update movie 1: %v", err)
	}
	if r1.Noop || r1.BatchID != batch.ID || r1.Seq != 1 {
		t.Fatalf("unexpected receipt 1: %+v", r1)
	}

	// Second update on the same movie in the same batch tests chained reverse-order rollback.
	r2, err := store.MCPSnapshotUpdateMovieUserData(ctx, wctx, MCPMovieUserDataPatch{
		MovieID:        movieID,
		UserRatingSet:  true,
		UserRating:     5.0,
		AddUserTags:    []string{"TopPick"},
		RemoveUserTags: []string{"Classic"},
	})
	if err != nil {
		t.Fatalf("update movie 2: %v", err)
	}
	if r2.Seq != 2 {
		t.Fatalf("expected seq 2, got %d", r2.Seq)
	}

	// Comment, topic, saved view, comic, photo, actor.
	if _, err := store.MCPSnapshotSetMovieComment(ctx, wctx, movieID, "Great cinematography"); err != nil {
		t.Fatalf("set movie comment: %v", err)
	}
	desc := "Space operas"
	topic, _, err := store.MCPSnapshotUpsertTopic(ctx, wctx, MCPTopicUpsertInput{Name: "Space Opera", Description: &desc})
	if err != nil {
		t.Fatalf("upsert topic: %v", err)
	}
	view, _, err := store.MCPSnapshotCreateSavedView(ctx, wctx, "sv-1", "Favorites", contracts.SavedViewFiltersV1{
		SchemaVersion: contracts.SavedViewSchemaVersion,
		Query:         "SNAP",
	})
	if err != nil {
		t.Fatalf("create saved view: %v", err)
	}
	comicTitle := "Translated Comic"
	if _, err := store.MCPSnapshotUpdateBookMetadata(ctx, wctx, "comic", comicID, &comicTitle, nil); err != nil {
		t.Fatalf("update comic: %v", err)
	}
	if _, err := store.MCPSnapshotSetBookComment(ctx, wctx, "comic", comicID, "Nice art"); err != nil {
		t.Fatalf("comic comment: %v", err)
	}
	photoTitle := "Translated Photo"
	if _, err := store.MCPSnapshotUpdateBookMetadata(ctx, wctx, "photo", photoID, &photoTitle, nil); err != nil {
		t.Fatalf("update photo: %v", err)
	}
	if _, err := store.MCPSnapshotSetBookComment(ctx, wctx, "photo", photoID, "Crisp lighting"); err != nil {
		t.Fatalf("photo comment: %v", err)
	}
	if _, err := store.MCPSnapshotUpdateActorData(ctx, wctx, MCPActorDataPatch{
		Name:     actorName,
		AddTags:  []string{"Favorite"},
		AddLinks: []string{"https://example.com/alice"},
	}); err != nil {
		t.Fatalf("update actor: %v", err)
	}

	detail, err := store.GetMCPSnapshotBatchDetail(ctx, batch.ID)
	if err != nil {
		t.Fatalf("GetMCPSnapshotBatchDetail: %v", err)
	}
	if detail.Batch.ChangeCount != 10 || len(detail.Entries) != 10 {
		t.Fatalf("expected 10 entries, got count=%d len=%d", detail.Batch.ChangeCount, len(detail.Entries))
	}

	// Revert the whole batch and verify EVERY single entity returned to exact pre-batch state!
	res, err := store.RevertMCPSnapshotBatch(ctx, batch.ID, "batch", false)
	if err != nil {
		t.Fatalf("RevertMCPSnapshotBatch: %v", err)
	}
	if res.RevertedCount != 10 || res.SkippedCount != 0 || len(res.Conflicts) != 0 {
		t.Fatalf("unexpected revert result: %+v", res)
	}

	tx, _ := store.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	defer func() { _ = tx.Rollback() }()
	prefs, _, err := readMovieUserPrefsSnapshotTx(ctx, tx, movieID)
	if err != nil {
		t.Fatalf("read prefs after revert: %v", err)
	}
	if prefs.Favorite || prefs.UserRating != nil || prefs.UserTitle != nil || len(prefs.UserTags) != 0 {
		t.Fatalf("movie prefs not restored: %+v", prefs)
	}
	comment, _, _ := readMovieCommentSnapshotTx(ctx, tx, movieID)
	if comment.Exists || comment.Body != "" {
		t.Fatalf("movie comment not cleared: %+v", comment)
	}
	_, topicExists, _ := readTopicSnapshotTx(ctx, tx, topic.ID)
	if topicExists {
		t.Fatalf("created topic should be removed on revert")
	}
	_, viewExists, _ := readSavedViewSnapshotTx(ctx, tx, view.ID)
	if viewExists {
		t.Fatalf("created saved view should be removed on revert")
	}
	comicState, _, _ := readBookSnapshotTx(ctx, tx, "comic", comicID)
	if comicState.UserTitle != "" {
		t.Fatalf("comic userTitle not restored: %+v", comicState)
	}
	actorState, _, _ := readActorDataSnapshotTx(ctx, tx, actorName)
	if len(actorState.UserTags) != 0 || len(actorState.ExternalLinks) != 0 {
		t.Fatalf("actor data not restored: %+v", actorState)
	}
	_ = tx.Rollback()

	afterDetail, err := store.GetMCPSnapshotBatchDetail(ctx, batch.ID)
	if err != nil {
		t.Fatalf("detail after revert: %v", err)
	}
	if afterDetail.Batch.Status != MCPSnapshotBatchStatusReverted || afterDetail.Batch.RevertedCount != 10 {
		t.Fatalf("unexpected batch status after revert: %+v", afterDetail.Batch)
	}
}

func TestMCPSnapshotConflictDetectionForceAndPointInTimeRollback(t *testing.T) {
	ctx := context.Background()
	store := openMCPSnapshotTestStore(t)
	movieID, _, _, _ := seedMCPSnapshotFixtures(t, store)

	// Batch 1 sets comment to "v1"
	b1, err := store.CreateMCPSnapshotBatch(ctx, "sess-2", "Batch 1")
	if err != nil {
		t.Fatalf("batch 1: %v", err)
	}
	if _, err := store.MCPSnapshotSetMovieComment(ctx, MCPSnapshotWriteContext{SessionID: "sess-2", BatchID: b1.ID, ToolName: "mcp_set_movie_comment", MaxWritesInBatch: 10}, movieID, "v1"); err != nil {
		t.Fatalf("b1 comment: %v", err)
	}

	// Batch 2 updates comment to "v2"
	b2, err := store.CreateMCPSnapshotBatch(ctx, "sess-2", "Batch 2")
	if err != nil {
		t.Fatalf("batch 2: %v", err)
	}
	if _, err := store.MCPSnapshotSetMovieComment(ctx, MCPSnapshotWriteContext{SessionID: "sess-2", BatchID: b2.ID, ToolName: "mcp_set_movie_comment", MaxWritesInBatch: 10}, movieID, "v2"); err != nil {
		t.Fatalf("b2 comment: %v", err)
	}

	// User manually edits comment to "manual-edit"
	if _, err := store.UpsertMovieComment(ctx, movieID, "manual-edit"); err != nil {
		t.Fatalf("manual comment edit: %v", err)
	}

	// Non-force rollback of Batch 2 must detect conflict and preserve manual edit!
	res, err := store.RevertMCPSnapshotBatch(ctx, b2.ID, "batch", false)
	if err != nil {
		t.Fatalf("non-force revert: %v", err)
	}
	if res.RevertedCount != 0 || len(res.Conflicts) != 1 || res.Conflicts[0].Reason != "modified_after_snapshot" {
		t.Fatalf("expected 1 modified_after_snapshot conflict, got %+v", res)
	}
	c, _ := store.GetMovieComment(ctx, movieID)
	if c.Body != "manual-edit" {
		t.Fatalf("manual edit was overwritten: %q", c.Body)
	}

	// Force point-in-time rollback to before Batch 1 reverts both Batch 2 and Batch 1 in reverse order!
	res2, err := store.RevertMCPSnapshotBatch(ctx, b1.ID, "to_before", true)
	if err != nil {
		t.Fatalf("force to_before revert: %v", err)
	}
	if res2.RevertedCount != 2 || len(res2.Conflicts) != 0 {
		t.Fatalf("expected 2 reverted entries, got %+v", res2)
	}
	c, _ = store.GetMovieComment(ctx, movieID)
	if c.Body != "" {
		t.Fatalf("expected empty comment after to_before rollback, got %q", c.Body)
	}
}

func TestMCPSnapshotBatchLimitEnforced(t *testing.T) {
	ctx := context.Background()
	store := openMCPSnapshotTestStore(t)
	movieID, _, _, _ := seedMCPSnapshotFixtures(t, store)

	b, err := store.CreateMCPSnapshotBatch(ctx, "sess-limit", "Tiny batch")
	if err != nil {
		t.Fatalf("CreateMCPSnapshotBatch: %v", err)
	}
	wctx := MCPSnapshotWriteContext{SessionID: "sess-limit", BatchID: b.ID, ToolName: "mcp_set_movie_comment", MaxWritesInBatch: 1}
	if _, err := store.MCPSnapshotSetMovieComment(ctx, wctx, movieID, "first"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	_, err = store.MCPSnapshotSetMovieComment(ctx, wctx, movieID, "second")
	if !errors.Is(err, ErrMCPSnapshotBatchLimit) {
		t.Fatalf("expected ErrMCPSnapshotBatchLimit, got %v", err)
	}
	// Verify second write rolled back atomically!
	c, _ := store.GetMovieComment(ctx, movieID)
	if c.Body != "first" {
		t.Fatalf("expected comment to stay 'first', got %q", c.Body)
	}
}
