package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"curated-backend/internal/diskutil"
)

// The Server owns the database runtime lock throughout startup. Only an
// existing database with pending migrations needs a private recovery copy.
func (s *SQLiteStore) rehearseUpgrade(ctx context.Context, files RecoveryFiles) error {
	var tracked, populated bool
	if err := s.db.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='schema_migrations'),
 EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name!='schema_migrations')`).Scan(&tracked, &populated); err != nil {
		return err
	}
	if !tracked {
		if populated {
			return fmt.Errorf("existing database has no migration history")
		}
		return nil
	}
	applied, err := s.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		if populated {
			return fmt.Errorf("existing database has empty migration history")
		}
		return nil
	}
	available, err := AvailableMigrations()
	if err != nil {
		return err
	}
	if len(applied) > len(available) || !slices.Equal(applied, available[:len(applied)]) {
		return fmt.Errorf("unknown or incomplete migration history, refusing to upgrade")
	}
	if len(applied) == len(available) {
		return nil
	}
	var path string
	if err := s.db.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&path); err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("cannot locate database for recovery snapshot")
	}
	free, err := diskutil.AvailableDiskBytes(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("inspect recovery volume: %w", err)
	}
	if err := s.checkUpgradeSpace(ctx, free); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), "curated-before-upgrade-*")
	if err != nil {
		return err
	}
	if err := files.save(dir); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("save startup files: %w", err)
	}
	snapshot := filepath.Join(dir, "database.sqlite")
	// No changes to the live schema until rehearsal succeeds. Failed attempts
	// discard only their own temporary copy, so retries cannot fill the disk.
	if err := s.rehearseSnapshot(ctx, snapshot, applied); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	return nil
}

func (s *SQLiteStore) rehearseSnapshot(ctx context.Context, path string, applied []string) (err error) {
	if err := s.CreateConsistentBackup(ctx, path); err != nil {
		return err
	}
	copyStore, err := NewSQLiteStore(path)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := copyStore.Close(); err == nil {
			err = closeErr
		}
	}()
	// Historical migration 0026 can repair legacy foreign keys. Run the FK
	// check after all migrations, but check physical consistency before them.
	var check string
	if err := copyStore.db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("recovery snapshot failed SQLite quick_check")
	}
	tx, err := copyStore.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := migrateTransaction(ctx, tx, true); err != nil {
		return fmt.Errorf("upgrade rehearsal: %w", err)
	}
	// Deliberately undo the rehearsal. Keep the verified pre-upgrade database,
	// not a second copy of the upgraded schema. Never replace live WAL files.
	if err := tx.Rollback(); err != nil {
		return err
	}
	restored, err := copyStore.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	if !slices.Equal(restored, applied) {
		return fmt.Errorf("recovery snapshot migration history changed")
	}
	return nil
}

// Include committed WAL pages and exclude free pages that VACUUM will omit.
// This is an estimate for the snapshot. The rehearsal also exercises schema
// growth and temporary space on the destination volume before the live write.
func (s *SQLiteStore) checkUpgradeSpace(ctx context.Context, available uint64) error {
	var bytes uint64
	if err := s.db.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size
 FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&bytes); err != nil {
		return err
	}
	if available < bytes {
		return fmt.Errorf("insufficient space for recovery snapshot: estimated %d bytes, available %d", bytes, available)
	}
	return nil
}
