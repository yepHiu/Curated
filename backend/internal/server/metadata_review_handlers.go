package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleSetMovieFieldProtection(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	var body contracts.MovieFieldProtectionRequest
	if err := decodeStrictJSONBodyLimit(w, r, &body, 16<<10); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid field protection request")
		return
	}
	if err := h.store.SetMovieFieldProtection(r.Context(), movieID, body.FieldName, body.Action); err != nil {
		switch {
		case errors.Is(err, storage.ErrMovieNotFoundForPatch):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
		case errors.Is(err, storage.ErrInvalidMetadataField), errors.Is(err, storage.ErrInvalidProtectionAction):
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		default:
			if h.logger != nil {
				h.logger.Warn("set movie field protection failed", zap.Error(err), zap.String("movieId", movieID))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to update field protection")
		}
		return
	}
	movie, err := h.store.GetMovieDetail(r.Context(), movieID)
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to reload movie")
		return
	}
	h.enrichMovieDetailLocalPosters(r.Context(), &movie)
	writeJSON(w, http.StatusOK, movie)
}

func (h *Handler) handleListMetadataScrapeBatches(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	out, err := h.store.ListMetadataScrapeBatches(r.Context(), limit, offset)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list metadata scrape batches failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list metadata scrape batches")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleGetMetadataScrapeBatch(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	batchID := strings.TrimSpace(r.PathValue("batchId"))
	out, err := h.store.GetMetadataScrapeBatch(r.Context(), batchID)
	if err != nil {
		if errors.Is(err, storage.ErrScrapeBatchNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "metadata scrape batch not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get metadata scrape batch failed", zap.Error(err), zap.String("batchId", batchID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load metadata scrape batch")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleRevertMetadataScrapeBatch(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	batchID := strings.TrimSpace(r.PathValue("batchId"))
	var body contracts.RevertMetadataScrapeRequest
	if r.ContentLength > 0 {
		if err := decodeStrictJSONBodyLimit(w, r, &body, 128<<10); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid revert request")
			return
		}
	}
	out, err := h.store.RevertMetadataScrapeChanges(r.Context(), batchID, body.ChangeIDs)
	if err != nil {
		if errors.Is(err, storage.ErrScrapeBatchNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "metadata scrape batch not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("revert metadata scrape batch failed", zap.Error(err), zap.String("batchId", batchID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to revert metadata scrape batch")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
