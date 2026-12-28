package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleListMovies(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	if limit <= 0 {
		limit = 50
	}

	mode := strings.ToLower(strings.TrimSpace(query.Get("mode")))
	if !oneOf(mode, "", "library", "fc2", "favorites", "recent", "tags", "trash") {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid mode")
		return
	}

	playState := strings.ToLower(strings.TrimSpace(query.Get("playState")))
	if playState != "" && !oneOf(playState, "all", "unwatched", "in-progress", "completed") {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid playState")
		return
	}
	var userRating *float64
	if raw := strings.TrimSpace(query.Get("userRating")); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 5 {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "userRating must be between 0 and 5")
			return
		}
		userRating = &value
	}
	addedAfter := strings.TrimSpace(query.Get("addedAfter"))
	if addedAfter != "" {
		parsed, err := time.Parse(time.RFC3339Nano, addedAfter)
		if err != nil {
			parsed, err = time.Parse("2006-01-02", addedAfter)
		}
		if err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "addedAfter must be RFC3339 or YYYY-MM-DD")
			return
		}
		addedAfter = parsed.UTC().Format(time.RFC3339Nano)
	}
	unratedRaw := strings.ToLower(strings.TrimSpace(query.Get("unrated")))
	unrated := unratedRaw == "1" || unratedRaw == "true" || unratedRaw == "yes"
	if unratedRaw != "" && !unrated && unratedRaw != "0" && unratedRaw != "false" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid unrated")
		return
	}
	year := normalizeSavedViewYear(query.Get("year"))
	if raw := strings.TrimSpace(query.Get("year")); raw != "" && year == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "year must be unknown or a year from 1800 to 3000")
		return
	}
	runtimeFilter := strings.ToLower(strings.TrimSpace(query.Get("runtime")))
	if runtimeFilter != "" && !oneOf(runtimeFilter, "short", "standard", "long") {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid runtime")
		return
	}
	catalog := strings.ToLower(strings.TrimSpace(query.Get("catalog")))
	if catalog != "" && !oneOf(catalog, "unscraped", "no-cover") {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid catalog")
		return
	}

	rawTags := make([]string, 0, 8)
	for _, value := range query["tag"] {
		rawTags = append(rawTags, value)
	}
	rawActors := make([]string, 0, 8)
	for _, value := range query["actor"] {
		rawActors = append(rawActors, value)
	}
	rawStudios := make([]string, 0, 8)
	for _, value := range query["studio"] {
		rawStudios = append(rawStudios, value)
	}
	// 按 ID 补取完整列表字段，包括标签、分片数和用户封面。JSON 数组保留 ID 内的分隔符。
	var movieIDs []string
	if query.Has("movieIds") {
		if json.Unmarshal([]byte(query.Get("movieIds")), &movieIDs) != nil || len(movieIDs) == 0 || len(movieIDs) > contracts.MaxMovieCardIDs {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid movieIds")
			return
		}
		limit = min(limit, len(movieIDs))
	}
	ltx := strings.ToLower(strings.TrimSpace(query.Get("ltxOnly")))
	if !oneOf(ltx, "", "0", "1", "true", "false") {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid ltxOnly")
		return
	}
	request := contracts.ListMoviesRequest{
		LtxOnly:    ltx == "1" || ltx == "true",
		MovieIDs:   movieIDs,
		TopicID:    query.Get("topicId"),
		Mode:       mode,
		Query:      query.Get("q"),
		Tags:       storage.ParseMovieTagFilters(rawTags...),
		Actor:      strings.Join(storage.ParseMovieTagFilters(rawActors...), ","),
		Studio:     strings.Join(storage.ParseMovieTagFilters(rawStudios...), ","),
		Series:     strings.Join(storage.ParseMovieTagFilters(query["series"]...), ","),
		PlayState:  playState,
		UserRating: userRating,
		Unrated:    unrated,
		Resolution: normalizeSavedViewResolution(query.Get("resolution")),
		AddedAfter: addedAfter,
		Year:       year,
		Runtime:    runtimeFilter,
		Catalog:    catalog,
		Limit:      limit,
		Offset:     offset,
	}

	queryStarted := time.Now()
	result, err := h.store.ListMovies(r.Context(), request)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list movies failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list movies")
		return
	}
	queryDuration := time.Since(queryStarted)
	assetsStarted := time.Now()
	h.enrichMovieListItemsLocalPosters(r.Context(), result.Items)
	w.Header().Set("Server-Timing", fmt.Sprintf("sql;dur=%.2f, assets;dur=%.2f", float64(queryDuration.Microseconds())/1000, float64(time.Since(assetsStarted).Microseconds())/1000))
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetMovie(w http.ResponseWriter, r *http.Request) {
	movieID := r.PathValue("movieId")
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}

	movie, err := h.store.GetMovieDetail(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get movie detail failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	h.enrichMovieDetailLocalPosters(r.Context(), &movie)
	if h.movieFileMetadataEnricher != nil && len(movie.Files) > 0 {
		h.movieFileMetadataEnricher.EnrichMovieFilesMetadata(r.Context(), movie.Files)
	}
	writeJSON(w, http.StatusOK, movie)
}

