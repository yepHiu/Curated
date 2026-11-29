package storage

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSQLiteWALPragmas 确认每个新建连接都启用 WAL、NORMAL 同步和锁等待。
func TestSQLiteWALPragmas(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "wal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var journalMode, synchronous string
	var busyTimeout, foreignKeys int
	if err := store.db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(journalMode, "wal") || synchronous != "1" || busyTimeout < 5000 || foreignKeys != 1 {
		t.Fatalf("journal=%s synchronous=%s busy=%d fk=%d", journalMode, synchronous, busyTimeout, foreignKeys)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(mustDBPath(t, store)), "wal.db-wal")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// TestConsistentBackupIncludesUncheckpointedWAL 确认提交仍留在 WAL 时，快照包含最新数据。
func TestConsistentBackupIncludesUncheckpointedWAL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.db.Exec(`CREATE TABLE marks(id INTEGER PRIMARY KEY, note TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO marks(note) VALUES ('pending-wal')`); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "snapshot.db")
	if err := store.CreateConsistentBackup(ctx, destination); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(destination + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("snapshot should be a single database file, wal stat=%v", err)
	}
	opened, err := sql.Open("sqlite", destination)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	var note string
	if err := opened.QueryRow(`SELECT note FROM marks`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if note != "pending-wal" {
		t.Fatalf("snapshot note=%q", note)
	}
}

// TestMoveDatabaseFilesKeepsSidecarsWithTheMainFile 确认恢复改名会带走 WAL 和 SHM。
func TestMoveDatabaseFilesKeepsSidecarsWithTheMainFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "curated.db")
	for _, name := range []string{source, source + "-wal", source + "-shm"} {
		if err := os.WriteFile(name, []byte(filepath.Base(name)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(dir, "curated.db.pre-restore")
	if err := MoveDatabaseFiles(source, target); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{target, target + "-wal", target + "-shm"} {
		if _, err := os.Stat(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range DatabaseSidecars(source) {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("sidecar remained at %s: %v", name, err)
		}
	}
	if err := os.WriteFile(source+"-wal", []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveDatabaseFiles(source); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source + "-wal"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// mustDBPath 只用于本测试确认库文件位置，不参与业务。
func mustDBPath(t *testing.T, store *SQLiteStore) string {
	t.Helper()
	var name string
	if err := store.db.QueryRow(`PRAGMA database_list`).Scan(new(int), new(string), &name); err != nil {
		t.Fatal(err)
	}
	return name
}
