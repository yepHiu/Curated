package upgrade

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
)

var (
	// ErrInsufficientDiskSpace aborts upgrade before touching anything when staging space is insufficient.
	ErrInsufficientDiskSpace = errors.New("insufficient disk space for safe upgrade")
	// ErrReconciliationFailed blocks switchover when any existing data differs unexpectedly.
	ErrReconciliationFailed = errors.New("upgrade data reconciliation failed")
	// ErrPostUpgradeWritesPresent blocks blind snapshot rollback after post-upgrade writes occurred.
	ErrPostUpgradeWritesPresent = errors.New("rollback blocked: database has writes recorded after upgrade")
)

// Options configures a copy-based upgrade run.
type Options struct {
	DatabasePath  string
	ConfigPaths   []string
	StagingRoot   string
	Rules         ReconcileRules
	DiskFreeBytes func(path string) (uint64, error)
	MigrateFn     func(ctx context.Context, candidateDBPath string) error
}

// State persists the latest verified upgrade state and post-upgrade write guard next to the database.
type State struct {
	GenerationID      string          `json:"generationId"`
	CompletedAt       string          `json:"completedAt"`
	BackupDBPath      string          `json:"backupDbPath"`
	BackupConfigPaths []string        `json:"backupConfigPaths,omitempty"`
	AppliedMigrations []string        `json:"appliedMigrations"`
	PostUpgradeWrites bool            `json:"postUpgradeWrites"`
	Report            ReconcileReport `json:"report"`
}

// Journal records in-flight upgrade progress so crashes leave clear diagnostics and never touch the source DB.
type Journal struct {
	GenerationID string `json:"generationId"`
	Stage        string `json:"stage"`
	StartedAt    string `json:"startedAt"`
	UpdatedAt    string `json:"updatedAt"`
	Failure      string `json:"failure,omitempty"`
}

// Result reports the outcome of RunIfPending.
type Result struct {
	Action            string
	GenerationID      string
	AppliedMigrations []string
	BackupDBPath      string
	Report            ReconcileReport
}

func statePathForDB(dbPath string) string { return dbPath + ".upgrade-state.json" }

// ReadState reads the persisted upgrade state file if present.
func ReadState(dbPath string) (State, bool, error) {
	var st State
	data, err := os.ReadFile(statePathForDB(dbPath))
	if errors.Is(err, os.ErrNotExist) {
		return st, false, nil
	}
	if err != nil {
		return st, false, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, false, err
	}
	return st, true, nil
}

// MarkPostUpgradeWrites records that business writes occurred after an upgrade,
// permanently blocking blind snapshot overwrite rollbacks.
func MarkPostUpgradeWrites(dbPath string) error {
	st, ok, err := ReadState(dbPath)
	if err != nil || !ok || st.PostUpgradeWrites {
		return err
	}
	st.PostUpgradeWrites = true
	return writeJSONAtomic(statePathForDB(dbPath), st)
}

// CheckRollbackAllowed verifies whether restoring the pre-upgrade snapshot is still safe.
func CheckRollbackAllowed(dbPath string) error {
	st, ok, err := ReadState(dbPath)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no upgrade state recorded for database")
	}
	if st.PostUpgradeWrites {
		return ErrPostUpgradeWritesPresent
	}
	if _, err := os.Stat(st.BackupDBPath); err != nil {
		return fmt.Errorf("pre-upgrade backup unavailable: %w", err)
	}
	return nil
}

