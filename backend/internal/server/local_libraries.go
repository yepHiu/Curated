package server

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"curated-backend/internal/contracts"
	"curated-backend/internal/localmedia"
	"curated-backend/internal/storage"
)

// All operations, including range requests and task polling, use the same
// Server-local policy and the normal authentication middleware.
func (h *Handler) registerLocalLibraries(mux *http.ServeMux) {
	const base = "/api/local-libraries"
	const library = base + "/{libraryId}"
	const movie = library + "/movies/{movieId}"
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET " + base: h.listLocalLibraries, "POST " + base: h.saveLocalLibrary,
		"PUT " + library: h.saveLocalLibrary, "DELETE " + library: h.deleteLocalLibrary,
		"POST " + library + "/relocate": h.relocateLocalRoots,
		"POST " + library + "/scan":     h.scanLocalLibrary, "GET " + library + "/tasks/{taskId}": h.localTask,
		"POST " + movie + "/wikidata":    h.localWikidata,
		"DELETE " + movie + "/wikidata":  h.localWikidata,
		"GET " + movie + "/sequence":     h.localSequence,
		"GET " + movie + "/poster":       h.localPoster,
		"GET " + movie + "/subtitles":    h.localSubtitles,
		"GET " + movie + "/subtitle":     h.localSubtitle,
		"POST " + movie + "/native-play": h.localNativePlay,
		"POST " + movie + "/relink":      h.relinkLocalMovie,
		"GET " + base + "/movies":        h.listLocalMovies,
		"GET " + library + "/movies":     h.listLocalMovies, "GET " + movie: h.localMovie, "PATCH " + movie: h.localMovie, "GET " + movie + "/stream": h.streamLocalMovie,
	} {
		mux.HandleFunc(pattern, localServerManagement(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			if h.localMedia == nil {
				writeAppError(w, 503, contracts.ErrorCodeInternal, "library service unavailable")
				return
			}
			handler(w, r)
		}))
	}
}
func localFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, localmedia.ErrLookupDisabled):
		writeAppError(w, 403, contracts.ErrorCodeForbidden, "manual source disabled")
	case errors.Is(err, localmedia.ErrLookupFailed):
		writeAppError(w, 502, contracts.ErrorCodeScraperRun, "wikidata lookup failed")
	case errors.Is(err, sql.ErrNoRows):
		writeAppError(w, 404, contracts.ErrorCodeNotFound, "library or item not found")
	case errors.Is(err, storage.ErrLibraryConflict), errors.Is(err, storage.ErrLibraryOverlap):
		writeAppError(w, 409, contracts.ErrorCodeConflict, err.Error())
	case errors.Is(err, storage.ErrLibraryInvalid):
		writeAppError(w, 400, contracts.ErrorCodeBadRequest, "invalid settings or unavailable directory")
	default:
		writeAppError(w, 500, contracts.ErrorCodeInternal, "local library operation failed")
	}
}
func (h *Handler) listLocalLibraries(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.LocalLibraries(r.Context())
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
func (h *Handler) saveLocalLibrary(w http.ResponseWriter, r *http.Request) {
	var body contracts.LocalLibraryInput
	if err := decodeStrictJSON64K(w, r, &body); err != nil {
		localFailure(w, storage.ErrLibraryInvalid)
		return
	}
	id, err := h.localMedia.Save(r.Context(), r.PathValue("libraryId"), body)
	if err != nil {
		localFailure(w, err)
		return
	}
	h.localMedia.Reload()
	status := 200
	if r.Method == http.MethodPost {
		status = 201
	}
	writeJSON(w, status, map[string]string{"id": id})
}
func (h *Handler) deleteLocalLibrary(w http.ResponseWriter, r *http.Request) {
	if err := h.localMedia.Delete(r.Context(), r.PathValue("libraryId")); err != nil {
		localFailure(w, err)
		return
	}
	h.localMedia.Reload()
	w.WriteHeader(204)
}
func (h *Handler) scanLocalLibrary(w http.ResponseWriter, r *http.Request) {
	task, err := h.localMedia.Start(r.Context(), r.PathValue("libraryId"))
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 202, task)
}
func (h *Handler) localTask(w http.ResponseWriter, r *http.Request) {
	task, ok := h.localMedia.Task(r.PathValue("libraryId"), r.PathValue("taskId"))
	if !ok {
		localFailure(w, sql.ErrNoRows)
		return
	}
	writeJSON(w, 200, task)
}
func (h *Handler) listLocalMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := 50, 0
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if q.Has("offset") && err == nil {
		offset, err = strconv.Atoi(q.Get("offset"))
	}
	if err != nil {
		localFailure(w, storage.ErrLibraryInvalid)
		return
	}
	var scope *string
	if id := r.PathValue("libraryId"); id != "" {
		scope = &id
	}
	if q.Get("view") == "series" {
		items, count, err := h.localMedia.Series(r.Context(), r.PathValue("libraryId"), q.Get("q"), q.Get("viewId"), limit, offset)
		if err != nil {
			localFailure(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"total": count, "items": items})
		return
	}
	items, count, err := h.store.BrowseLocalMovies(r.Context(), scope, q.Get("q"), q.Get("view"), q.Get("viewId"), limit, offset)
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"total": count, "items": items})
}
func (h *Handler) localMovie(w http.ResponseWriter, r *http.Request) {
	id, movie := r.PathValue("libraryId"), r.PathValue("movieId")
	var item contracts.LocalMovie
	var err error
	if r.Method == http.MethodPatch {
		var body contracts.LocalMoviePatch
		if err = decodeStrictJSON64K(w, r, &body); err != nil {
			localFailure(w, storage.ErrLibraryInvalid)
			return
		}
		item, err = h.store.EditLocalMovie(r.Context(), id, movie, body)
	} else {
		item, err = h.store.LocalMovie(r.Context(), id, movie)
	}
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 200, item)
}
func (h *Handler) streamLocalMovie(w http.ResponseWriter, r *http.Request) {
	f, err := h.localMedia.Open(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"))
	if err != nil {
		localFailure(w, sql.ErrNoRows)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		localFailure(w, err)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (h *Handler) relinkLocalMovie(w http.ResponseWriter, r *http.Request) {
	var req contracts.LocalRelinkRequest
	if err := decodeStrictJSON64K(w, r, &req); err != nil {
		localFailure(w, storage.ErrLibraryInvalid)
		return
	}
	preview, err := h.localMedia.Relink(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"), req)
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 200, preview)
}

func (h *Handler) localPoster(w http.ResponseWriter, r *http.Request) {
	data, mime, err := h.localMedia.Sidecar(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"), false)
	if err != nil {
		localFailure(w, sql.ErrNoRows)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
func (h *Handler) localSubtitle(w http.ResponseWriter, r *http.Request) {
	data, format, err := h.localMedia.Sidecar(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"), true)
	if err != nil {
		localFailure(w, sql.ErrNoRows)
		return
	}
	writeJSON(w, 200, map[string]string{"format": format, "text": string(data)})
}

func (h *Handler) localSequence(w http.ResponseWriter, r *http.Request) {
	items, err := h.localMedia.Sequence(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"))
	if err != nil {
		localFailure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (h *Handler) localWikidata(w http.ResponseWriter, r *http.Request) {
	var req *contracts.LocalWikidataRequest
	if r.Method == http.MethodPost {
		req = &contracts.LocalWikidataRequest{}
		if err := decodeStrictJSON64K(w, r, req); err != nil {
			localFailure(w, storage.ErrLibraryInvalid)
			return
		}
	}
	if err := h.localMedia.Wikidata(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"), req); err != nil {
		localFailure(w, err)
		return
	}
	h.localMovie(w, r)
}

func (h *Handler) relocateLocalRoots(w http.ResponseWriter, r *http.Request) {
	var req contracts.LocalRelocateRequest
	if err := decodeStrictJSON64K(w, r, &req); err != nil {
		localFailure(w, storage.ErrLibraryInvalid)
		return
	}
	result, err := h.localMedia.Relocate(r.Context(), r.PathValue("libraryId"), req)
	if err != nil {
		localFailure(w, err)
		return
	}
	if req.Confirmation != "" {
		h.localMedia.Reload()
	}
	writeJSON(w, 200, result)
}

func (h *Handler) localSubtitles(w http.ResponseWriter, r *http.Request) {
	items, err := h.localMedia.Subtitles(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"))
	if err != nil {
		localFailure(w, sql.ErrNoRows)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (h *Handler) localNativePlay(w http.ResponseWriter, r *http.Request) {
	if !requireLocalDesktopOperation(w, r) {
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeStrictJSON64K(w, r, &body); err != nil || !body.Confirm {
		localFailure(w, storage.ErrLibraryInvalid)
		return
	}
	if h.localPlayer == nil || !h.localPlayer.Enabled() {
		writeAppError(w, 409, contracts.ErrorCodeConflict, "native playback disabled")
		return
	}
	if err := h.localMedia.Play(r.Context(), r.PathValue("libraryId"), r.PathValue("movieId"), h.localPlayer); err != nil {
		localFailure(w, err)
		return
	}
	w.WriteHeader(204)
}
