package storage

import (
	"context"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
)

// TestMovieUserCoverMigrationUpgradesExistingLibrary 确认旧库升级后保留作品并出现用户封面表。
func TestMovieUserCoverMigrationUpgradesExistingLibrary(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(t.TempDir(), "ABC-123.mp4")
	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID: "scan-1", Path: video, FileName: "ABC-123.mp4", Number: "ABC-123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DROP TABLE movie_user_covers`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DELETE FROM schema_migrations WHERE name = '0072_movie_user_covers.sql'`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var table string
	if err := store.db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'movie_user_covers'`).Scan(&table); err != nil {
		t.Fatal(err)
	}
	exists, err := store.MovieExists(ctx, outcome.MovieID)
	if err != nil || !exists {
		t.Fatalf("movie after upgrade exists=%v err=%v", exists, err)
	}
	if err := store.db.QueryRow(`PRAGMA foreign_key_check`).Scan(new(string), new(string), new(string), new(string)); err == nil {
		t.Fatal("foreign_key_check returned a violation")
	}
}