func (h *Handler) handleRevealMovieInFileManager(w http.ResponseWriter, r *http.Request) {
	if !requireLocalDesktopOperation(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}

	absPath, err := h.store.ResolvePrimaryVideoPath(r.Context(), movieID)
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
				h.logger.Warn("resolve primary video for reveal failed", zap.Error(err))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to resolve video path")
		}
		return
	}

	// Use a detached timeout — not r.Context(): when the 204 is sent the request context
	// is often cancelled immediately and would kill the explorer child from exec.CommandContext.
	revealCtx, revealCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer revealCancel()
	if err := revealInFileManagerFn(revealCtx, absPath); err != nil {
		if h.logger != nil {
			h.logger.Warn("reveal in file manager failed", zap.Error(err), zap.String("path", absPath))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to open file manager")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleGetMovieComment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	ok, err := h.store.MovieRowExists(r.Context(), movieID)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("movie comment get: exists check failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	if !ok {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
		return
	}
	dto, err := h.store.GetMovieComment(r.Context(), movieID)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("get movie comment failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load comment")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handlePutMovieComment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	trashed, terr := h.store.IsMovieTrashed(r.Context(), movieID)
	if terr != nil {
		if h.logger != nil {
			h.logger.Warn("put movie comment: trashed check failed", zap.Error(terr))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	if trashed {
		writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "movie is in trash")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid body")
		return
	}
	var in contracts.PutMovieCommentBody
	if err := json.Unmarshal(body, &in); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid JSON")
		return
	}
	dto, err := h.store.UpsertMovieComment(r.Context(), movieID, in.Body)
	if err != nil {
		if errors.Is(err, storage.ErrMovieNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if errors.Is(err, storage.ErrMovieCommentTooLong) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "comment body too long")
			return
		}
		if h.logger != nil {
			h.logger.Warn("put movie comment failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to save comment")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func parsePatchMovieInput(body []byte) (contracts.PatchMovieInput, error) {
	var in contracts.PatchMovieInput
	if len(bytes.TrimSpace(body)) == 0 {
		return in, errors.New("empty body")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return in, err
	}
	if raw, ok := m["isFavorite"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return in, err
		}
		in.Favorite = &b
	}
	if raw, ok := m["rating"]; ok {
		in.UserRatingSet = true
		if string(bytes.TrimSpace(raw)) == "null" {
			in.UserRatingClear = true
		} else {
			var v float64
			if err := json.Unmarshal(raw, &v); err != nil {
				return in, err
			}
			in.UserRating = v
		}
	}
	if raw, ok := m["userTags"]; ok {
		in.UserTagsSet = true
		var tags []string
		if err := json.Unmarshal(raw, &tags); err != nil {
			return in, err
		}
		in.UserTags = tags
	}
	if raw, ok := m["metadataTags"]; ok {
		in.MetadataTagsSet = true
		var tags []string
		if err := json.Unmarshal(raw, &tags); err != nil {
			return in, err
		}
		in.MetadataTags = tags
	}
	if err := parsePatchOptionalStringField(m, "userTitle", &in.UserTitleSet, &in.UserTitleClear, &in.UserTitle); err != nil {
		return in, err
	}
	if err := parsePatchOptionalStringField(m, "userStudio", &in.UserStudioSet, &in.UserStudioClear, &in.UserStudio); err != nil {
		return in, err
	}
	if err := parsePatchOptionalStringField(m, "userSummary", &in.UserSummarySet, &in.UserSummaryClear, &in.UserSummary); err != nil {
		return in, err
	}
	if err := parsePatchOptionalStringField(m, "userReleaseDate", &in.UserReleaseDateSet, &in.UserReleaseDateClear, &in.UserReleaseDate); err != nil {
		return in, err
	}
	if err := parsePatchOptionalStringField(m, "director", &in.DirectorSet, &in.DirectorClear, &in.Director); err != nil {
		return in, err
	}
	if raw, ok := m["actors"]; ok {
		in.ActorsSet = true
		var actors []string
		if err := json.Unmarshal(raw, &actors); err != nil {
			return in, err
		}
		in.Actors = actors
	}
	if raw, ok := m["clearFields"]; ok {
		var fields []string
		if err := json.Unmarshal(raw, &fields); err != nil {
			return in, err
		}
		in.ClearFields = fields
	}
	if raw, ok := m["userRuntimeMinutes"]; ok {
		in.UserRuntimeMinutesSet = true
		t := bytes.TrimSpace(raw)
		if len(t) == 0 || string(t) == "null" {
			in.UserRuntimeMinutesClear = true
		} else {
			var f float64
			if err := json.Unmarshal(raw, &f); err != nil {
				return in, err
			}
			if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 99999 || f != math.Trunc(f) {
				return in, errors.New("invalid userRuntimeMinutes")
			}
			in.UserRuntimeMinutes = int(f)
		}
	}
	return in, nil
}

func parsePatchOptionalStringField(
	m map[string]json.RawMessage,
	key string,
	set *bool,
	clear *bool,
	out *string,
) error {
	raw, ok := m[key]
	if !ok {
		return nil
	}
	*set = true
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || string(t) == "null" {
		*clear = true
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		*clear = true
		return nil
	}
	*out = s
	return nil
}

var patchUserReleaseDateRx = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validatePatchMovieDisplay(in contracts.PatchMovieInput) error {
	const maxSummary = 120_000
	if in.UserSummarySet && !in.UserSummaryClear && len(in.UserSummary) > maxSummary {
		return errors.New("userSummary too long")
	}
	if in.UserReleaseDateSet && !in.UserReleaseDateClear && in.UserReleaseDate != "" {
		if !patchUserReleaseDateRx.MatchString(in.UserReleaseDate) {
			return errors.New("userReleaseDate must be YYYY-MM-DD")
		}
	}
	if in.UserRuntimeMinutesSet && !in.UserRuntimeMinutesClear {
		if in.UserRuntimeMinutes < 0 || in.UserRuntimeMinutes > 99999 {
			return errors.New("userRuntimeMinutes out of range")
		}
	}
	return nil
}

func patchMovieInputHasFields(in contracts.PatchMovieInput) bool {
	if in.Favorite != nil {
		return true
	}
	if in.UserRatingSet {
		return true
	}
	if in.UserTagsSet {
		return true
	}
	if in.MetadataTagsSet {
		return true
	}
	if in.UserTitleSet || in.UserStudioSet || in.UserSummarySet || in.UserReleaseDateSet || in.UserRuntimeMinutesSet || in.DirectorSet || in.ActorsSet || len(in.ClearFields) > 0 {
		return true
	}
	return false
}

func (h *Handler) handlePatchMovie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}

	trashed, terr := h.store.IsMovieTrashed(r.Context(), movieID)
	if terr != nil {
		if h.logger != nil {
			h.logger.Warn("patch movie: trashed check failed", zap.Error(terr))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	if trashed {
		writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "movie is in trash")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "failed to read body")
		return
	}

	in, err := parsePatchMovieInput(body)
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
		return
	}
	if !patchMovieInputHasFields(in) {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "no fields to update")
		return
	}
	if in.UserRatingSet && !in.UserRatingClear && (in.UserRating < 0 || in.UserRating > 5) {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, storage.ErrInvalidUserRating.Error())
		return
	}
	if err := validatePatchMovieDisplay(in); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}

	err = h.store.PatchMovieUserPrefs(r.Context(), movieID, in)
	if err != nil {
		if errors.Is(err, storage.ErrInvalidUserTags) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
			return
		}
		if errors.Is(err, storage.ErrMovieNotFoundForPatch) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if errors.Is(err, storage.ErrInvalidUserRating) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
			return
		}
		if h.logger != nil {
			h.logger.Warn("patch movie failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to patch movie")
		return
	}

	movie, err := h.store.GetMovieDetail(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get movie after patch failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	h.enrichMovieDetailLocalPosters(r.Context(), &movie)
	writeJSON(w, http.StatusOK, movie)
}

