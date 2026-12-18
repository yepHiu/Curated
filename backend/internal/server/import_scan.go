package server

import (
	"context"
	"time"

	"curated-backend/internal/contracts"
)

// ImportScanner is provided by App. Older embedders still have root-only starters.
type ImportScanner interface {
	TrackImportFile(kind, path string) func(bool)
	StartImportScan(context.Context, contracts.ImportScan) (contracts.TaskDTO, error)
}

func (h *Handler) scanPublished(ctx context.Context, batch contracts.ImportScan) (contracts.TaskDTO, error) {
	if h.importScanner != nil {
		// Once files are published a disconnected client must not cancel the handoff.
		if h.runtimeContext != nil {
			ctx = h.runtimeContext
		}
		return h.importScanner.StartImportScan(ctx, batch)
	}
	switch batch.Type {
	case contracts.TaskTypeScanComics:
		return h.startComicScan(ctx, []contracts.ComicLibraryPathDTO{{ID: batch.LibraryID, Path: batch.Root}})
	case contracts.TaskTypeScanPhotos:
		return h.startPhotoScan(ctx, []contracts.PhotoLibraryPathDTO{{ID: batch.LibraryID, Path: batch.Root}})
	default:
		if h.scanStarter != nil {
			return h.scanStarter.StartScan(ctx, []string{batch.Root})
		}
	}
	return contracts.TaskDTO{}, nil
}

func (h *Handler) publishImport(kind, path string, publish func() error) error {
	if h.importScanner == nil {
		return publish()
	}
	finish := h.importScanner.TrackImportFile(kind, path)
	err := publish()
	finish(err == nil)
	return err
}

// A malformed or disconnected multipart stream may already have published
// complete files. They need the same scan handoff as an intact request.
func (h *Handler) queueMultipartScan(ctx context.Context, batch contracts.ImportScan, patch map[string]any, timing *importTiming) error {
	if len(batch.Files) == 0 {
		return nil
	}
	start := time.Now()
	scan, err := h.scanPublished(ctx, batch)
	timing.scanStart = time.Since(start)
	if err != nil {
		patch["scanError"] = err.Error()
	} else if scan.TaskID != "" {
		timing.scanTaskID = scan.TaskID
		patch["scanTaskId"] = scan.TaskID
	}
	return err
}

func (h *Handler) interruptedImport(ctx context.Context, id string, patch map[string]any) contracts.TaskDTO {
	patch["stage"] = "partial_failed"
	task := h.tasks.PartialFail(id, contracts.ErrorCodeImportSourceUnavailable, "upload interrupted after publishing files", patch)
	if h.runtimeContext != nil {
		ctx = h.runtimeContext
	}
	h.saveTaskSnapshot(ctx, task)
	return task
}
