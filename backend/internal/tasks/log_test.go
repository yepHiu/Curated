package tasks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestLogTransitionsOnly(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	m := NewManagerWithLogger(zap.New(core))
	ctx, id := logging.NewRequest(context.Background())
	task := m.CreateContext(ctx, contracts.TaskTypeImportMovies, map[string]any{"targetPath": "private", "stage": "copying"})
	m.Start(task.TaskID, "private")
	m.Progress(task.TaskID, 12, "private")
	m.ProgressWithMetadata(task.TaskID, 50, "private", map[string]any{"completedFiles": 1, "copiedBytes": int64(300), "errorItems": []string{"private"}})
	m.PartialFail(task.TaskID, "COPY_FAILED", "private", map[string]any{"failedFiles": 1, "scanTaskId": "next"})
	entries := logs.All()
	if len(entries) != 3 || entries[0].ContextMap()["requestId"] != id || entries[1].Level != zap.DebugLevel || entries[2].Level != zap.WarnLevel {
		t.Fatalf("unexpected entries: %v", entries)
	}
	for _, entry := range entries {
		fields := entry.ContextMap()
		if fields["taskId"] != task.TaskID || strings.Contains(fmt.Sprint(fields), "private") {
			t.Fatalf("unexpected fields: %v", fields)
		}
	}
	fields := entries[2].ContextMap()
	for k, want := range map[string]any{"previousStatus": "running", "status": "partial_failed", "errorCode": "COPY_FAILED", "scanTaskId": "next", "completedFiles": int64(1), "failedFiles": int64(1), "copiedBytes": int64(300)} {
		if fields[k] != want {
			t.Errorf("%s got %v want %v", k, fields[k], want)
		}
	}
}
