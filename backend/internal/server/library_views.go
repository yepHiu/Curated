package server

import (
	"net/http"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) registerLibraryViews(mux *http.ServeMux) {
	for _, pattern := range []string{"GET /api/library-views", "POST /api/library-views", "PUT /api/library-views/{id}", "DELETE /api/library-views/{id}"} {
		mux.HandleFunc(pattern, localServerManagement(h.libraryViews))
	}
}

func (h *Handler) libraryViews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if h.store == nil {
		writeAppError(w, 503, contracts.ErrorCodeInternal, "library service unavailable")
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		result, err := h.store.LibraryViews(ctx)
		if err != nil {
			localFailure(w, err)
			return
		}
		writeJSON(w, 200, result)
	case http.MethodDelete:
		if err := h.store.DeleteLibraryView(ctx, r.PathValue("id")); err != nil {
			localFailure(w, err)
			return
		}
		w.WriteHeader(204)
	default:
		var input contracts.LibraryViewInput
		if err := decodeStrictJSON64K(w, r, &input); err != nil {
			localFailure(w, storage.ErrLibraryInvalid)
			return
		}
		id, err := h.store.SaveLibraryView(ctx, r.PathValue("id"), input)
		if err != nil {
			localFailure(w, err)
			return
		}
		status := 200
		if r.Method == http.MethodPost {
			status = 201
		}
		writeJSON(w, status, map[string]string{"id": id})
	}
}
