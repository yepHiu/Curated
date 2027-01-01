package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleGetActorProfile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "name is required")
		return
	}
	profile, err := h.store.GetActorProfile(r.Context(), name)
	if err != nil {
		if errors.Is(err, contracts.ErrActorNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "actor not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get actor profile failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load actor profile")
		return
	}
	h.enrichActorProfileLocalAvatar(r.Context(), &profile)
	writeJSON(w, http.StatusOK, profile)
}

func (h *Handler) handleScrapeActorProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.actorProfileRefresher == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "actor profile scrape not configured")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "name is required")
		return
	}
	task, err := h.actorProfileRefresher.StartActorProfileScrape(r.Context(), name)
	if err != nil {
		switch {
		case errors.Is(err, contracts.ErrActorNotFound):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "actor not found")
		case strings.Contains(err.Error(), "actor name is required"):
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		default:
			if h.logger != nil {
				h.logger.Warn("start actor profile scrape failed", zap.Error(err))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to start actor profile scrape")
		}
		return
	}
	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) handleListActors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = 50
	}
	if len(q["actorTag"]) > 100 {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "too many actor tags")
		return
	}
	req := contracts.ListActorsRequest{
		Q:         strings.TrimSpace(q.Get("q")),
		ActorTags: q["actorTag"],
		Sort:      strings.TrimSpace(q.Get("sort")),
		Limit:     limit,
		Offset:    offset,
	}
	result, err := h.store.ListActors(r.Context(), req)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list actors failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list actors")
		return
	}
	h.enrichActorListLocalAvatars(r.Context(), result.Actors)
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handlePatchActorUserTags(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "name is required")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "failed to read body")
		return
	}
	var in contracts.PatchActorUserTagsBody
	if err := json.Unmarshal(body, &in); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
		return
	}
	err = h.store.ReplaceActorUserTagsByName(r.Context(), name, in.UserTags)
	if err != nil {
		if errors.Is(err, contracts.ErrActorNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "actor not found")
			return
		}
		if errors.Is(err, storage.ErrInvalidUserTags) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
			return
		}
		if h.logger != nil {
			h.logger.Warn("patch actor user tags failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to update actor tags")
		return
	}
	item, err := h.store.ActorListItemByName(r.Context(), name)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("load actor after tag patch failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load actor")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handlePatchActorExternalLinks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "name is required")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "failed to read body")
		return
	}
	var in contracts.PatchActorExternalLinksBody
	if err := json.Unmarshal(body, &in); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
		return
	}
	err = h.store.ReplaceActorExternalLinksByName(r.Context(), name, in.ExternalLinks)
	if err != nil {
		if errors.Is(err, contracts.ErrActorNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "actor not found")
			return
		}
		if errors.Is(err, storage.ErrInvalidActorExternalLinks) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
			return
		}
		if h.logger != nil {
			h.logger.Warn("patch actor external links failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to update actor external links")
		return
	}
	profile, err := h.store.GetActorProfile(r.Context(), name)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("load actor after external links patch failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load actor profile")
		return
	}
	h.enrichActorProfileLocalAvatar(r.Context(), &profile)
	writeJSON(w, http.StatusOK, profile)
}