func (h *Handler) handleRefreshMovieMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.movieMetadataRefresher == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata refresh not configured")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	trashed, terr := h.store.IsMovieTrashed(r.Context(), movieID)
	if terr != nil {
		if h.logger != nil {
			h.logger.Warn("refresh metadata: trashed check failed", zap.Error(terr))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load movie")
		return
	}
	if trashed {
		writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "movie is in trash")
		return
	}

	task, err := h.movieMetadataRefresher.StartMovieMetadataRefresh(r.Context(), movieID)
	if err != nil {
		switch {
		case errors.Is(err, contracts.ErrScrapeMovieNotFound):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
		case errors.Is(err, contracts.ErrScrapeMovieNoCode), errors.Is(err, contracts.ErrScrapeMovieNoLocation):
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		default:
			if h.logger != nil {
				h.logger.Warn("start movie metadata refresh failed", zap.Error(err))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to start metadata refresh")
		}
		return
	}

	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) handleMetadataScrapeByPaths(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.movieMetadataRefresher == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata refresh not configured")
		return
	}

	var body contracts.StartMetadataRefreshByPathsRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}
	if len(body.Paths) == 0 {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "paths must contain at least one entry")
		return
	}

	dto, err := h.movieMetadataRefresher.StartMetadataRefreshForLibraryPaths(r.Context(), body.Paths)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("bulk metadata refresh failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to queue metadata refresh")
		return
	}

	writeJSON(w, http.StatusAccepted, dto)
}

