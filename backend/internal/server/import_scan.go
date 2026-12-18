package server

import (
	"context"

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
