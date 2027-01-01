package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleRevealLibraryPathInFileManager(w http.ResponseWriter, r *http.Request) {
	if !requireLocalDesktopOperation(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	dto, err := h.store.GetLibraryPath(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get library path for reveal failed", zap.Error(err), zap.String("id", id))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load library path")
		return
	}

	absDir := filepath.Clean(strings.TrimSpace(dto.Path))
	if absDir == "" || !filepath.IsAbs(absDir) {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path is invalid")
		return
	}

	info, err := os.Stat(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path directory not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("stat library path for reveal failed", zap.Error(err), zap.String("path", absDir))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to access library path")
		return
	}
	if !info.IsDir() {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path directory not found")
		return
	}

	revealCtx, revealCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer revealCancel()
	if err := openDirectoryFn(revealCtx, absDir); err != nil {
		if h.logger != nil {
			h.logger.Warn("open library path in file manager failed", zap.Error(err), zap.String("path", absDir))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to open file manager")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleAddLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	var body contracts.AddLibraryPathRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "path is required")
		return
	}

	dto, err := h.store.AddLibraryPath(r.Context(), path, strings.TrimSpace(body.Title))
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotAbsolute) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "library path must be an absolute path")
			return
		}
		if errors.Is(err, storage.ErrLibraryPathDuplicate) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "library path already exists")
			return
		}
		h.logger.Error("add library path failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to add library path")
		return
	}

	h.reloadLibraryWatchIfAny(r.Context())

	resp := contracts.AddLibraryPathResponse{LibraryPathDTO: dto}
	if h.scanStarter != nil {
		if task, err := h.scanStarter.StartScan(r.Context(), []string{dto.Path}); err != nil {
			if errors.Is(err, contracts.ErrScanAlreadyRunning) {
				if h.logger != nil {
					h.logger.Warn("add library path: initial scan skipped (scan already in progress)", zap.String("path", dto.Path))
				}
			} else if h.logger != nil {
				h.logger.Warn("add library path: failed to start initial scan", zap.Error(err), zap.String("path", dto.Path))
			}
		} else {
			resp.ScanTask = &task
		}
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) handleGetLibraryPathStorageStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}
	dto, err := h.libraryPathStorageStatus.ListLibraryPathStorageStatus(r.Context())
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to read library path storage status")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleCheckLibraryPathStorageStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}

	var body contracts.CheckLibraryPathStorageStatusRequest
	if r.Body != nil && r.Body != http.NoBody {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid storage status check request")
			return
		}
	}

	dto, err := h.libraryPathStorageStatus.CheckLibraryPathStorageStatus(r.Context(), body.LibraryPathIDs)
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to check library path storage status")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleRebindLibraryPathStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "library path id is required")
		return
	}
	dto, err := h.libraryPathStorageStatus.RebindLibraryPathStorage(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to rebind library path storage")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleDeleteLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	_, err := h.store.DeleteLibraryPathAndPruneOrphanMovies(r.Context(), id)
	if errors.Is(err, contracts.ErrDirectoryChanged) {
		writeAppError(w, 409, contracts.ErrorCodeConflict, "transfer active")
		return
	}
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		h.logger.Error("delete library path failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to delete library path")
		return
	}
	h.reloadLibraryWatchIfAny(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handlePatchLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	var body contracts.UpdateLibraryPathRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	dto, err := h.store.UpdateLibraryPathTitle(r.Context(), id, body.Title)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		h.logger.Error("update library path title failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to update library path")
		return
	}

	writeJSON(w, http.StatusOK, dto)
}

type DirectoryRepairer interface {
	RepairDirectory(context.Context, string, contracts.DirectoryRepairRequest) (contracts.DirectoryRepairReport, error)
}

func (h *Handler) handleDirectoryRepair(w http.ResponseWriter, r *http.Request) {
	if h.directoryRepairer == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "directory repair unavailable")
		return
	}
	var req contracts.DirectoryRepairRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF ||
		!(req.Action == "preview" && req.PreviewID == "" || req.Action == "apply" && len(req.PreviewID) == 64) {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid directory repair request")
		return
	}
	report, err := h.directoryRepairer.RepairDirectory(r.Context(), r.PathValue("id"), req)
	if err != nil {
		if errors.Is(err, contracts.ErrDirectoryChanged) || errors.Is(err, contracts.ErrScanAlreadyRunning) || errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "directory unavailable, busy or changed")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "directory repair failed")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) handleStartScan(w http.ResponseWriter, r *http.Request) {
	var request contracts.StartScanRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	task, err := h.scanStarter.StartScan(r.Context(), request.Paths)
	if err != nil {
		if errors.Is(err, contracts.ErrScanAlreadyRunning) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "scan already in progress")
			return
		}
		if h.logger != nil {
			h.logger.Warn("start scan failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to start scan")
		return
	}

	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) handleGetTaskStatus(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskId")
	if taskID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "taskId is required")
		return
	}

	task, ok := h.tasks.Get(taskID)
	if !ok && h.store != nil {
		if strings.HasPrefix(taskID, contracts.TaskTypeImportMovies+"-") {
			if receipt, err := h.store.MovieUploadReceipt(r.Context(), "", taskID, h.importUploads.currentTime()); err == nil {
				task, ok = receipt.Task, true
			}
		} else if strings.HasPrefix(taskID, "scan.") && strings.Contains(taskID, "-import.") {
			if persisted, err := h.store.ScanTask(r.Context(), taskID); err == nil {
				task, ok = persisted, true
			}
		}
	}
	if !ok {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) handleGetRecentTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	limit := 30
	if q := strings.TrimSpace(r.URL.Query().Get("limit")); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	tasks := h.tasks.ListRecentFinished(limit)
	body := contracts.RecentTasksDTO{Tasks: tasks}
	if h.scrapeQueue != nil {
		snapshot := h.scrapeQueue()
		body.ScrapeQueue = &snapshot
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *Handler) reloadLibraryWatchIfAny(ctx context.Context) {
	if h.libraryWatchReloader == nil {
		return
	}
	if err := h.libraryWatchReloader.ReloadLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("library watch reload failed", zap.Error(err))
	}
}

func (h *Handler) reloadComicLibraryWatchIfAny(ctx context.Context) {
	if h.comicLibraryWatchReloader == nil {
		return
	}
	if err := h.comicLibraryWatchReloader.ReloadComicLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("comic library watch reload failed", zap.Error(err))
	}
}

func (h *Handler) reloadPhotoLibraryWatchIfAny(ctx context.Context) {
	if h.photoLibraryWatchReloader == nil {
		return
	}
	if err := h.photoLibraryWatchReloader.ReloadPhotoLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("photo library watch reload failed", zap.Error(err))
	}
}