// handleRestoreMovie clears trashed_at. 204 on success; 404 if missing; 400 if not in trash.
func (h *Handler) handleRestoreMovie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	err := h.store.RestoreMovie(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, storage.ErrMovieNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if errors.Is(err, storage.ErrMovieNotInTrash) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movie is not in trash")
			return
		}
		if h.logger != nil {
			h.logger.Warn("restore movie failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to restore movie")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteMovie without ?permanent=true moves the movie to trash (204). With permanent=true,
// removes DB rows and on-disk files only if already trashed (see storage.DeleteMoviePermanently).
func (h *Handler) handleDeleteMovie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	movieID := strings.TrimSpace(r.PathValue("movieId"))
	if movieID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movieId is required")
		return
	}
	permanent := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("permanent")), "true")
	if permanent {
		err := h.store.DeleteMoviePermanently(r.Context(), movieID, strings.TrimSpace(h.cfg.CacheDir))
		if errors.Is(err, storage.ErrFileTrashConflict) {
			writeFileChangeError(w, err)
			return
		}
		if err != nil {
			if errors.Is(err, storage.ErrMovieNotFound) {
				writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
				return
			}
			if errors.Is(err, storage.ErrMovieNotInTrash) {
				writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "movie must be in trash before permanent delete")
				return
			}
			if h.logger != nil {
				h.logger.Warn("permanent delete movie failed", zap.Error(err))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to delete movie")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	err := h.store.TrashMovie(r.Context(), movieID)
	if err != nil {
		if errors.Is(err, storage.ErrMovieNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "movie not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("trash movie failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to move movie to trash")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
