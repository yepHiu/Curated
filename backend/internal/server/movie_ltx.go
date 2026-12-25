package server

import (
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"database/sql"
	"errors"
	"net/http"
)

// handleMovieFileLTX 按文件归属写入显式布尔值，拒绝缺省或自动来源字段。
func (h *Handler) handleMovieFileLTX(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Manual *bool `json:"manual"`
	}
	if decodeStrictJSONBodyLimit(w, r, &body, 1024) != nil || body.Manual == nil {
		writeAppError(w, 400, contracts.ErrorCodeBadRequest, "manual must be a boolean")
		return
	}
	row, err := h.store.SetMovieFileLTX(r.Context(), r.PathValue("movieId"), r.PathValue("fileId"), *body.Manual)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeAppError(w, 404, contracts.ErrorCodeNotFound, "movie file not found")
	case errors.Is(err, storage.ErrFileTrashConflict):
		writeAppError(w, 409, contracts.ErrorCodeConflict, "movie file is in trash")
	case err != nil:
		writeAppError(w, 500, contracts.ErrorCodeInternal, "could not update movie version")
	default:
		writeJSON(w, 200, row)
	}
}
