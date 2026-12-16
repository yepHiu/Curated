package storage

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestMovieLogsReflectCommittedChanges(t *testing.T) {
	ctx, id := logging.NewRequest(context.Background())
	core, logs := observer.New(zap.InfoLevel)
	store, err := NewSQLiteStoreWithLogger(filepath.Join(t.TempDir(), "test.db"), zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	movie, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "TEST-101", Path: "private.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	logs.TakeAll()
	patch := contracts.PatchMovieInput{UserTitleSet: true, UserTitle: "private title"}
	if err := store.PatchMovieUserPrefs(ctx, "missing", patch); !errors.Is(err, ErrMovieNotFoundForPatch) {
		t.Fatal(err)
	}
	if err := store.PatchMovieUserPrefs(ctx, movie.MovieID, patch); err != nil {
		t.Fatal(err)
	}
	for _, action := range []func(context.Context, string) error{store.TrashMovie, store.TrashMovie, store.RestoreMovie, store.TrashMovie} {
		if err := action(ctx, movie.MovieID); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteMoviePermanently(ctx, movie.MovieID, ""); err != nil {
		t.Fatal(err)
	}
	entries := logs.All()
	want := []string{"movie.preferences.saved", "movie.trashed", "movie.already_trashed", "movie.restored", "movie.trashed", "movie.records_deleted", "movie.file_cleanup"}
	if len(entries) != len(want) {
		t.Fatalf("unexpected logs: %v", entries)
	}
	for i, entry := range entries {
		fields := entry.ContextMap()
		if entry.Message != want[i] || fields["requestId"] != id || fields["movieId"] != movie.MovieID || strings.Contains(fmt.Sprint(fields), "private") {
			t.Fatalf("unexpected event %v", entry)
		}
	}
	cleanup := entries[len(entries)-1]
	if cleanup.Level != zap.WarnLevel || cleanup.ContextMap()["removed"] != int64(0) || cleanup.ContextMap()["failed"] == int64(0) {
		t.Fatalf("expected refused relative paths: %v", cleanup)
	}
}
