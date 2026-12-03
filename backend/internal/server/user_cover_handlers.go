package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/usercover"
)

const userCoverPreviewTTL = 15 * time.Minute

type userCoverDraft struct {
	movieID    string
	frameIDs   []string
	layoutJSON string
	wall       []byte
	full       []byte
	width      int
	height     int
	expires    time.Time
}

type userCoverDraftStore struct {
	mu    sync.Mutex
	items map[string]userCoverDraft
}

// userCoverDrafts 返回这个服务进程内的合成预览，重启后预览失效。
func (h *Handler) userCoverDrafts() *userCoverDraftStore {
	h.userCoverDraftOnce.Do(func() {
		h.userCoverDraftStore = &userCoverDraftStore{items: map[string]userCoverDraft{}}
	})
	return h.userCoverDraftStore
}

// put 保存一张合成预览，并丢掉过期或超出上限的旧预览。
func (s *userCoverDraftStore) put(token string, draft userCoverDraft) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for key, item := range s.items {
		if now.After(item.expires) {
			delete(s.items, key)
		}
	}
	for len(s.items) >= 32 {
		var oldestKey string
		var oldest time.Time
		for key, item := range s.items {
			if oldestKey == "" || item.expires.Before(oldest) {
				oldestKey = key
				oldest = item.expires
			}
		}
		delete(s.items, oldestKey)
	}
	s.items[token] = draft
}

// get 读取仍属于这部作品且未过期的预览。
func (s *userCoverDraftStore) get(token, movieID string) (userCoverDraft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[token]
	if !ok || item.movieID != movieID || time.Now().After(item.expires) {
		return userCoverDraft{}, false
	}
	return item, true
}

// delete 在封面保存成功后丢掉预览。
func (s *userCoverDraftStore) delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, token)
}

// handlePreviewUserCover 把自由排版烘成一张预览图，此时还不写入封面。
func (h *Handler) handlePreviewUserCover(w http.ResponseWriter, r *http.Request) {
	movieID, ok := h.requireMovie(w, r)
	if !ok {
		return
	}
	var req contracts.PreviewUserCoverRequest
	if !decodeUserCoverBody(w, r, &req) {
		return
	}
	full, wall, err := h.bakeUserCover(r.Context(), movieID, req)
	if err != nil {
		h.writeUserCoverError(w, err)
		return
	}
	token, err := newUserCoverToken()
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to create cover preview")
		return
	}
	layout, _ := json.Marshal(req)
	h.userCoverDrafts().put(token, userCoverDraft{
		movieID:    movieID,
		frameIDs:   userCoverFrameIDs(req.Items),
		layoutJSON: string(layout),
		full:       full,
		wall:       wall,
		width:      req.CanvasWidth,
		height:     req.CanvasHeight,
		expires:    time.Now().Add(userCoverPreviewTTL),
	})
	writeJSON(w, http.StatusOK, contracts.UserCoverPreviewDTO{
		PreviewToken: token,
		Width:        req.CanvasWidth,
		Height:       req.CanvasHeight,
		ImagePath:    "/api/library/movies/" + url.PathEscape(movieID) + "/user-cover/preview/" + token,
	})
}

// handleGetUserCoverPreview 返回尚未保存的合成预览，供用户框选 2:3。
func (h *Handler) handleGetUserCoverPreview(w http.ResponseWriter, r *http.Request) {
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	token := strings.TrimSpace(r.PathValue("token"))
	draft, ok := h.userCoverDrafts().get(token, movieID)
	if !ok {
		writeAppError(w, http.StatusConflict, contracts.ErrorCodeUserCoverPreviewExpired, "cover preview expired")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "preview.jpg", draft.expires, bytes.NewReader(draft.full))
}