// RunIfPending runs a safe copy-based upgrade when an existing database has unapplied SQL migrations.
// Fresh (non-existent) databases and already up-to-date databases return immediately.
func RunIfPending(ctx context.Context, opts Options) (Result, error) {
	dbPath := filepath.Clean(strings.TrimSpace(opts.DatabasePath))
	if dbPath == "" || dbPath == "." {
		return Result{}, errors.New("database path is required")
	}
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return Result{Action: "fresh_install"}, nil
	} else if err != nil {
		return Result{}, fmt.Errorf("stat database: %w", err)
	}

	// Detect pending migrations strictly read-only without modifying source DB.
	roStore, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		return Result{}, fmt.Errorf("open source database (refusing fallback to empty db): %w", err)
	}
	pending, pendErr := roStore.PendingMigrationNames(ctx)
	if pendErr != nil {
		_ = roStore.Close()
		return Result{}, fmt.Errorf("check pending migrations: %w", pendErr)
	}
	if len(pending) == 0 {
		_ = roStore.Close()
		return Result{Action: "noop"}, nil
	}

	lock, err := processlock.Acquire(dbPath + ".upgrade.lock")
	if err != nil {
		_ = roStore.Close()
		return Result{}, fmt.Errorf("acquire upgrade lock: %w", err)
	}
	defer lock.Release()

	stagingRoot := strings.TrimSpace(opts.StagingRoot)
	if stagingRoot == "" {
		stagingRoot = filepath.Join(filepath.Dir(dbPath), "upgrade-staging")
	}
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		_ = roStore.Close()
		return Result{}, err
	}

	genID := newUpgradeID()
	genDir := filepath.Join(stagingRoot, genID)
	backupDir := filepath.Join(genDir, "backup")
	candDir := filepath.Join(genDir, "candidate")
	prevDir := filepath.Join(genDir, "previous")
	for _, d := range []string{backupDir, candDir, prevDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			_ = roStore.Close()
			return Result{}, err
		}
	}

	journal := Journal{
		GenerationID: genID,
		Stage:        "preflight",
		StartedAt:    time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	writeStage := func(stage string, fail error) {
		journal.Stage = stage
		journal.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if fail != nil {
			journal.Failure = fail.Error()
		}
		_ = writeJSONAtomic(filepath.Join(genDir, "journal.json"), journal)
	}
	writeStage("preflight", nil)

	// Preflight disk-space check (>= 2.5x db + wal + configs).
	totalBytes := fileSizeOrZero(dbPath) + fileSizeOrZero(dbPath+"-wal")
	for _, cp := range opts.ConfigPaths {
		totalBytes += fileSizeOrZero(cp)
	}
	required := uint64(totalBytes*5/2) + 4*1024*1024
	freeFn := opts.DiskFreeBytes
	if freeFn == nil {
		freeFn = defaultDiskFreeBytes
	}
	free, freeErr := freeFn(stagingRoot)
	if freeErr != nil {
		_ = roStore.Close()
		writeStage("preflight", freeErr)
		return Result{}, fmt.Errorf("check free disk space: %w", freeErr)
	}
	if free < required {
		_ = roStore.Close()
		writeStage("preflight", ErrInsufficientDiskSpace)
		return Result{}, fmt.Errorf("%w: need %d bytes, have %d", ErrInsufficientDiskSpace, required, free)
	}

	// Stage 2: Consistent WAL-merged snapshot via VACUUM INTO + config copies.
	writeStage("snapshot", nil)
	backupDB := filepath.Join(backupDir, "curated.db")
	if err := roStore.SQLiteBackupTo(ctx, backupDB); err != nil {
		_ = roStore.Close()
		writeStage("snapshot", err)
		return Result{}, fmt.Errorf("snapshot database: %w", err)
	}
	_ = roStore.Close()

	backupConfigs := make([]string, 0, len(opts.ConfigPaths))
	for _, cp := range opts.ConfigPaths {
		if strings.TrimSpace(cp) == "" {
			continue
		}
		if _, statErr := os.Stat(cp); errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		dst := filepath.Join(backupDir, filepath.Base(cp))
		if err := copyFile(cp, dst); err != nil {
			writeStage("snapshot", err)
			return Result{}, fmt.Errorf("backup config: %w", err)
		}
		backupConfigs = append(backupConfigs, dst)
	}

	beforeManifest, err := CaptureManifest(ctx, backupDB, opts.ConfigPaths)
	if err != nil {
		writeStage("snapshot", err)
		return Result{}, fmt.Errorf("capture pre-upgrade manifest: %w", err)
	}
	if !beforeManifest.QuickCheckOK {
		err := errors.New("source snapshot failed SQLite quick_check")
		writeStage("snapshot", err)
		return Result{}, err
	}

	// Stage 3: Copy verified snapshot to candidate and migrate ONLY the copy.
	writeStage("migrate_copy", nil)
	candidateDB := filepath.Join(candDir, "curated.db")
	if err := copyFile(backupDB, candidateDB); err != nil {
		writeStage("migrate_copy", err)
		return Result{}, fmt.Errorf("copy snapshot to candidate: %w", err)
	}
	migrateFn := opts.MigrateFn
	if migrateFn == nil {
		migrateFn = func(ctx context.Context, path string) error {
			candStore, err := storage.NewSQLiteStore(path)
			if err != nil {
				return err
			}
			defer func() { _ = candStore.Close() }()
			return candStore.Migrate(ctx)
		}
	}
	if err := migrateFn(ctx, candidateDB); err != nil {
		writeStage("migrate_copy", err)
		return Result{}, fmt.Errorf("migrate candidate copy: %w", err)
	}

	// Stage 4: Full reconciliation against pre-upgrade manifest.
	writeStage("reconcile", nil)
	afterManifest, err := CaptureManifest(ctx, candidateDB, opts.ConfigPaths)
	if err != nil {
		writeStage("reconcile", err)
		return Result{}, fmt.Errorf("capture post-upgrade manifest: %w", err)
	}
	rules := opts.Rules
	if !rules.AllowAnyAddedTable && len(rules.AllowedAddedTables) == 0 {
		rules.AllowAnyAddedTable = true
	}
	if !rules.AllowAnyAddedColumn && len(rules.AllowedAddedColumns) == 0 {
		rules.AllowAnyAddedColumn = true
	}
	report := Reconcile(beforeManifest, afterManifest, rules)
	if !report.OK {
		writeStage("reconcile", ErrReconciliationFailed)
		return Result{Action: "reconcile_failed", GenerationID: genID, Report: report}, fmt.Errorf("%w: %d difference(s)", ErrReconciliationFailed, len(report.Differences))
	}

	// Stage 5: Atomic swap with rollback on commit error.
	writeStage("commit", nil)
	prevDB := filepath.Join(prevDir, "curated.db")
	if err := storage.MoveDatabaseFiles(dbPath, prevDB); err != nil {
		writeStage("commit", err)
		return Result{}, fmt.Errorf("archive previous database: %w", err)
	}
	if err := storage.MoveDatabaseFiles(candidateDB, dbPath); err != nil {
		_ = storage.MoveDatabaseFiles(prevDB, dbPath)
		writeStage("commit", err)
		return Result{}, fmt.Errorf("commit candidate database: %w", err)
	}

	st := State{
		GenerationID:      genID,
		CompletedAt:       time.Now().UTC().Format(time.RFC3339),
		BackupDBPath:      backupDB,
		BackupConfigPaths: backupConfigs,
		AppliedMigrations: pending,
		PostUpgradeWrites: false,
		Report:            report,
	}
	if err := writeJSONAtomic(statePathForDB(dbPath), st); err != nil {
		writeStage("commit", err)
		return Result{}, err
	}
	writeStage("completed", nil)

	return Result{
		Action:            "upgraded",
		GenerationID:      genID,
		AppliedMigrations: pending,
		BackupDBPath:      backupDB,
		Report:            report,
	}, nil
}

func newUpgradeID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("upg-%s-%s", time.Now().UTC().Format("20060102T150405Z"), hex.EncodeToString(b[:]))
}

func fileSizeOrZero(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
