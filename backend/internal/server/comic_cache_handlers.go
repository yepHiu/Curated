package server

import (
	"net/http"
	"path/filepath"
	"strings"

	"curated-backend/internal/comiccache"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

func (h *Handler) handleGetComicCacheStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if !h.requireComicStore(w) {
		return
	}
	status, err := h.comicCacheService().Status(r.Context())
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to read comic cache status")
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) handleCleanupComicCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if !h.requireComicStore(w) {
		return
	}
	status, err := h.comicCacheService().Cleanup(r.Context())
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeComicCacheCleanupFailed, "failed to clean comic cache")
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) comicCacheService() *comiccache.Service {
	cacheRoot := ""
	if dir := strings.TrimSpace(h.cfg.CacheDir); dir != "" {
		cacheRoot = filepath.Join(dir, "comics")
	}
	return comiccache.NewService(cacheRoot, h.comicCacheSettings().MaxBytes, h.store)
}

func (h *Handler) comicCacheSettings() contracts.ComicCacheSettingsDTO {
	if h.comicSettingsCtl != nil {
		return normalizeComicCacheSettingsDTO(h.comicSettingsCtl.ComicCacheSettings())
	}
	return comicCacheSettingsDTOFromConfig(config.NormalizeComicCacheConfig(h.cfg.ComicCache))
}

// handleImageCache manages derived thumbnails for both readers on the local server.
func (h *Handler) handleImageCache(w http.ResponseWriter, r *http.Request) {
	if !h.requireComicStore(w) {
		return
	}
	svc := h.comicCacheService()
	var status contracts.ImageCacheStatusDTO
	var err error
	if r.Method == http.MethodPost {
		status.Disk, err = svc.Cleanup(r.Context())
		if err == nil {
			err = h.photoThumbnails.Clear(r.Context())
		}
	} else {
		status.Disk, err = svc.Status(r.Context())
	}
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to manage image cache")
		return
	}
	status.Memory.UsedBytes, status.Memory.MaxBytes, status.Memory.EntryCount = h.photoThumbnails.Usage()
	writeJSON(w, http.StatusOK, status)
}