// handleSetUserCover 保存单帧或已合成封面，并返回更新后的详情。
func (h *Handler) handleSetUserCover(w http.ResponseWriter, r *http.Request) {
	movieID, ok := h.requireMovie(w, r)
	if !ok {
		return
	}
	var req contracts.SetUserCoverRequest
	if !decodeUserCoverBody(w, r, &req) {
		return
	}
	var cover storage.MovieUserCover
	var previewToken string
	switch req.SourceKind {
	case "single_frame":
		built, err := h.buildSingleUserCover(r.Context(), movieID, req)
		if err != nil {
			h.writeUserCoverError(w, err)
			return
		}
		cover = built
	case "composition":
		previewToken = strings.TrimSpace(req.PreviewToken)
		draft, found := h.userCoverDrafts().get(previewToken, movieID)
		if !found {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeUserCoverPreviewExpired, "cover preview expired")
			return
		}
		built, err := buildComposedUserCover(draft, req.Crop)
		if err != nil {
			h.writeUserCoverError(w, err)
			return
		}
		cover = built
	default:
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeUserCoverInvalid, "invalid cover source")
		return
	}
	cover.MovieID = movieID
	if err := h.store.UpsertMovieUserCover(r.Context(), cover); err != nil {
		if h.logger != nil {
			h.logger.Warn("save user cover failed", zap.Error(err), zap.String("movieId", movieID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to save cover")
		return
	}
	if _, err := h.store.BatchUserCoverPosters(r.Context(), []string{movieID}, h.cfg.CacheDir); err != nil && h.logger != nil {
		h.logger.Warn("materialize user cover failed", zap.Error(err), zap.String("movieId", movieID))
	}
	if previewToken != "" {
		h.userCoverDrafts().delete(previewToken)
	}
	h.writeMovieDetail(w, r, movieID)
}

// handleDeleteUserCover 删除用户封面，详情和墙卡回到刮削原图。
func (h *Handler) handleDeleteUserCover(w http.ResponseWriter, r *http.Request) {
	movieID, ok := h.requireMovie(w, r)
	if !ok {
		return
	}
	deleted, err := h.store.DeleteMovieUserCover(r.Context(), movieID, h.cfg.CacheDir)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("delete user cover failed", zap.Error(err), zap.String("movieId", movieID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to restore cover")
		return
	}
	if !deleted {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "user cover not found")
		return
	}
	h.writeMovieDetail(w, r, movieID)
}

// requireMovie 确认作品存在，封面接口对普通影片和 FC2 使用同一套数据。
func (h *Handler) requireMovie(w http.ResponseWriter, r *http.Request) (string, bool) {
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" || h.store == nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return "", false
	}
	exists, err := h.store.MovieExists(r.Context(), movieID)
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return "", false
	}
	if !exists {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
		return "", false
	}
	return movieID, true
}

// writeMovieDetail 返回带本地封面地址的作品详情。
func (h *Handler) writeMovieDetail(w http.ResponseWriter, r *http.Request, movieID string) {
	movie, err := h.store.GetMovieDetail(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	h.enrichMovieDetailLocalPosters(r.Context(), &movie)
	writeJSON(w, http.StatusOK, movie)
}

// decodeUserCoverBody 读取并拒绝未知字段，避免把刮削地址混进封面请求。
func decodeUserCoverBody(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeUserCoverInvalid, "invalid cover request")
		return false
	}
	return true
}

// writeUserCoverError 把取景、帧归属和图片错误映射成稳定错误码。
func (h *Handler) writeUserCoverError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUserCoverFrameMissing):
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeUserCoverFrameNotFound, "curated frame not found")
	case errors.Is(err, usercover.ErrInvalid):
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeUserCoverInvalid, "invalid cover frame")
	default:
		if h.logger != nil {
			h.logger.Warn("build user cover failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to build cover")
	}
}

var errUserCoverFrameMissing = errors.New("user cover frame missing")

// buildSingleUserCover 保留萃取帧原图给详情，并按取景生成墙卡图。
func (h *Handler) buildSingleUserCover(ctx context.Context, movieID string, req contracts.SetUserCoverRequest) (storage.MovieUserCover, error) {
	frames, err := h.framesForMovie(ctx, movieID, []string{req.FrameID})
	if err != nil {
		return storage.MovieUserCover{}, err
	}
	frame := frames[strings.TrimSpace(req.FrameID)]
	img, err := usercover.Decode(frame.Blob)
	if err != nil {
		return storage.MovieUserCover{}, err
	}
	cropped, err := usercover.CropTwoByThree(img, normCrop(req.Crop))
	if err != nil {
		return storage.MovieUserCover{}, err
	}
	wall, err := usercover.EncodeJPEG(cropped)
	if err != nil {
		return storage.MovieUserCover{}, err
	}
	cropJSON, _ := json.Marshal(req.Crop)
	return storage.MovieUserCover{
		SourceKind: "single_frame",
		FrameIDs:   []string{frame.ID},
		CropJSON:   string(cropJSON),
		FullMIME:   usercover.ContentType(frame.Blob),
		FullBlob:   frame.Blob,
		WallMIME:   "image/jpeg",
		WallBlob:   wall,
	}, nil
}

