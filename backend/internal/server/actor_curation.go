package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func writeCurationResult(w http.ResponseWriter, data any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, data)
	case errors.Is(err, storage.ErrAIWriteConflict):
		writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "changed since last read")
	case errors.Is(err, storage.ErrInvalidUserTags), errors.Is(err, storage.ErrInvalidCuration):
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid actor edit")
	case errors.Is(err, contracts.ErrActorNotFound), errors.Is(err, sql.ErrNoRows):
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "actor, credit or snapshot not found")
	default:
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "actor operation failed")
	}
}

func (h *Handler) handleActorTagOptions(w http.ResponseWriter, r *http.Request) {
	tags, err := h.store.ActorTagOptions(r.Context())
	writeCurationResult(w, tags, err)
}

func (h *Handler) handleCurationHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sub := contracts.CurationSubject{Name: q.Get("name"), PhotoID: q.Get("photoId"), Model: q.Get("model")}
	if sub.PhotoID != "" && !h.requirePhotoLibraryEnabled(w) {
		return
	}
	cursor, _ := strconv.ParseInt(q.Get("cursor"), 10, 64)
	history, err := h.store.CurationHistory(r.Context(), sub, cursor)
	writeCurationResult(w, history, err)
}

func (h *Handler) handleCurationEdit(w http.ResponseWriter, r *http.Request) {
	var edit contracts.CurationEdit
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&edit); err != nil {
		writeCurationResult(w, nil, storage.ErrInvalidCuration)
		return
	}
	if edit.PhotoID != "" && !h.requirePhotoLibraryEnabled(w) {
		return
	}
	writeCurationResult(w, struct{}{}, h.store.EditCuration(r.Context(), edit))
}

func (h *Handler) handlePhotoLinkBatch(w http.ResponseWriter, r *http.Request) {
	if !h.requirePhotoLibraryEnabled(w) {
		return
	}
	page, err := h.store.BackfillPhotoLinks(r.Context(), r.URL.Query().Get("after"))
	writeCurationResult(w, page, err)
}
