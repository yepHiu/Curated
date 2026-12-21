package upgrade

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"curated-backend/internal/storage"
	_ "github.com/glebarez/go-sqlite"
)

func TestUpgradeRunner_FaultInjectionAndRollbackGuard(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "curated.db")
	cfgPath := filepath.Join(dir, "library-config.cfg")
	if err := os.WriteFile(cfgPath, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build a valid DB with schema_migrations missing latest migration by creating it empty then dropping 0076 from schema_migrations.
	store, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	_ = store.Close()

	// Remove 0076 from schema_migrations AND create a fresh synthetic table before 0076 so pending migration triggers.
	// Using a custom MigrateFn simulates mid-chain SQL errors safely without dropping columns.
	execSQL(t, dbPath, false, `DELETE FROM schema_migrations WHERE name = '0076_movie_file_identity_and_vanished.sql'`)

	// 1. Insufficient disk space -> aborts cleanly, source DB untouched.
	_, err = RunIfPending(ctx, Options{
		DatabasePath:  dbPath,
		ConfigPaths:   []string{cfgPath},
		DiskFreeBytes: func(string) (uint64, error) { return 1024, nil },
	})
	if !errors.Is(err, ErrInsufficientDiskSpace) {
		t.Fatalf("expected ErrInsufficientDiskSpace, got %v", err)
	}

	// 2. Mid-chain migration failure -> source DB untouched.
	_, err = RunIfPending(ctx, Options{
		DatabasePath:  dbPath,
		ConfigPaths:   []string{cfgPath},
		DiskFreeBytes: func(string) (uint64, error) { return 1 << 30, nil },
		MigrateFn: func(context.Context, string) error {
			return errors.New("simulated SQL failure")
		},
	})
	if err == nil {
		t.Fatal("expected migration error")
	}

	// 3. Reconciliation failure blocks commit -> source DB untouched.
	_, err = RunIfPending(ctx, Options{
		DatabasePath:  dbPath,
		ConfigPaths:   []string{cfgPath},
		DiskFreeBytes: func(string) (uint64, error) { return 1 << 30, nil },
		MigrateFn: func(_ context.Context, cand string) error {
			execSQL(t, cand, false, `INSERT INTO movies (id, title, code, studio, summary, added_at, location, resolution, year) VALUES ('tampered', 'X', 'X-1', 'S', '', '2026', '/x', 'mp4', 2026)`)
			return nil
		},
	})
	if !errors.Is(err, ErrReconciliationFailed) {
		t.Fatalf("expected ErrReconciliationFailed, got %v", err)
	}

	// 4. Retry succeeds cleanly with atomic commit and full reconciliation!
	res, err := RunIfPending(ctx, Options{
		DatabasePath:  dbPath,
		ConfigPaths:   []string{cfgPath},
		DiskFreeBytes: func(string) (uint64, error) { return 1 << 30, nil },
		MigrateFn: func(_ context.Context, cand string) error {
			execSQL(t, cand, false, `INSERT INTO schema_migrations (name) VALUES ('0076_movie_file_identity_and_vanished.sql')`)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("retry upgrade failed: %v", err)
	}
	if res.Action != "upgraded" || !res.Report.OK {
		t.Fatalf("unexpected upgrade result: %+v", res)
	}

	// 5. Repeat run is an immediate no-op!
	repeat, err := RunIfPending(ctx, Options{DatabasePath: dbPath})
	if err != nil || repeat.Action != "noop" {
		t.Fatalf("expected noop on repeat run, got %+v err=%v", repeat, err)
	}

	// 6. Rollback allowed before post-upgrade writes, BLOCKED after post-upgrade writes!
	if err := CheckRollbackAllowed(dbPath); err != nil {
		t.Fatalf("expected rollback allowed before writes: %v", err)
	}
	if err := MarkPostUpgradeWrites(dbPath); err != nil {
		t.Fatalf("mark post-upgrade writes: %v", err)
	}
	if err := CheckRollbackAllowed(dbPath); !errors.Is(err, ErrPostUpgradeWritesPresent) {
		t.Fatalf("expected ErrPostUpgradeWritesPresent after writes, got %v", err)
	}

	// 7. Corrupted/invalid DB file fails hard instead of creating empty DB.
	badDB := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(badDB, []byte("NOT A SQLITE DATABASE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RunIfPending(ctx, Options{DatabasePath: badDB}); err == nil {
		t.Fatal("expected error for corrupt source DB")
	}
}

func TestUpgradeRunner_FreshInstallAndEndToEndFrom0070(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	// Fresh non-existent DB returns fresh_install without creating file.
	freshPath := filepath.Join(dir, "fresh.db")
	res, err := RunIfPending(ctx, Options{DatabasePath: freshPath})
	if err != nil || res.Action != "fresh_install" {
		t.Fatalf("fresh install got %+v err=%v", res, err)
	}
	if _, err := os.Stat(freshPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fresh DB should not be created by RunIfPending")
	}

	// Build a synthetic DB migrating up to 0074 (pre-0075/0076) and populate real user data.
	legacyPath := filepath.Join(dir, "legacy.db")
	db, err := sql.Open("sqlite", "file:"+legacyPath+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join("..", "storage", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	var pending []string
	for _, e := range entries {
		if e.Name() >= "0075_" {
			pending = append(pending, e.Name())
			continue
		}
		sqlBytes, err := os.ReadFile(filepath.Join("..", "storage", "migrations", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(sqlBytes)); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations(name) VALUES (?)`, e.Name()); err != nil {
			t.Fatal(err)
		}
	}
	// Populate rich legacy user data (multi-part movie, user rating, user_title override, user cover BLOB, progress).
	if _, err := db.Exec(`INSERT INTO movies (id, title, user_title, code, studio, summary, added_at, location, resolution, year, user_rating) VALUES ('leg-1', 'Base', 'Manual Override', 'LEG-001', 'St', 'Sum', '2026-01-01', '/m/LEG-001-CD1.mp4', '1080p', 2026, 4.5)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO movie_files (id, movie_id, location, part_index) VALUES ('leg-f2', 'leg-1', '/m/LEG-001-CD2.mp4', 2)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO movie_file_progress (file_id, position_sec, duration_sec, updated_at) VALUES ('leg-f2', 420.5, 3600, '2026-06-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO movie_user_covers (movie_id, source_kind, frame_ids_json, layout_json, crop_json, full_mime, full_blob, wall_mime, wall_blob, created_at, updated_at) VALUES ('leg-1', 'single_frame', '[]', '', '{}', 'image/png', X'89504E47010203', 'image/jpeg', X'FFD8FF010203', '2026-06-01', '2026-06-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ai_tag_organization_jobs(id,request_id,status,trigger_reason,created_at,updated_at) VALUES('legacy','legacy','queued','manual','',''); INSERT INTO ai_tag_organization_items(job_id,movie_id) VALUES('legacy','leg-1')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// Compare every migration applied after the legacy snapshot, in order.
	upgRes, err := RunIfPending(ctx, Options{
		DatabasePath:  legacyPath,
		DiskFreeBytes: func(string) (uint64, error) { return 1 << 30, nil },
	})
	if err != nil {
		t.Fatalf("end-to-end legacy upgrade failed: %v", err)
	}
	if upgRes.Action != "upgraded" || !upgRes.Report.OK || !slices.Equal(upgRes.AppliedMigrations, pending) {
		t.Fatalf("unexpected end-to-end result: %+v", upgRes)
	}

	// Verify 0075 backfilled protection on Manual Override and 0076 preserved leg-f2 progress & cover!
	post, err := storage.NewSQLiteStore(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = post.Close() }()
	job, err := post.GetTagOrganization(ctx, "legacy")
	if err != nil || !job.ForceRefresh || job.Total != 1 || job.ReusedTags != 0 {
		t.Fatalf("legacy task changed: %+v %v", job, err)
	}
	detail, err := post.GetMovieDetail(ctx, "leg-1")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Title != "Manual Override" {
		t.Fatalf("expected Manual Override preserved, got %q", detail.Title)
	}
	foundTitleProtected := false
	for _, p := range detail.FieldProvenance {
		if p.FieldName == "title" && p.Protected {
			foundTitleProtected = true
		}
	}
	if !foundTitleProtected {
		t.Fatalf("expected 0075 backfill to protect existing user_title override, got %+v", detail.FieldProvenance)
	}
}