// bakeUserCover 按客户端排版合成一张 JPEG，不读取刮削预览图。
func (h *Handler) bakeUserCover(ctx context.Context, movieID string, req contracts.PreviewUserCoverRequest) ([]byte, []byte, error) {
	if len(req.Items) < usercover.MinItems || len(req.Items) > usercover.MaxItems {
		return nil, nil, usercover.ErrInvalid
	}
	ids := userCoverFrameIDs(req.Items)
	frames, err := h.framesForMovie(ctx, movieID, ids)
	if err != nil {
		return nil, nil, err
	}
	decoded := map[string]image.Image{}
	for id, frame := range frames {
		img, err := usercover.Decode(frame.Blob)
		if err != nil {
			return nil, nil, err
		}
		decoded[id] = img
	}
	smart := req.WallItems != nil
	if smart {
		if len(req.WallItems) != len(req.Items) {
			return nil, nil, usercover.ErrInvalid
		}
		seen := make(map[string]bool)
		for _, item := range req.WallItems {
			id := strings.TrimSpace(item.FrameID)
			if decoded[id] == nil || seen[id] {
				return nil, nil, usercover.ErrInvalid
			}
			seen[id] = true
		}
	}
	full, err := renderUserCoverLayout(req.CanvasWidth, req.CanvasHeight, req.Items, decoded, smart)
	if err != nil || !smart {
		return full, nil, err
	}
	wall, err := renderUserCoverLayout(800, 1200, req.WallItems, decoded, true)
	return full, wall, err
}

func renderUserCoverLayout(width, height int, layout []contracts.UserCoverLayoutItem, decoded map[string]image.Image, centerCrop bool) ([]byte, error) {
	items := make([]usercover.Item, 0, len(layout))
	for _, item := range layout {
		items = append(items, usercover.Item{
			CenterCrop: centerCrop,
			Image:      decoded[strings.TrimSpace(item.FrameID)],
			X:          item.X,
			Y:          item.Y,
			W:          item.Width,
			H:          item.Height,
			Z:          item.Z,
		})
	}
	composed, err := usercover.Compose(width, height, items)
	if err != nil {
		return nil, err
	}
	return usercover.EncodeJPEG(composed)
}

// buildComposedUserCover 把已烘好的合成图按 2:3 取景保存。
func buildComposedUserCover(draft userCoverDraft, crop contracts.UserCoverCrop) (storage.MovieUserCover, error) {
	wall := draft.wall
	if wall != nil {
		if crop != (contracts.UserCoverCrop{Width: 1, Height: 1}) {
			return storage.MovieUserCover{}, usercover.ErrInvalid
		}
	} else {
		img, err := usercover.Decode(draft.full)
		if err != nil {
			return storage.MovieUserCover{}, err
		}
		cropped, err := usercover.CropTwoByThree(img, normCrop(crop))
		if err != nil {
			return storage.MovieUserCover{}, err
		}
		wall, err = usercover.EncodeJPEG(cropped)
		if err != nil {
			return storage.MovieUserCover{}, err
		}
	}
	cropJSON, _ := json.Marshal(crop)
	return storage.MovieUserCover{
		SourceKind: "composition",
		FrameIDs:   draft.frameIDs,
		LayoutJSON: draft.layoutJSON,
		CropJSON:   string(cropJSON),
		FullMIME:   "image/jpeg",
		FullBlob:   draft.full,
		WallMIME:   "image/jpeg",
		WallBlob:   wall,
	}, nil
}

// framesForMovie 确认每一张萃取帧都属于当前作品，分部文件不限。
func (h *Handler) framesForMovie(ctx context.Context, movieID string, ids []string) (map[string]storage.CuratedFrameImage, error) {
	frames, err := h.store.CuratedFrameImagesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		frame, ok := frames[strings.TrimSpace(id)]
		if !ok || frame.MovieID != movieID || len(frame.Blob) == 0 {
			return nil, errUserCoverFrameMissing
		}
	}
	return frames, nil
}

// userCoverFrameIDs 按排版顺序收集帧 ID，同一帧可以出现多次。
func userCoverFrameIDs(items []contracts.UserCoverLayoutItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, strings.TrimSpace(item.FrameID))
	}
	return ids
}

// normCrop 把请求里的取景框交给图片包。
func normCrop(crop contracts.UserCoverCrop) usercover.NormRect {
	return usercover.NormRect{X: crop.X, Y: crop.Y, Width: crop.Width, Height: crop.Height}
}

// newUserCoverToken 生成预览令牌，不携带图片内容。
func newUserCoverToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
