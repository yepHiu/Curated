// Package storage provides SQLite-based persistence for the Curated media library.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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
	db                   *sql.DB
	wishlistJobsReady    chan struct{}
	wishlistLinksChanged chan struct{}
	scanRootsMu          sync.RWMutex
	streamMu             sync.Mutex
	streamRoots          []string
	streamRootsFresh     bool
	streamPaths          map[string]streamPathEntry
}

// NewSQLiteStore opens the SQLite database at path, creates parent directories, and verifies connectivity.
func NewSQLiteStore(path string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", sqliteDataSource(path))
	if err != nil {
		return nil, err
	}

	// 写连接保持一个，迁移和业务写入不并发占同一库。
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := verifySQLitePragmas(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &SQLiteStore{db: db, wishlistJobsReady: make(chan struct{}, 1), wishlistLinksChanged: make(chan struct{}, 1)}, nil
}

// sqliteDataSource 把每次新建连接都要生效的 PRAGMA 放进 DSN。
func sqliteDataSource(path string) string {
	query := url.Values{}
	for _, pragma := range []string{
		"busy_timeout(5000)",
		"journal_mode(WAL)",
		"synchronous(NORMAL)",
		"foreign_keys(ON)",
	} {
		query.Add("_pragma", pragma)
	}
	return path + "?" + query.Encode()
}

// verifySQLitePragmas 确认 WAL、同步级别、锁等待和外键都已生效。
func verifySQLitePragmas(db *sql.DB) error {
	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		return fmt.Errorf("read sqlite journal mode: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(journalMode), "wal") {
		return fmt.Errorf("sqlite journal mode is %q, want wal", journalMode)
	}
	var synchronous string
	if err := db.QueryRow(`PRAGMA synchronous`).Scan(&synchronous); err != nil {
		return fmt.Errorf("read sqlite synchronous: %w", err)
	}
	if strings.TrimSpace(synchronous) != "1" {
		return fmt.Errorf("sqlite synchronous is %q, want NORMAL (1)", synchronous)
	}
	var busyTimeout int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		return fmt.Errorf("read sqlite busy timeout: %w", err)
	}
	if busyTimeout < 5000 {
		return fmt.Errorf("sqlite busy timeout is %d, want at least 5000", busyTimeout)
	}
	var foreignKeysEnabled int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeysEnabled); err != nil {
		return fmt.Errorf("verify sqlite foreign keys: %w", err)
	}
	if foreignKeysEnabled != 1 {
		return fmt.Errorf("verify sqlite foreign keys: pragma remained %d", foreignKeysEnabled)
	}
	return nil
}

// DatabaseSidecars 返回与主库配套的 WAL 和共享内存文件。
func DatabaseSidecars(path string) []string {
	return []string{path + "-wal", path + "-shm"}
}

// RemoveDatabaseFiles 删除主库以及可能残留的 WAL/SHM，避免新库重放旧日志。
func RemoveDatabaseFiles(path string) error {
	var joined error
	for _, candidate := range append([]string{path}, DatabaseSidecars(path)...) {
		if err := os.Remove(candidate); err != nil && !os.IsNotExist(err) {
			joined = errorsJoin(joined, fmt.Errorf("remove %s: %w", candidate, err))
		}
	}
	return joined
}

// MoveDatabaseFiles 把主库和存在的 WAL/SHM 一起改名。
func MoveDatabaseFiles(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		source := from + suffix
		if _, err := os.Stat(source); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if err := os.Rename(source, to+suffix); err != nil {
			return fmt.Errorf("move sqlite sidecar %s: %w", source, err)
		}
	}
	return nil
}

// errorsJoin 合并删除失败，避免为这个小助手再引入额外包装。
func errorsJoin(current, next error) error {
	if current == nil {
		return next
	}
	return fmt.Errorf("%w; %w", current, next)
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
	return s.MigrateWithRecovery(ctx, RecoveryFiles{})
}

func (s *SQLiteStore) MigrateWithRecovery(ctx context.Context, files RecoveryFiles) error {
	if err := s.rehearseUpgrade(ctx, files); err != nil {
		return fmt.Errorf("preflight database upgrade: %w", err)
	}
	return s.migrate(ctx, false)
}

func (s *SQLiteStore) migrate(ctx context.Context, verifyFKOnNoop bool) error {
	// Keep schema, data backfills, migration receipts and validation in the
	// same transaction. A later error must also undo earlier SQL files.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := migrateTransaction(ctx, tx, verifyFKOnNoop); err != nil {
		return err
	}
	return tx.Commit()
}

func migrateTransaction(ctx context.Context, tx *sql.Tx, verifyFKOnNoop bool) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
        name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
    )`); err != nil {
		return err
	}
	applied, err := appliedMigrations(ctx, tx)
	if err != nil {
		return err
	}
	available, err := AvailableMigrations()
	if err != nil {
		return err
	}
	appliedSet := make(map[string]bool, len(applied))
	for _, name := range applied {
		appliedSet[name] = true
	}
	const lastLibraryMigration = "0076_local_file_identity.sql"
	var original catalogDigests
	appliedNew := 0
	for _, name := range available {
		if appliedSet[name] {
			continue
		}
		statement, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if len(applied) > 0 && original == nil && name >= ownershipMigration && name <= lastLibraryMigration {
			original, err = captureCatalog(ctx, tx)
			if err != nil {
				return fmt.Errorf("capture pre-library catalog: %w", err)
			}
		}
		if name == ownershipMigration {
			err = migrateMovieOwnership(ctx, tx, string(statement))
		} else {
			_, err = tx.ExecContext(ctx, string(statement))
		}
		if err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if name == "0056_library_paths_initialization.sql" && len(applied) == 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE library_paths_initialization SET initialized = 0 WHERE id = 1`); err != nil {
				return fmt.Errorf("apply %s: %w", name, err)
			}
		}
		if name == "0070_detached_books.sql" {
			for _, kind := range []string{"comic", "photo"} {
				if err := reconcileDetachedBooks(ctx, tx, kind); err != nil {
					return fmt.Errorf("apply %s: %w", name, err)
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, name); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if name == lastLibraryMigration && original != nil {
			if err := original.verify(ctx, tx); err != nil {
				return err
			}
		}
		appliedNew++
	}
	if err := backfillActorNormalizedNames(ctx, tx); err != nil {
		return fmt.Errorf("backfill normalized actor names: %w", err)
	}
	if err := backfillActorFeedbackNormalizedTargets(ctx, tx); err != nil {
		return fmt.Errorf("backfill normalized actor feedback targets: %w", err)
	}
	if appliedNew == 0 && !verifyFKOnNoop {
		return nil
	}
	return verifyForeignKeyIntegrity(ctx, tx)
}

func verifyForeignKeyIntegrity(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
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
