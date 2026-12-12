package storage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	if err := store.Migrate(ctx); err == nil {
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

func TestStartupRehearsalRetainsOldWALDataAndSkipsNoop(t *testing.T) {
	ctx := context.Background()
	store := legacyStore(t, "0071")
	var dbPath string
	if err := store.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&dbPath); err != nil {
		t.Fatal(err)
	}
	snapshots := func() []string {
		t.Helper()
		matches, err := filepath.Glob(filepath.Join(filepath.Dir(dbPath), "curated-before-upgrade-*", "database.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		return matches
	}
	execFixture(t, store, `PRAGMA wal_autocheckpoint=0; CREATE TABLE movie_list_revision(user_text TEXT); INSERT INTO movie_list_revision VALUES('before')`)
	if err := store.MigrateForStartup(ctx); err == nil || !strings.Contains(err.Error(), "rehearsal") {
		t.Fatalf("expected failed rehearsal: %v", err)
	}
	if len(snapshots()) != 0 {
		t.Fatal("failed rehearsal left temporary copy")
	}
	execFixture(t, store, `ALTER TABLE movie_list_revision RENAME TO preserved; UPDATE preserved SET user_text='committed-in-wal'`)
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	copies := snapshots()
	if len(copies) != 1 {
		t.Fatalf("snapshots = %v", copies)
	}
	snapshot, err := NewSQLiteStore(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var text string
	if err := snapshot.db.QueryRow(`SELECT user_text FROM preserved`).Scan(&text); err != nil || text != "committed-in-wal" {
		t.Fatalf("snapshot lost WAL data: %q %v", text, err)
	}
	names, err := snapshot.AppliedMigrations(ctx)
	if err != nil || names[len(names)-1] != "0071_mcp_snapshots.sql" {
		t.Fatalf("snapshot history: %v %v", names, err)
	}
	if _, err := snapshot.CheckIntegrity(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestStartupRefusesUnknownHistory(t *testing.T) {
	store := legacyStore(t, "0071")
	execFixture(t, store, `INSERT INTO schema_migrations(name) VALUES ('9999_future.sql')`)
	if err := store.MigrateForStartup(context.Background()); err == nil || !strings.Contains(err.Error(), "history") {
		t.Fatalf("unexpected migration result: %v", err)
	}
}

func TestStartupSnapshotsNeedFreeSpace(t *testing.T) {
	store := legacyStore(t, "0073")
	if err := store.checkUpgradeSpace(context.Background(), 0); err == nil || !strings.Contains(err.Error(), "insufficient space") {
		t.Fatalf("unexpected capacity check: %v", err)
	}
}

// Simulate process death after all SQL and validation, immediately before commit.
// No deferred Rollback or Close can run in the child.
func TestInterruptedLibraryUpgrade(t *testing.T) {
	ctx := context.Background()
	if path := os.Getenv("CURATED_TEST_CRASH_DATABASE"); path != "" {
		store, err := NewSQLiteStore(path)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := store.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := migrateTransaction(ctx, tx, true); err != nil {
			t.Fatal(err)
		}
		os.Exit(42)
	}
	store := legacyStore(t, "0072")
	execFixture(t, store, `INSERT INTO library_paths(id,path,title) VALUES('offline','/offline','原目录')`)
	var path string
	if err := store.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptedLibraryUpgrade$")
	cmd.Env = append(os.Environ(), "CURATED_TEST_CRASH_DATABASE="+path)
	output, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
		t.Fatalf("child process: %v %s", err, output)
	}
	reopened, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var unchanged bool
	if err := reopened.db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM schema_migrations WHERE name>='0073') AND NOT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='movie_libraries') AND EXISTS(SELECT 1 FROM library_paths WHERE title='原目录')`).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("interrupted upgrade modified database: %v", err)
	}
	if err := reopened.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	assertMembership(t, reopened, 1, 0)
}

func TestStartupSourceAndRecoveryFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.db")
	if err := CheckStartupSource(path); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{".server-id", "-wal", "-shm", "-journal"} {
		if err := os.WriteFile(path+suffix, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := CheckStartupSource(path); err == nil {
			t.Fatal("accepted missing database with " + suffix)
		}
		if err := os.Remove(path + suffix); err != nil {
			t.Fatal(err)
		}
	}
	store := legacyStore(t, "0073")
	if err := store.MigrateWithRecovery(context.Background(), RecoveryFiles{Config: path}); err == nil {
		t.Fatal("accepted missing configuration")
	}
	names, err := store.AppliedMigrations(context.Background())
	if err != nil || !strings.HasPrefix(names[len(names)-1], "0073") {
		t.Fatal(names, err)
	}
}

func TestLargeLibraryUpgrade(t *testing.T) {
	if testing.Short() {
		t.Skip("large migration fixture")
	}
	store := legacyStore(t, "0073")
	execFixture(t, store, `WITH RECURSIVE seq(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM seq WHERE i<50000)
 INSERT INTO movies(id,title,code,studio,summary,added_at,location,resolution,year) SELECT 'movie'||i,'Title','AB-'||i,'','','2026','/offline/'||i||'.mp4','HD',2026 FROM seq`)
	if err := store.MigrateForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertMembership(t, store, 0, 50000)
}

func TestUpgradeReconciliationCatchesReceiptSideEffects(t *testing.T) {
	for _, fault := range []string{`UPDATE playback_progress SET position_sec=100-position_sec`, `DELETE FROM movie_user_covers`} {
		t.Run(fault, func(t *testing.T) {
			store := legacyStore(t, "0073")
			execFixture(t, store, `INSERT INTO movies(id,title,code,studio,summary,added_at,location,resolution,year) VALUES('a','Film','A','','','2026','a.mp4','HD',2026),('b','Film','B','','','2026','b.mp4','HD',2026);
 INSERT INTO playback_progress(movie_id,position_sec,duration_sec,updated_at) VALUES('a',10,100,'2026'),('b',90,100,'2026');
 INSERT INTO movie_user_covers(movie_id,source_kind,frame_ids_json,crop_json,full_mime,full_blob,wall_mime,wall_blob,created_at,updated_at)
 VALUES('a','single_frame','[]','{}','image/png',X'FF00','image/png',X'FE','2026','2026');
 CREATE TRIGGER corrupt_receipt AFTER INSERT ON schema_migrations WHEN NEW.name LIKE '0075%' BEGIN `+fault+`; END`)
			if err := store.MigrateForStartup(context.Background()); err == nil || !strings.Contains(err.Error(), "changed existing table") {
				t.Fatalf("did not catch damage: %v", err)
			}
			execFixture(t, store, `DROP TRIGGER corrupt_receipt`)
			if err := store.MigrateForStartup(context.Background()); err != nil {
				t.Fatal(err)
			}
			var intact bool
			if err := store.db.QueryRow(`SELECT (SELECT position_sec FROM playback_progress WHERE movie_id='a')=10 AND (SELECT position_sec FROM playback_progress WHERE movie_id='b')=90 AND (SELECT full_blob FROM movie_user_covers WHERE movie_id='a')=X'FF00'`).Scan(&intact); err != nil || !intact {
				t.Fatal(err)
			}
		})
	}
}

func TestUpgradeSQLiteFullRollback(t *testing.T) {
	store := legacyStore(t, "0073")
	execFixture(t, store, `INSERT INTO library_paths(id,path,title) VALUES('p','/offline','Keep')`)
	var pages int
	if err := store.db.QueryRow(`PRAGMA page_count`).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	execFixture(t, store, fmt.Sprintf(`PRAGMA max_page_count=%d`, pages))
	err := store.MigrateForStartup(context.Background())
	if err == nil || !strings.Contains(err.Error(), "full") {
		t.Fatalf("expected SQLITE_FULL: %v", err)
	}
	var intact bool
	if err := store.db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM schema_migrations WHERE name>='0074') AND (SELECT title FROM library_paths WHERE id='p')='Keep'`).Scan(&intact); err != nil || !intact {
		t.Fatal(err)
	}
	execFixture(t, store, `PRAGMA max_page_count=1073741823`)
	if err := store.MigrateForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertMembership(t, store, 1, 0)
}
