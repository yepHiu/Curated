package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleStreamMovie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}

	f, dispName, err := h.openTrackedVideo(r.Context(), movieID)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrMovieVideoNotFound):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie or video file not found")
		case errors.Is(err, storage.ErrMovieVideoNoLocation):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie has no video file")
		case errors.Is(err, storage.ErrMovieVideoForbidden):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie or video file not found")
		case errors.Is(err, storage.ErrMovieVideoNotFile):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie or video file not found")
		default:
			if h.logger != nil {
				h.logger.Warn("open movie video stream failed", zap.Error(err))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to open video file")
		}
		return
	}
	defer h.releaseTrackedVideo(f)

	st, err := f.Stat()
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("stat movie video failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to read video file")
		return
	}

	// A size+modtime ETag lets http.ServeContent answer If-None-Match and
	// If-Range revalidation for byte-range clients without transferring data.
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, st.Size(), st.ModTime().UnixNano()))
	http.ServeContent(w, r, dispName, st.ModTime(), f)
}

// parseClientVideoCodecs reads the optional comma-separated
// `clientVideoCodecs` query parameter reported by the browser. It returns nil
// when the client reports nothing, keeping the backend's static whitelist.
func parseClientVideoCodecs(r *http.Request) []string {
	raw := strings.TrimSpace(r.URL.Query().Get("clientVideoCodecs"))
	if raw == "" {
		return nil
	}
	codecs := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			codecs = append(codecs, part)
		}
	}
	if len(codecs) == 0 {
		return nil
	}
	return codecs
}

// handleGetMoviePlayback 为请求文件构建播放描述，校验来源并返回实际文件身份。
func (h *Handler) handleGetMoviePlayback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}

	var startPositionSec *float64
	if raw, present := r.URL.Query()["startPositionSec"]; present {
		value, err := strconv.ParseFloat(raw[0], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid startPositionSec")
			return
		}
		startPositionSec = &value
	}
	if h.playbackResolver != nil {
		h.fileUse.start.RLock()
		defer h.fileUse.start.RUnlock()
		dto, err := h.playbackResolver.ResolvePlayback(r.Context(), movieID, parseClientVideoCodecs(r), startPositionSec)
		if err == nil {
			writeJSON(w, http.StatusOK, dto)
			return
		}
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, storage.ErrMovieVideoNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("resolve playback failed", zap.Error(err), zap.String("movieId", movieID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to resolve playback")
		return
	}

	detail, err := h.store.GetMoviePlaybackDetail(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, contracts.ErrMovieFileVanished) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeMovieFileVanished, "selected movie file is vanished")
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get movie playback detail failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}

	progress, err := h.store.GetPlaybackProgress(contracts.WithMovieFileSelection(r.Context(), detail.SelectedFileID), movieID)
	if err != nil && h.logger != nil {
		h.logger.Warn("get playback progress failed", zap.Error(err), zap.String("movieId", movieID))
	}

	streamURL := "/api/library/movies/" + url.PathEscape(movieID) + "/stream"
	if detail.SelectedFileID != "" {
		streamURL += "?fileId=" + url.QueryEscape(detail.SelectedFileID)
	}
	fileName := filepath.Base(strings.TrimSpace(detail.Location))
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(fileName)))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	dto := contracts.PlaybackDescriptorDTO{
		FileID:         detail.SelectedFileID,
		MovieID:        movieID,
		Mode:           contracts.PlaybackModeDirect,
		URL:            streamURL,
		MimeType:       mimeType,
		FileName:       fileName,
		DurationSec:    float64(detail.RuntimeMinutes) * 60,
		CanDirectPlay:  true,
		AudioTracks:    []contracts.PlaybackAudioTrackDTO{},
		SubtitleTracks: []contracts.PlaybackSubtitleTrackDTO{},
	}
	if progress != nil && progress.PositionSec > 0 {
		dto.ResumePositionSec = progress.PositionSec
		if progress.DurationSec > 0 {
			dto.DurationSec = progress.DurationSec
		}
	}

	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleCreatePlaybackSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.playbackResolver == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "playback session manager not configured")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	h.fileUse.start.RLock()
	defer h.fileUse.start.RUnlock()
	var body contracts.CreatePlaybackSessionRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		if err := decoder.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			writeAppError(w, 400, contracts.ErrorCodeBadRequest, "invalid trailing body")
			return
		}
	}
	if body.Mode == "plan" || body.Mode == "auto" {
		h.handleNativePlayback(w, r, movieID, body)
		return
	}
	if body.NativePlayback != nil || body.AutoStartPositionSec != nil {
		writeAppError(w, 400, contracts.ErrorCodeBadRequest, "native fields require auto mode")
		return
	}
	if body.Mode == "" {
		body.Mode = contracts.PlaybackModeDirect
	}
	dto, err := h.playbackResolver.CreatePlaybackSession(r.Context(), movieID, body.Mode, body.StartPositionSec)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, storage.ErrMovieVideoNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

func (h *Handler) handleLaunchNativePlayback(w http.ResponseWriter, r *http.Request) {
	if !requireLocalDesktopOperation(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.nativePlaybackLauncher == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "native playback is not configured")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	var body contracts.NativePlaybackLaunchRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}
	dto, err := h.nativePlaybackLauncher.LaunchNativePlayback(r.Context(), movieID, body.StartPositionSec)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, storage.ErrMovieVideoNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleGetPlaybackSessionFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.playbackResolver == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "playback session manager not configured")
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("sessionId"))
	name := strings.TrimSpace(r.PathValue("file"))
	if sessionID == "" || name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "sessionId and file are required")
		return
	}
	absPath, err := h.playbackResolver.ResolvePlaybackSessionFile(sessionID, name)
	if err != nil {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "session file not found")
		return
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")

	switch ext {
	case ".m3u8":
		raw, err := os.ReadFile(absPath)
		if err != nil {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "session file not found")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(raw)
		return
	case ".ts":
		w.Header().Set("Content-Type", "video/mp2t")
	case ".m4s", ".mp4":
		w.Header().Set("Content-Type", "video/mp4")
	}

	http.ServeFile(w, r, absPath)
}

func (h *Handler) handleGetRecentPlaybackSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.playbackResolver == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "playback session manager not configured")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	dto, err := h.playbackResolver.ListRecentPlaybackSessions(r.Context(), limit)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list playback sessions failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list playback sessions")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleGetPlaybackSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.playbackResolver == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "playback session manager not configured")
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("sessionId"))
	if sessionID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "sessionId is required")
		return
	}
	dto, err := h.playbackResolver.GetPlaybackSession(r.Context(), sessionID)
	if err != nil {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "playback session not found")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleDeletePlaybackSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.playbackResolver == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "playback session manager not configured")
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("sessionId"))
	if sessionID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "sessionId is required")
		return
	}
	if err := h.playbackResolver.DeletePlaybackSession(sessionID); err != nil {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "playback session not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
