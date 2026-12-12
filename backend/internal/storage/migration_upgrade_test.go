package storage

import (
	"context"
	"path/filepath"
	"testing"
)

// legacyStore builds the actual embedded SQL schema up to a historical boundary.
// It never opens an installed database or uses development media directories.
func legacyStore(t *testing.T, through string) *SQLiteStore {
	t.Helper()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	execFixture(t, store, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`)
	names, err := AvailableMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		query, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		execFixture(t, store, string(query))
		execFixture(t, store, `INSERT INTO schema_migrations(name) VALUES(?)`, name)
		if name[:4] == through {
			return store
		}
	}
	t.Fatalf("missing historical schema %s", through)
	return nil
}

func execFixture(t *testing.T, store *SQLiteStore, query string, args ...any) {
	t.Helper()
	if _, err := store.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationBatchRollbackAndRetry(t *testing.T) {
	ctx := context.Background()
	store := legacyStore(t, "0071")
	// Conflict in 0073, after 0072 would previously have committed.
	execFixture(t, store, `CREATE TABLE movie_list_revision(original TEXT); INSERT INTO movie_list_revision VALUES ('preserve')`)
	if err := store.MigrateForStartup(ctx); err == nil {
		t.Fatal("expected DDL failure")
	}
	var count int
	if err := store.db.QueryRow(`SELECT (SELECT count(*) FROM sqlite_schema WHERE name='movie_user_covers') + (SELECT count(*) FROM schema_migrations WHERE name >= '0072')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial migration persisted: %d %v", count, err)
	}
	var value string
	if err := store.db.QueryRow(`SELECT original FROM movie_list_revision`).Scan(&value); err != nil || value != "preserve" {
		t.Fatalf("original data: %q %v", value, err)
	}
	execFixture(t, store, `ALTER TABLE movie_list_revision RENAME TO preserved_data`)
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`SELECT original FROM preserved_data`).Scan(&value); err != nil || value != "preserve" {
		t.Fatalf("original data after retry: %q %v", value, err)
	}
}
