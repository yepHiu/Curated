package tasks

import (
	"context"

	"curated-backend/internal/contracts"
	"curated-backend/internal/logging"
	"go.uber.org/zap"
)

// Log the in-memory state change, independently of persistence or delivery to subscribers.
func (m *Manager) logTransition(ctx context.Context, previous string, task contracts.TaskDTO) {
	if m.logger == nil || task.TaskID == "" {
		return
	}
	level := zap.InfoLevel
	event := "task.status_changed"
	switch task.Status {
	case contracts.TaskPending:
		event = "task.created"
	case contracts.TaskRunning:
		level = zap.DebugLevel
	case contracts.TaskFailed, contracts.TaskPartialFailed:
		level = zap.WarnLevel
	}
	entry := logging.ForRequest(ctx, m.logger).Check(level, event)
	if entry == nil {
		return
	}
	fields := []zap.Field{zap.String("taskId", task.TaskID), zap.String("taskType", task.Type), zap.String("status", task.Status)}
	if previous != "" {
		fields = append(fields, zap.String("previousStatus", previous))
	}
	// AI organization failures can carry a free-form message in ErrorCode.
	if task.ErrorCode != "" && task.Type != "ai.organize-tags" {
		fields = append(fields, zap.String("errorCode", task.ErrorCode))
	}
	// Never serialize task messages or arbitrary metadata (paths, provider responses, etc.).
	for _, key := range []string{
		"movieId", "parentScanTaskId", "scanTaskId", "action", "trigger", "stage",
		"targetLibraryPathId", "targetComicLibraryPathId", "targetPhotoLibraryPathId",
	} {
		if value, ok := task.Metadata[key].(string); ok && value != "" {
			fields = append(fields, zap.String(key, value))
		}
	}
	for _, key := range []string{
		"totalFiles", "completedFiles", "failedFiles", "copiedBytes",
		"libraryPathCount", "filesDiscovered", "imported", "updated", "skipped",
		"totalItems", "completedItems", "succeededItems", "removedItems", "skippedItems", "failedItems",
	} {
		switch value := task.Metadata[key].(type) {
		case int:
			fields = append(fields, zap.Int(key, value))
		case int64:
			fields = append(fields, zap.Int64(key, value))
		}
	}
	entry.Write(fields...)
}
