package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/contracts"
)

func TestResolvePrimaryVideoPath_OK(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	libDir := filepath.Join(root, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(libDir, "ABC-123.mp4")
	if err := os.WriteFile(videoPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, libDir, "Lib"); err != nil {
		t.Fatal(err)
	}

	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-1",
		Path:     videoPath,
		FileName: "ABC-123.mp4",
		Number:   "ABC-123",
	})
	if err != nil {
		t.Fatal(err)
	}

	absWant, err := filepath.Abs(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if err != nil {
		t.Fatalf("ResolvePrimaryVideoPath: %v", err)
	}
	if got != absWant {
		t.Fatalf("got %q want %q", got, absWant)
	}
}

func TestResolvePrimaryVideoPath_OutsideLibraryRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	libDir := filepath.Join(root, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	otherDir := filepath.Join(root, "other")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(otherDir, "X-999.mp4")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, libDir, "Lib"); err != nil {
		t.Fatal(err)
	}

	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-1",
		Path:     outside,
		FileName: "X-999.mp4",
		Number:   "X-999",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if !errors.Is(err, ErrMovieVideoForbidden) {
		t.Fatalf("want ErrMovieVideoForbidden, got %v", err)
	}
}

func TestResolvePrimaryVideoPath_UnknownMovie(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = store.ResolvePrimaryVideoPath(ctx, "missing-id")
	if !errors.Is(err, ErrMovieVideoNotFound) {
		t.Fatalf("want ErrMovieVideoNotFound, got %v", err)
	}
}

// TestStreamPathCacheSkipsRepeatLookup 确认短缓存命中后不跟随数据库里的新路径，过期或授权失效后才重新查询。
func TestStreamPathCacheSkipsRepeatLookup(t *testing.T) {
	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	libDir := filepath.Join(root, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(libDir, "ABC-123.mp4")
	if err := os.WriteFile(videoPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, libDir, "Lib"); err != nil {
		t.Fatal(err)
	}
	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Path: videoPath, FileName: "ABC-123.mp4", Number: "ABC-123"})
	if err != nil {
		t.Fatal(err)
	}
	absWant, err := filepath.Abs(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if err != nil || got != absWant {
		t.Fatalf("first=%q err=%v", got, err)
	}
	missing := filepath.Join(libDir, "gone.mp4")
	if _, err := store.db.Exec(`UPDATE movie_files SET location = ?`, missing); err != nil {
		t.Fatal(err)
	}
	got, err = store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if err != nil || got != absWant {
		t.Fatalf("cached=%q err=%v", got, err)
	}
	store.streamMu.Lock()
	for key, entry := range store.streamPaths {
		entry.expires = time.Now().Add(-time.Second)
		store.streamPaths[key] = entry
	}
	store.streamMu.Unlock()
	if err := os.WriteFile(missing, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	absMissing, err := filepath.Abs(missing)
	if err != nil {
		t.Fatal(err)
	}
	got, err = store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if err != nil || got != absMissing {
		t.Fatalf("refreshed=%q err=%v", got, err)
	}
	if _, err := store.db.Exec(`DELETE FROM library_paths`); err != nil {
		t.Fatal(err)
	}
	got, err = store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if err != nil || got != absMissing {
		t.Fatalf("roots still cached=%q err=%v", got, err)
	}
	store.InvalidateStreamPathCache()
	_, err = store.ResolvePrimaryVideoPath(ctx, outcome.MovieID)
	if !errors.Is(err, ErrMovieVideoForbidden) {
		t.Fatalf("after settings invalidation: %v", err)
	}
}

// TestUpsertPlaybackProgressDoesNotNeedMovieDetail 确认进度写入只校验作品和分片。
func TestUpsertPlaybackProgressDoesNotNeedMovieDetail(t *testing.T) {
	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	libDir := filepath.Join(root, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, libDir, "Lib"); err != nil {
		t.Fatal(err)
	}
	var movieID string
	for _, name := range []string{"ABC-123-CD1.mp4", "ABC-123-CD2.mp4"} {
		path := filepath.Join(libDir, name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		row, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Path: path, FileName: name, Number: "ABC-123"})
		if err != nil {
			t.Fatal(err)
		}
		movieID = row.MovieID
	}
	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || len(detail.Files) != 2 {
		t.Fatalf("files=%v err=%v", detail.Files, err)
	}
	selected := contracts.WithMovieFileSelection(ctx, detail.Files[1].ID)
	if err := store.UpsertPlaybackProgress(selected, movieID, 22, 200); err != nil {
		t.Fatal(err)
	}
	row, err := store.GetPlaybackProgress(selected, movieID)
	if err != nil || row == nil || row.FileID != detail.Files[1].ID || row.PositionSec != 22 {
		t.Fatalf("progress=%v err=%v", row, err)
	}
	if err := store.UpsertPlaybackProgress(ctx, "missing-movie", 1, 2); !errors.Is(err, ErrPlaybackMovieNotFound) {
		t.Fatalf("missing movie=%v", err)
	}
	foreign := contracts.WithMovieFileSelection(ctx, detail.Files[1].ID)
	otherPath := filepath.Join(libDir, "DEF-1.mp4")
	if err := os.WriteFile(otherPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	other, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Path: otherPath, FileName: "DEF-1.mp4", Number: "DEF-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertPlaybackProgress(foreign, other.MovieID, 3, 4); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign file=%v", err)
	}
}
