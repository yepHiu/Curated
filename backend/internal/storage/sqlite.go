// Package storage provides SQLite-based persistence for the Curated media library.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"go.uber.org/zap"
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
	logger               *zap.Logger
	db                   *sql.DB
	wishlistJobsReady    chan struct{}
	wishlistLinksChanged chan struct{}
	fileLifecycle        sync.RWMutex
	transferRoots        sync.RWMutex
	streamMu             sync.Mutex
	streamRoots          []string
	streamRootsFresh     bool
	streamPaths          map[string]streamPathEntry
}

// NewSQLiteStore opens the SQLite database at path, creates parent directories, and verifies connectivity.
func NewSQLiteStore(path string) (*SQLiteStore, error) {
	return NewSQLiteStoreWithLogger(path, zap.NewNop())
}

// NewSQLiteStoreWithLogger enables structured events for committed changes and migration failures.
func NewSQLiteStoreWithLogger(path string, logger *zap.Logger) (*SQLiteStore, error) {
	if logger == nil {
		logger = zap.NewNop()
	}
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

	return &SQLiteStore{db: db, logger: logger, wishlistJobsReady: make(chan struct{}, 1), wishlistLinksChanged: make(chan struct{}, 1)}, nil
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
	return s.migrate(ctx, false)
}

func (s *SQLiteStore) migrate(ctx context.Context, verifyFKOnNoop bool) (runErr error) {
	started := time.Now()
	stage, migration := "read_history", ""
	appliedNew := 0
	defer func() {
		if runErr == nil {
			return
		}
		fields := []zap.Field{zap.String("stage", stage), zap.Int("applied", appliedNew), zap.Int64("duration_ms", time.Since(started).Milliseconds())}
		if migration != "" {
			fields = append(fields, zap.String("migration", migration))
		}
		var sqliteErr interface{ Code() int }
		if errors.As(runErr, &sqliteErr) {
			fields = append(fields, zap.Int("sqliteCode", sqliteErr.Code()))
		}
		s.logger.Error("db.migration.failed", fields...)
	}()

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

	// Summarize fresh installs at Info.
	level := zap.InfoLevel
	if existingMigrations == 0 {
		level = zap.DebugLevel
	}
	for _, entry := range entries {
		if _, ok := appliedSet[entry.Name()]; ok {
			continue
		}

		migration = entry.Name()
		stage = "read_script"
		stepStarted := time.Now()
		s.logger.Log(level, "db.migration.started", zap.String("migration", migration))
		statement, err := migrationFiles.ReadFile(filepath.ToSlash(filepath.Join("migrations", entry.Name())))
		if err != nil {
			return err
		}

		stage = "begin"
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		stage = "execute"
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
		stage = "record"
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, entry.Name()); err != nil {
			_ = tx.Rollback()
			return err
		}
		stage = "commit"
		if err := tx.Commit(); err != nil {
			return err
		}
		appliedNew++
		s.logger.Log(level, "db.migration.committed", zap.String("migration", migration), zap.Int64("duration_ms", time.Since(stepStarted).Milliseconds()))
	}
	migration = ""
	stage = "actor_names"
	if err := s.backfillActorNormalizedNames(ctx); err != nil {
		return fmt.Errorf("backfill normalized actor names: %w", err)
	}
	stage = "actor_feedback"
	if err := s.backfillActorFeedbackNormalizedTargets(ctx); err != nil {
		return fmt.Errorf("backfill normalized actor feedback targets: %w", err)
	}

	checkFK := appliedNew > 0 || verifyFKOnNoop
	if checkFK {
		stage = "foreign_key_check"
		if err := s.verifyForeignKeyIntegrity(ctx); err != nil {
			return err
		}
	}
	level = zap.InfoLevel
	if appliedNew == 0 {
		level = zap.DebugLevel
	}
	s.logger.Log(level, "db.migration.completed", zap.Int("previouslyApplied", existingMigrations), zap.Int("applied", appliedNew),
		zap.Bool("foreignKeysChecked", checkFK), zap.Int64("duration_ms", time.Since(started).Milliseconds()))
	return nil
}

// PendingMigrationNames returns embedded migration filenames not yet recorded in schema_migrations.
// It is strictly read-only and never modifies the database.
func (s *SQLiteStore) PendingMigrationNames(ctx context.Context) ([]string, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	applied := make(map[string]struct{})
	var hasTable int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'`).Scan(&hasTable); err != nil {
		return nil, err
	}
	if hasTable > 0 {
		rows, err := s.db.QueryContext(ctx, `SELECT name FROM schema_migrations`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				_ = rows.Close()
				return nil, err
			}
			applied[name] = struct{}{}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	pending := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if _, ok := applied[entry.Name()]; !ok {
			pending = append(pending, entry.Name())
		}
	}
	return pending, nil
}

// SQLiteBackupTo creates a transactionally consistent, WAL-merged single-file snapshot via VACUUM INTO.
func (s *SQLiteStore) SQLiteBackupTo(ctx context.Context, destPath string) error {
	clean := filepath.Clean(strings.TrimSpace(destPath))
	if clean == "" || clean == "." {
		return errors.New("backup destination path is empty")
	}
	if _, err := os.Stat(clean); err == nil {
		return fmt.Errorf("backup destination already exists: %s", clean)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		return err
	}
	escaped := strings.ReplaceAll(clean, "'", "''")
	_, err := s.db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'")
	return err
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
