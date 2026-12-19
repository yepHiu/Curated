package storage

import (
	"context"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// TestMigrationLogsFollowCommits 验证单事务批量迁移的成功、幂等跳过与失败回滚日志。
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
	// 移除 0072 及之后的迁移记录后直接运行 Migrate，确保 0072 执行后 0073 触发冲突并整批回滚，不会错误输出 committed 日志。
	if _, err := store.db.Exec("DELETE FROM schema_migrations WHERE name >= '0072_movie_user_covers.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err == nil {
		t.Fatal("expected failure")
	}
	committed := logs.FilterMessage("db.migration.committed").All()
	failures := logs.FilterMessage("db.migration.failed").All()
	if len(committed) != 0 || len(failures) != 1 || logs.FilterMessage("db.migration.completed").Len() != 0 {
		t.Fatalf("events: %v", logs.All())
	}
	fields := failures[0].ContextMap()
	if fields["applied"] != int64(1) || fields["migration"] != "0073_movie_list_order.sql" || fields["stage"] != "execute" || fields["sqliteCode"] == nil {
		t.Fatalf("failure: %v", fields)
	}
}
