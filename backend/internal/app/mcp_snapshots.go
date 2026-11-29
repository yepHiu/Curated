package app

import (
	"context"

	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (a *App) enrichMCPWriteCtx(wctx storage.MCPSnapshotWriteContext) storage.MCPSnapshotWriteContext {
	cfg := a.MCPConfig()
	if wctx.MaxWritesInBatch <= 0 {
		wctx.MaxWritesInBatch = cfg.MaxWritesPerBatch
	}
	return wctx
}

// MCPBeginChangeBatch opens a named snapshot batch for an MCP session.
func (a *App) MCPBeginChangeBatch(ctx context.Context, sessionID, title string) (contracts.MCPSnapshotBatchDTO, error) {
	return a.store.CreateMCPSnapshotBatch(ctx, sessionID, title)
}

// MCPEndChangeBatch closes the active snapshot batch for an MCP session.
func (a *App) MCPEndChangeBatch(ctx context.Context, sessionID, batchID string) (contracts.MCPSnapshotBatchDTO, error) {
	return a.store.CloseMCPSnapshotBatch(ctx, sessionID, batchID)
}

func (a *App) MCPUpdateMovieUserData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, patch storage.MCPMovieUserDataPatch) (storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotUpdateMovieUserData(ctx, a.enrichMCPWriteCtx(wctx), patch)
}

func (a *App) MCPSetMovieComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, movieID, body string) (storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotSetMovieComment(ctx, a.enrichMCPWriteCtx(wctx), movieID, body)
}

func (a *App) MCPUpsertTopic(ctx context.Context, wctx storage.MCPSnapshotWriteContext, input storage.MCPTopicUpsertInput) (contracts.LibraryTopicDTO, storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotUpsertTopic(ctx, a.enrichMCPWriteCtx(wctx), input)
}

func (a *App) MCPCreateSavedView(ctx context.Context, wctx storage.MCPSnapshotWriteContext, name string, filters contracts.SavedViewFiltersV1) (contracts.SavedViewDTO, storage.MCPSnapshotWriteReceipt, error) {
	normalizedName, err := storage.NormalizeSavedViewName(name)
	if err != nil {
		return contracts.SavedViewDTO{}, storage.MCPSnapshotWriteReceipt{}, err
	}
	normalizedFilters, err := storage.NormalizeSavedViewFilters(filters)
	if err != nil {
		return contracts.SavedViewDTO{}, storage.MCPSnapshotWriteReceipt{}, err
	}
	id, err := newAgentSavedViewID()
	if err != nil {
		return contracts.SavedViewDTO{}, storage.MCPSnapshotWriteReceipt{}, err
	}
	return a.store.MCPSnapshotCreateSavedView(ctx, a.enrichMCPWriteCtx(wctx), id, normalizedName, normalizedFilters)
}

func (a *App) MCPUpdateSavedView(ctx context.Context, wctx storage.MCPSnapshotWriteContext, id string, name *string, filters *contracts.SavedViewFiltersV1) (contracts.SavedViewDTO, storage.MCPSnapshotWriteReceipt, error) {
	var normalizedName *string
	if name != nil {
		v, err := storage.NormalizeSavedViewName(*name)
		if err != nil {
			return contracts.SavedViewDTO{}, storage.MCPSnapshotWriteReceipt{}, err
		}
		normalizedName = &v
	}
	var normalizedFilters *contracts.SavedViewFiltersV1
	if filters != nil {
		v, err := storage.NormalizeSavedViewFilters(*filters)
		if err != nil {
			return contracts.SavedViewDTO{}, storage.MCPSnapshotWriteReceipt{}, err
		}
		normalizedFilters = &v
	}
	return a.store.MCPSnapshotUpdateSavedView(ctx, a.enrichMCPWriteCtx(wctx), id, normalizedName, normalizedFilters)
}

func (a *App) MCPUpdateComicMetadata(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID string, userTitle *string, metadata *contracts.BookMetadata) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.ComicLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrComicLibraryDisabled
	}
	return a.store.MCPSnapshotUpdateBookMetadata(ctx, a.enrichMCPWriteCtx(wctx), "comic", comicID, userTitle, metadata)
}

func (a *App) MCPSetComicComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID, body string) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.ComicLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrComicLibraryDisabled
	}
	return a.store.MCPSnapshotSetBookComment(ctx, a.enrichMCPWriteCtx(wctx), "comic", comicID, body)
}

func (a *App) MCPUpdatePhotoMetadata(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID string, userTitle *string, metadata *contracts.BookMetadata) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.PhotoLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrPhotoLibraryDisabled
	}
	return a.store.MCPSnapshotUpdateBookMetadata(ctx, a.enrichMCPWriteCtx(wctx), "photo", photoID, userTitle, metadata)
}

func (a *App) MCPSetPhotoComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID, body string) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.PhotoLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrPhotoLibraryDisabled
	}
	return a.store.MCPSnapshotSetBookComment(ctx, a.enrichMCPWriteCtx(wctx), "photo", photoID, body)
}

func (a *App) MCPUpdateActorData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, patch storage.MCPActorDataPatch) (storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotUpdateActorData(ctx, a.enrichMCPWriteCtx(wctx), patch)
}

// ListMCPSnapshotBatches lists MCP change snapshot batches newest-first.
func (a *App) ListMCPSnapshotBatches(ctx context.Context, limit, offset int) (contracts.MCPSnapshotBatchListDTO, error) {
	return a.store.ListMCPSnapshotBatches(ctx, limit, offset)
}

// GetMCPSnapshotBatchDetail loads one batch and its ordered row-level diffs.
func (a *App) GetMCPSnapshotBatchDetail(ctx context.Context, batchID string) (contracts.MCPSnapshotBatchDetailDTO, error) {
	return a.store.GetMCPSnapshotBatchDetail(ctx, batchID)
}

// RevertMCPSnapshotBatch rolls back one batch or all entries from this batch onward.
func (a *App) RevertMCPSnapshotBatch(ctx context.Context, batchID, mode string, force bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	return a.store.RevertMCPSnapshotBatch(ctx, batchID, mode, force)
}

// RevertMCPSnapshotEntry rolls back one snapshot entry.
func (a *App) RevertMCPSnapshotEntry(ctx context.Context, entryID int64, force bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	return a.store.RevertMCPSnapshotEntry(ctx, entryID, force)
}
