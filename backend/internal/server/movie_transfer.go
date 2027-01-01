package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// MovieTransferService 由 App 持有任务，客户端断开不取消磁盘操作。
type MovieTransferService interface {
	MovieTransfer(context.Context, contracts.TransferRequest, func(string) bool) ([]contracts.TransferReport, error)
}

// transferBusy 复用正在传输视频的读者登记。
func (h *Handler) transferBusy(path string) bool {
	h.fileUse.mu.Lock()
	defer h.fileUse.mu.Unlock()
	return h.fileUse.readers[path] > 0
}

// validTransferRequest 拒绝跨阶段复用参数和未显式确认的清理请求。
func validTransferRequest(q contracts.TransferRequest) bool {
	switch q.Action {
	case "start", "preview":
		return q.SourceID != "" && q.TargetID != "" && q.SourceID != q.TargetID && q.JobID == "" && !q.Confirm && (q.Action == "start" && len(q.Token) == 64 || q.Action == "preview" && q.Token == "")
	case "status", "pause", "resume", "cancel", "review", "clean":
		if q.SourceID != "" || q.TargetID != "" || q.Merge || q.Action != "status" && q.JobID == "" {
			return false
		}
		if q.Action == "clean" {
			return q.Confirm && q.Token != ""
		}
		return !q.Confirm && q.Token == ""
	}
	return false
}

// handleMovieTransfer 只允许本机直连，在服务端解析目录与可清理清单。
func (h *Handler) handleMovieTransfer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var q contracts.TransferRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(&struct{}{}) != io.EOF || !validTransferRequest(q) {
		writeAppError(w, 400, contracts.ErrorCodeBadRequest, "invalid transfer request")
		return
	}
	if h.movieTransfer == nil {
		writeAppError(w, 503, contracts.ErrorCodeInternal, "transfer unavailable")
		return
	}
	reports, e := h.movieTransfer.MovieTransfer(r.Context(), q, h.transferBusy)
	if e != nil {
		if errors.Is(e, contracts.ErrDirectoryChanged) || errors.Is(e, contracts.ErrScanAlreadyRunning) || errors.Is(e, storage.ErrLibraryPathNotFound) || errors.Is(e, sql.ErrNoRows) {
			writeAppError(w, 409, contracts.ErrorCodeConflict, "transfer busy or changed")
			return
		}
		writeAppError(w, 500, contracts.ErrorCodeInternal, "transfer unavailable")
		return
	}
	writeJSON(w, 200, reports)
}
