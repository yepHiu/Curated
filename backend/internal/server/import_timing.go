package server

import (
	"time"

	"go.uber.org/zap"
)

// One handler owns each sample. Keep paths, manifest data and raw errors out
// of timing logs. The scan runs asynchronously after its starter returns.
type importTiming struct {
	started    time.Time
	operation  string
	outcome    string
	bytes      int64
	chunkIndex int
	scanTaskID string
	lockWait   time.Duration
	copyTime   time.Duration
	syncTime   time.Duration
	ledger     time.Duration
	publish    time.Duration
	scanStart  time.Duration
}

func newImportTiming(operation string) importTiming {
	return importTiming{started: time.Now(), operation: operation, outcome: "failed"}
}

func (m *importTiming) log(logger *zap.Logger, taskType, taskID string) {
	if logger == nil {
		return
	}
	level := zap.InfoLevel
	if m.operation == "chunk" && m.outcome != "failed" {
		level = zap.DebugLevel
	}
	entry := logger.Check(level, "media_import_timing")
	if entry == nil {
		return
	}
	fields := []zap.Field{
		zap.String("taskId", taskID), zap.String("taskType", taskType),
		zap.String("operation", m.operation), zap.String("outcome", m.outcome),
		zap.Int64("bytes", m.bytes), zap.Int64("duration_us", time.Since(m.started).Microseconds()),
	}
	switch m.operation {
	case "chunk":
		fields = append(fields, zap.Int("chunkIndex", m.chunkIndex),
			zap.Int64("lock_wait_us", m.lockWait.Microseconds()),
			zap.Int64("copy_us", m.copyTime.Microseconds()),
			zap.Int64("sync_us", m.syncTime.Microseconds()),
			zap.Int64("ledger_us", m.ledger.Microseconds()))
	case "multipart", "commit":
		if m.scanTaskID != "" {
			fields = append(fields, zap.String("scanTaskId", m.scanTaskID))
		}
		if m.operation == "multipart" {
			fields = append(fields, zap.Int64("copy_us", m.copyTime.Microseconds()))
		} else {
			fields = append(fields, zap.Int64("lock_wait_us", m.lockWait.Microseconds()))
		}
		fields = append(fields, zap.Int64("publish_us", m.publish.Microseconds()),
			zap.Int64("scan_start_us", m.scanStart.Microseconds()))
	}
	entry.Write(fields...)
}
