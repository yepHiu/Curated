package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"sync"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// movieFileUse 协调播放启动与回收，传输中的 Range 请求只锁定自己的文件。
type movieFileUse struct {
	start   sync.RWMutex
	mu      sync.Mutex
	readers map[string]int
}

// openTrackedVideo 在打开视频和登记读者之间不允许文件被回收。
func (h *Handler) openTrackedVideo(ctx context.Context, movie string) (*os.File, string, error) {
	h.fileUse.start.RLock()
	defer h.fileUse.start.RUnlock()
	f, name, err := h.store.OpenMovieVideoFile(ctx, movie)
	if err == nil {
		h.fileUse.mu.Lock()
		if h.fileUse.readers == nil {
			h.fileUse.readers = map[string]int{}
		}
		h.fileUse.readers[f.Name()]++
		h.fileUse.mu.Unlock()
	}
	return f, name, err
}

// releaseTrackedVideo 请求结束后释放读者计数，包含客户端取消的请求。
func (h *Handler) releaseTrackedVideo(f *os.File) {
	_ = f.Close()
	h.fileUse.mu.Lock()
	defer h.fileUse.mu.Unlock()
	h.fileUse.readers[f.Name()]--
	if h.fileUse.readers[f.Name()] == 0 {
		delete(h.fileUse.readers, f.Name())
	}
}

// handleFileBin 最多返回 50 项和下一页标记，独立于整片回收站。
func (h *Handler) handleFileBin(w http.ResponseWriter, r *http.Request) {
	offset := 0
	var err error
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			writeAppError(w, 400, contracts.ErrorCodeBadRequest, "invalid offset")
			return
		}
	}
	items, err := h.store.ListTrashedMovieFiles(r.Context(), 51, offset)
	if err != nil {
		writeAppError(w, 500, contracts.ErrorCodeInternal, "file list unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items[:min(50, len(items))], "hasMore": len(items) > 50})
}

// handleFileChange 通过路由中的作品和文件身份定位目标，不接受客户端路径。
func (h *Handler) handleFileChange(w http.ResponseWriter, r *http.Request) {
	movie, file := r.PathValue("movieId"), r.PathValue("fileId")
	q := r.URL.Query()
	stamp := q.Get("trashedAt")
	restore := r.Method == http.MethodPost
	permanent := q.Get("permanent") == "true"
	if q.Has("permanent") && (!permanent || restore) || (restore || permanent) != (stamp != "") {
		writeAppError(w, 400, contracts.ErrorCodeBadRequest, "invalid trash request")
		return
	}
	h.fileUse.start.Lock()
	defer h.fileUse.start.Unlock()
	if permanent {
		if err := h.store.PurgeMovieFile(r.Context(), movie, file, stamp); err != nil {
			writeFileChangeError(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	if !restore {
		files, err := h.store.ListMovieFiles(r.Context(), movie, "")
		if err != nil {
			writeFileChangeError(w, err)
			return
		}
		for _, f := range files {
			if f.ID == file {
				h.fileUse.mu.Lock()
				busy := h.fileUse.readers[f.Location] > 0
				h.fileUse.mu.Unlock()
				streams, ok := h.playbackResolver.(interface{ UsesMovieSource(string) bool })
				if busy || ok && streams.UsesMovieSource(f.Location) {
					writeFileChangeError(w, storage.ErrFileTrashBusy)
					return
				}
			}
		}
	}
	if err := h.store.ChangeMovieFileTrash(r.Context(), movie, file, stamp); err != nil {
		writeFileChangeError(w, err)
		return
	}
	w.WriteHeader(204)
}

// writeFileChangeError 返回稳定错误码，前端负责本地化操作提示。
func writeFileChangeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrFileTrashLast):
		writeAppError(w, 409, "MOVIE_FILE_LAST", "last movie file")
	case errors.Is(err, storage.ErrFileTrashIdentity):
		writeAppError(w, 409, "MOVIE_FILE_CHANGED", "source unavailable or changed")
	case errors.Is(err, storage.ErrFileTrashConflict):
		writeAppError(w, 409, "MOVIE_FILE_CONFLICT", "refresh the movie and its recycled files")
	case errors.Is(err, storage.ErrFileTrashBusy):
		writeAppError(w, 409, "MOVIE_FILE_BUSY", "stop playback first")
	default:
		writeAppError(w, 500, contracts.ErrorCodeInternal, "file operation failed")
	}
}
