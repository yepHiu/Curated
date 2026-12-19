package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scanner"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestScanLogSkipReasons(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ABC-100.mp4", "unknown.mp4", "other.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "ABC-100", Path: filepath.Join(dir, "ABC-100.mp4")}); err != nil {
		t.Fatal(err)
	}
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	a := &App{cfg: config.Default(), store: store, logger: logger, tasks: tasks.NewManagerWithLogger(logger), scanner: scanner.NewService(logger)}
	taskID := startScanTask(a, store, ctx, []string{dir})
	a.runScan(ctx, io.Discard, taskID, []string{dir})
	summary := logs.FilterMessage("scan.library completed").All()
	if len(summary) != 1 {
		t.Fatalf("logs: %v", logs.All())
	}
	fields := summary[0].ContextMap()
	reasons := fields["skipReasons"].(map[string]int)
	if fields["taskId"] != taskID || fields["skipped"] != int64(3) || reasons["number_not_recognized"] != 2 || reasons["already_indexed"] != 1 {
		t.Fatalf("summary: %v", fields)
	}
	for _, entry := range logs.All() {
		if strings.Contains(fmt.Sprint(entry.ContextMap()), dir) {
			t.Fatal("directory in scan logs")
		}
	}
}
