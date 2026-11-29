package app

import (
	"context"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// ListLibraryPathStorageStatus checks every configured library path's backing storage.
func (a *App) ListLibraryPathStorageStatus(ctx context.Context) (contracts.LibraryPathStorageStatusListDTO, error) {
	return a.CheckLibraryPathStorageStatus(ctx, nil)
}

// CheckLibraryPathStorageStatus checks configured library paths, optionally restricted by library path IDs.
func (a *App) CheckLibraryPathStorageStatus(ctx context.Context, libraryPathIDs []string) (contracts.LibraryPathStorageStatusListDTO, error) {
	if a == nil || a.store == nil {
		return contracts.LibraryPathStorageStatusListDTO{Items: []contracts.LibraryPathStorageStatusDTO{}}, nil
	}

	paths, err := a.store.ListLibraryPaths(ctx)
	if err != nil {
		return contracts.LibraryPathStorageStatusListDTO{}, err
	}
	wanted := make(map[string]struct{}, len(libraryPathIDs))
	for _, id := range libraryPathIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			wanted[id] = struct{}{}
		}
	}

	items := make([]contracts.LibraryPathStorageStatusDTO, 0, len(paths))
	for _, path := range paths {
		if len(wanted) > 0 {
			if _, ok := wanted[path.ID]; !ok {
				continue
			}
		}
		item, err := a.checkLibraryPathStorage(ctx, path)
		if err != nil {
			return contracts.LibraryPathStorageStatusListDTO{}, err
		}
		items = append(items, item)
	}

	return contracts.LibraryPathStorageStatusListDTO{Items: items}, nil
}

// RebindLibraryPathStorage stores the current backing storage identity as the expected identity for one library path.
func (a *App) RebindLibraryPathStorage(ctx context.Context, libraryPathID string) (contracts.LibraryPathStorageStatusDTO, error) {
	if a == nil || a.store == nil {
		return contracts.LibraryPathStorageStatusDTO{}, storage.ErrLibraryPathNotFound
	}
	path, err := a.store.GetLibraryPath(ctx, strings.TrimSpace(libraryPathID))
	if err != nil {
		return contracts.LibraryPathStorageStatusDTO{}, err
	}
	if a.storageHealth == nil {
		return unavailableLibraryPathStorageStatus(path), nil
	}
	return a.storageHealth.RebindPath(ctx, path)
}

func (a *App) checkLibraryPathStorage(ctx context.Context, path contracts.LibraryPathDTO) (contracts.LibraryPathStorageStatusDTO, error) {
	if a.storageHealth == nil {
		return unavailableLibraryPathStorageStatus(path), nil
	}
	return a.storageHealth.CheckPath(ctx, path)
}

func unavailableLibraryPathStorageStatus(path contracts.LibraryPathDTO) contracts.LibraryPathStorageStatusDTO {
	return contracts.LibraryPathStorageStatusDTO{
		LibraryPathID: path.ID,
		Path:          path.Path,
		Title:         path.Title,
		Status:        contracts.LibraryPathStorageStatusUnknown,
		Message:       "Storage status checker is not available.",
		CheckedAt:     nowUTC(),
		CanRescan:     false,
		CanImport:     false,
	}
}
