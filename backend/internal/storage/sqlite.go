// Package storage provides SQLite-based persistence for the Curated media library.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// streamPathEntry 记住已校验过的绝对媒体路径，过期后重新查询。
type streamPathEntry struct {
	abs     string
	expires time.Time
}

// SQLiteStore is the primary persistence store backed by a SQLite database.
type SQLiteStore struct {
	db               *sql.DB
	streamMu         sync.Mutex
	streamRoots      []string
	streamRootsFresh bool
	streamPaths      map[string]streamPathEntry
}

// NewSQLiteStore opens the SQLite database at path, creates parent directories, and verifies connectivity.
func NewSQLiteStore(path string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	// Single writer to avoid SQLite busy/locked errors.
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable sqlite foreign keys: %w", err)
	}
	var foreignKeysEnabled int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeysEnabled); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("verify sqlite foreign keys: %w", err)
	}
	if foreignKeysEnabled != 1 {
		_ = db.Close()
		return nil, fmt.Errorf("verify sqlite foreign keys: pragma remained %d", foreignKeysEnabled)
	}

	return &SQLiteStore{db: db}, nil
}

// Close shuts down the underlying database connection.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// Migrate runs embedded SQL migration files in name order, tracking applied migrations in schema_migrations.
func (s *SQLiteStore) Migrate(ctx context.Context) error {
	return s.migrate(ctx, true)
}

// MigrateForStartup runs pending SQL migrations and skips the full-database
// foreign_key_check scan when no new migrations were applied (runtime keeps
// PRAGMA foreign_keys = ON enforced on every connection).
func (s *SQLiteStore) MigrateForStartup(ctx context.Context) error {
	return s.migrate(ctx, false)
}

func (s *SQLiteStore) migrate(ctx context.Context, verifyFKOnNoop bool) error {
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return err
	}

	appliedSet := make(map[string]struct{})
	appliedRows, err := s.db.QueryContext(ctx, `SELECT name FROM schema_migrations`)
	if err != nil {
		return err
	}
	for appliedRows.Next() {
		var name string
		if err := appliedRows.Scan(&name); err != nil {
			_ = appliedRows.Close()
			return err
		}
		appliedSet[name] = struct{}{}
	}
	if err := appliedRows.Err(); err != nil {
		_ = appliedRows.Close()
		return err
	}
	if err := appliedRows.Close(); err != nil {
		return err
	}
	existingMigrations := len(appliedSet)

	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return err
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	appliedNew := 0
	for _, entry := range entries {
		if _, ok := appliedSet[entry.Name()]; ok {
			continue
		}

		statement, err := migrationFiles.ReadFile(filepath.ToSlash(filepath.Join("migrations", entry.Name())))
		if err != nil {
			return err
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, string(statement)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if entry.Name() == "0056_library_paths_initialization.sql" && existingMigrations == 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE library_paths_initialization SET initialized = 0 WHERE id = 1`); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		if entry.Name() == "0070_detached_books.sql" {
			for _, kind := range []string{"comic", "photo"} {
				if err := reconcileDetachedBooks(ctx, tx, kind); err != nil {
					_ = tx.Rollback()
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, entry.Name()); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		appliedNew++
	}
	if err := s.backfillActorNormalizedNames(ctx); err != nil {
		return fmt.Errorf("backfill normalized actor names: %w", err)
	}
	if err := s.backfillActorFeedbackNormalizedTargets(ctx); err != nil {
		return fmt.Errorf("backfill normalized actor feedback targets: %w", err)
	}

	if appliedNew == 0 && !verifyFKOnNoop {
		return nil
	}
	return s.verifyForeignKeyIntegrity(ctx)
}

func (s *SQLiteStore) verifyForeignKeyIntegrity(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("check sqlite foreign keys: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if rows.Next() {
		var tableName string
		var rowID any
		var parentTable string
		var foreignKeyID int
		if err := rows.Scan(&tableName, &rowID, &parentTable, &foreignKeyID); err != nil {
			return fmt.Errorf("read sqlite foreign key violation: %w", err)
		}
		return fmt.Errorf(
			"sqlite foreign key violation: table=%s rowid=%v parent=%s foreign_key_id=%d",
			tableName,
			rowID,
			parentTable,
			foreignKeyID,
		)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("check sqlite foreign keys: %w", err)
	}
	return nil
}
