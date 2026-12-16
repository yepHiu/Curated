package storage

import (
	"context"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestMigrationLogsFollowCommits(t *testing.T) {
	ctx := context.Background()
	core, logs := observer.New(zap.InfoLevel)
	store, err := NewSQLiteStoreWithLogger(filepath.Join(t.TempDir(), "test.db"), zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	entries := logs.TakeAll()
	if len(entries) != 1 || entries[0].Message != "db.migration.completed" || entries[0].ContextMap()["foreignKeysChecked"] != true {
		t.Fatalf("fresh install: %v", entries)
	}
	if err := store.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Fatalf("no-op: %v", logs.All())
	}
	// The first script is idempotent. The next script cannot recreate its revision table.
	if _, err := store.db.Exec("DELETE FROM schema_migrations WHERE name IN ('0072_movie_user_covers.sql','0073_movie_list_order.sql')"); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateForStartup(ctx); err == nil {
		t.Fatal("expected failure")
	}
	committed := logs.FilterMessage("db.migration.committed").All()
	failures := logs.FilterMessage("db.migration.failed").All()
	if len(committed) != 1 || committed[0].ContextMap()["migration"] != "0072_movie_user_covers.sql" || len(failures) != 1 || logs.FilterMessage("db.migration.completed").Len() != 0 {
		t.Fatalf("events: %v", logs.All())
	}
	fields := failures[0].ContextMap()
	if fields["applied"] != int64(1) || fields["migration"] != "0073_movie_list_order.sql" || fields["stage"] != "execute" || fields["sqliteCode"] == nil {
		t.Fatalf("failure: %v", fields)
	}
}
