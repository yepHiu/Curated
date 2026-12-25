package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// PlaybackProgressRow mirrors playback_progress table.
type PlaybackProgressRow struct {
	FileID      string
	MovieID     string
	PositionSec float64
	DurationSec float64
	UpdatedAt   string
}

// MovieExists reports whether a movie row exists for the given ID.
func (s *SQLiteStore) MovieExists(ctx context.Context, movieID string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM movies WHERE id = ? LIMIT 1`, movieID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ErrPlaybackMovieNotFound 表示进度目标作品不存在。
var ErrPlaybackMovieNotFound = errors.New("playback movie not found")

// UpsertPlaybackProgress inserts or updates playback position and duration for a movie.
// 只解析分片身份，不读取作品详情。上下文里的 fileId 必须属于该作品；省略时写入上次播放分片，没有历史则写入首片。
func (s *SQLiteStore) UpsertPlaybackProgress(ctx context.Context, movieID string, positionSec, durationSec float64) error {
	s.fileLifecycle.RLock()
	defer s.fileLifecycle.RUnlock()
	ref, err := s.lookupMovieFileRef(ctx, movieID)
	if err != nil {
		return err
	}
	if !ref.movieExists {
		return ErrPlaybackMovieNotFound
	}
	if requested := contracts.MovieFileSelection(ctx); requested != "" && ref.fileID == "" {
		return sql.ErrNoRows
	}
	fileID := ref.fileID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if fileID != "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO movie_file_progress(file_id, position_sec, duration_sec, updated_at)
   VALUES(?,?,?,?) ON CONFLICT(file_id) DO UPDATE SET position_sec=excluded.position_sec,
   duration_sec=excluded.duration_sec, updated_at=excluded.updated_at`, fileID, positionSec, durationSec, now)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO playback_progress(movie_id, file_id, position_sec, duration_sec, updated_at)
 VALUES(?,?,?,?,?) ON CONFLICT(movie_id) DO UPDATE SET file_id=excluded.file_id,
 position_sec=excluded.position_sec, duration_sec=excluded.duration_sec, updated_at=excluded.updated_at`, movieID, fileID, positionSec, durationSec, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePlaybackProgress removes the playback progress row for a movie.
func (s *SQLiteStore) DeletePlaybackProgress(ctx context.Context, movieID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM movie_file_progress WHERE file_id IN (SELECT id FROM movie_files WHERE movie_id=? AND trashed_at='')`, movieID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM playback_progress WHERE movie_id=?`, movieID); err != nil {
		return err
	}
	return tx.Commit()
}

// GetPlaybackProgress returns the playback progress row for a movie, or nil if none saved.
func (s *SQLiteStore) GetPlaybackProgress(ctx context.Context, movieID string) (*PlaybackProgressRow, error) {
	var r PlaybackProgressRow
	if fileID := contracts.MovieFileSelection(ctx); fileID != "" {
		err := s.db.QueryRowContext(ctx, `SELECT mf.movie_id, fp.position_sec, fp.duration_sec, fp.updated_at, fp.file_id FROM movie_file_progress fp JOIN movie_files mf ON mf.id=fp.file_id WHERE fp.file_id=? AND mf.movie_id=? AND mf.trashed_at=''`, fileID, movieID).Scan(&r.MovieID, &r.PositionSec, &r.DurationSec, &r.UpdatedAt, &r.FileID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &r, nil
	}
	err := s.db.QueryRowContext(ctx, `
		SELECT movie_id, position_sec, duration_sec, updated_at, file_id
		FROM playback_progress WHERE movie_id = ?
	`, movieID).Scan(&r.MovieID, &r.PositionSec, &r.DurationSec, &r.UpdatedAt, &r.FileID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListPlaybackProgressByUpdatedDesc returns all playback progress rows ordered by most recently updated first.
func (s *SQLiteStore) ListPlaybackProgressByUpdatedDesc(ctx context.Context) ([]PlaybackProgressRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT movie_id, position_sec, duration_sec, updated_at, file_id
		FROM playback_progress
		ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PlaybackProgressRow
	for rows.Next() {
		var r PlaybackProgressRow
		if err := rows.Scan(&r.MovieID, &r.PositionSec, &r.DurationSec, &r.UpdatedAt, &r.FileID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CuratedFrameMeta holds list/detail metadata for a curated frame without image bytes.
type CuratedFrameMeta struct {
	FileID      string
	ID          string
	MovieID     string
	Title       string
	Code        string
	Actors      []string
	PositionSec float64
	CapturedAt  string
	Tags        []string
	Motion      *CuratedFrameMotionMeta
}

// CuratedFrameMotionMeta describes a persisted motion artifact associated with a curated frame.
type CuratedFrameMotionMeta struct {
	FrameID      string
	Status       string
	ArtifactName string
	ContentType  string
	DurationSec  float64
	Width        int
	Height       int
	FPS          int
	FileSize     int64
	ErrorMessage string
	CreatedAt    string
	UpdatedAt    string
}

// InsertCuratedFrame inserts a curated frame with image bytes (no thumbnail).
func (s *SQLiteStore) InsertCuratedFrame(ctx context.Context, meta CuratedFrameMeta, imageBlob []byte) error {
	return s.InsertCuratedFrameWithThumbnail(ctx, meta, imageBlob, nil)
}

// MatchesCuratedFrameCapture only recognizes an exact replay of immutable
// capture data. Later title/tag edits do not invalidate a capture receipt.
func (s *SQLiteStore) MatchesCuratedFrameCapture(ctx context.Context, meta CuratedFrameMeta, imageBlob []byte) (bool, error) {
	var matches bool
	err := s.db.QueryRowContext(ctx, `SELECT movie_id = ? AND file_id = ? AND position_sec = ? AND captured_at = ? AND image_blob = ? FROM curated_frames WHERE id = ?`, meta.MovieID, meta.FileID, meta.PositionSec, meta.CapturedAt, imageBlob, meta.ID).Scan(&matches)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return matches, err
}

// InsertCuratedFrameWithThumbnail inserts a curated frame with both full image and thumbnail blobs.
func (s *SQLiteStore) InsertCuratedFrameWithThumbnail(ctx context.Context, meta CuratedFrameMeta, imageBlob []byte, thumbBlob []byte) error {
	actorsJSON, err := json.Marshal(meta.Actors)
	if err != nil {
		return err
	}
	tagsJSON, err := json.Marshal(meta.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO curated_frames (id, movie_id, file_id, title, code, actors_json, position_sec, captured_at, tags_json, image_blob, thumb_blob)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, meta.ID, meta.MovieID, meta.FileID, meta.Title, meta.Code, string(actorsJSON), meta.PositionSec, meta.CapturedAt, string(tagsJSON), imageBlob, thumbBlob)
	if isSQLiteConstraint(err) {
		return fmt.Errorf("%w: %w", ErrCuratedFrameDuplicateID, err)
	}
	return err
}

// isSQLiteConstraint returns true for both SQLite's base constraint code (19)
// and extended codes such as SQLITE_CONSTRAINT_UNIQUE (2067).
func isSQLiteConstraint(err error) bool {
	if err == nil {
		return false
	}
	var e interface{ Code() int }
	return errors.As(err, &e) && e.Code()&0xff == 19
}

func scanCuratedMeta(actorsJSON, tagsJSON string, dest *CuratedFrameMeta) error {
	if err := json.Unmarshal([]byte(actorsJSON), &dest.Actors); err != nil {
		dest.Actors = nil
	}
	if err := json.Unmarshal([]byte(tagsJSON), &dest.Tags); err != nil {
		dest.Tags = nil
	}
	return nil
}

func (s *SQLiteStore) loadCuratedFrameMotion(ctx context.Context, frameID string) (*CuratedFrameMotionMeta, error) {
	var motion CuratedFrameMotionMeta
	err := s.db.QueryRowContext(ctx, `
		SELECT frame_id, status, artifact_name, content_type, duration_sec, width, height, fps, file_size, error_message, created_at, updated_at
		FROM curated_frame_motions WHERE frame_id = ?
	`, frameID).Scan(
		&motion.FrameID, &motion.Status, &motion.ArtifactName, &motion.ContentType,
		&motion.DurationSec, &motion.Width, &motion.Height, &motion.FPS, &motion.FileSize,
		&motion.ErrorMessage, &motion.CreatedAt, &motion.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &motion, nil
}

// loadCuratedFrameMotions attaches motion metadata in bounded batches, including
// the legacy full-list caller, without reading image blobs or issuing N queries.
func (s *SQLiteStore) loadCuratedFrameMotions(ctx context.Context, frames []CuratedFrameMeta) error {
	for start := 0; start < len(frames); start += 200 {
		end := min(start+200, len(frames))
		args := make([]any, 0, end-start)
		byID := make(map[string]int, end-start)
		for i := start; i < end; i++ {
			args = append(args, frames[i].ID)
			byID[frames[i].ID] = i
		}
		rows, err := s.db.QueryContext(ctx, `SELECT frame_id, status, artifact_name, content_type, duration_sec, width, height, fps, file_size, error_message, created_at, updated_at FROM curated_frame_motions WHERE frame_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+`)`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var m CuratedFrameMotionMeta
			if err := rows.Scan(&m.FrameID, &m.Status, &m.ArtifactName, &m.ContentType, &m.DurationSec, &m.Width, &m.Height, &m.FPS, &m.FileSize, &m.ErrorMessage, &m.CreatedAt, &m.UpdatedAt); err != nil {
				rows.Close()
				return err
			}
			frames[byID[m.FrameID]].Motion = &m
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// CuratedFrameExists reports whether a curated frame exists.
func (s *SQLiteStore) CuratedFrameExists(ctx context.Context, frameID string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM curated_frames WHERE id = ? LIMIT 1`, frameID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetCuratedFrameSource 返回帧的作品和视频文件归属，防止片段被挂到另一分片的静态帧。
func (s *SQLiteStore) GetCuratedFrameSource(ctx context.Context, frameID string) (movieID, fileID string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT movie_id, file_id FROM curated_frames WHERE id = ?`, frameID).Scan(&movieID, &fileID)
	return
}

// UpsertCuratedFrameMotion marks a motion artifact as processing or failed.
func (s *SQLiteStore) UpsertCuratedFrameMotion(ctx context.Context, motion CuratedFrameMotionMeta) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if motion.CreatedAt == "" {
		motion.CreatedAt = now
	}
	motion.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO curated_frame_motions (frame_id, status, artifact_name, content_type, duration_sec, width, height, fps, file_size, error_message, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(frame_id) DO UPDATE SET
			status = excluded.status,
			artifact_name = excluded.artifact_name,
			content_type = excluded.content_type,
			duration_sec = excluded.duration_sec,
			width = excluded.width,
			height = excluded.height,
			fps = excluded.fps,
			file_size = excluded.file_size,
			error_message = excluded.error_message,
			updated_at = excluded.updated_at
	`, motion.FrameID, motion.Status, motion.ArtifactName, motion.ContentType, motion.DurationSec, motion.Width, motion.Height, motion.FPS, motion.FileSize, motion.ErrorMessage, motion.CreatedAt, motion.UpdatedAt)
	return err
}

// GetCuratedFrameMotion returns the persisted motion metadata, if present.
func (s *SQLiteStore) GetCuratedFrameMotion(ctx context.Context, frameID string) (*CuratedFrameMotionMeta, error) {
	return s.loadCuratedFrameMotion(ctx, frameID)
}

// CuratedFrameQuery holds filter and pagination parameters for curated frame search.
type CuratedFrameQuery struct {
	Cursor    string
	SkipTotal bool
	Query     string
	Actor     string
	MovieID   string
	Tag       string
	Tags      []string
	Limit     int
	Offset    int
}

// CuratedFramePage holds a paginated query result of curated frame metadata.
type CuratedFramePage struct {
	NextCursor string
	Items      []CuratedFrameMeta
	Total      int
	Limit      int
	Offset     int
}

func DecodeCuratedFrameCursor(cursor string) (string, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	var values []string
	if err != nil || len(raw) > 2048 || json.Unmarshal(raw, &values) != nil || len(values) != 2 || values[0] == "" || values[1] == "" {
		return "", "", fmt.Errorf("invalid curated frame cursor")
	}
	return values[0], values[1], nil
}

func encodeCuratedFrameCursor(frame CuratedFrameMeta) string {
	raw, _ := json.Marshal([]string{frame.CapturedAt, frame.ID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// CuratedFrameFacet holds a named aggregation bucket and its count for curated frame facets.
type CuratedFrameFacet struct {
	Name  string
	Count int
}

func normalizedCuratedFrameLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func curatedJSONContainsArg(value string) string {
	b, err := json.Marshal(strings.TrimSpace(value))
	if err != nil {
		return "%"
	}
	return "%" + string(b) + "%"
}

func buildCuratedFrameWhere(q CuratedFrameQuery) (string, []any) {
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if s := strings.TrimSpace(q.Query); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		clauses = append(clauses, `LOWER(title || ' ' || code || ' ' || movie_id || ' ' || actors_json || ' ' || tags_json || ' ' || captured_at || ' ' || CAST(position_sec AS TEXT)) LIKE ?`)
		args = append(args, like)
	}
	if s := strings.TrimSpace(q.Actor); s != "" {
		clauses = append(clauses, `actors_json LIKE ?`)
		args = append(args, curatedJSONContainsArg(s))
	}
	if s := strings.TrimSpace(q.MovieID); s != "" {
		clauses = append(clauses, `movie_id = ?`)
		args = append(args, s)
	}
	tags := make([]string, 0, len(q.Tags)+1)
	if s := strings.TrimSpace(q.Tag); s != "" {
		tags = append(tags, s)
	}
	for _, raw := range q.Tags {
		if s := strings.TrimSpace(raw); s != "" {
			tags = append(tags, s)
		}
	}
	seenTag := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		key := strings.ToLower(tag)
		if _, ok := seenTag[key]; ok {
			continue
		}
		seenTag[key] = struct{}{}
		clauses = append(clauses, `tags_json LIKE ?`)
		args = append(args, curatedJSONContainsArg(tag))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// QueryCuratedFrames returns a paginated list of curated frames matching the given query filters.
func (s *SQLiteStore) QueryCuratedFrames(ctx context.Context, q CuratedFrameQuery) (CuratedFramePage, error) {
	limit := normalizedCuratedFrameLimit(q.Limit)
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	where, args := buildCuratedFrameWhere(q)

	total := -1
	if !q.SkipTotal {
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM curated_frames`+where, args...).Scan(&total); err != nil {
			return CuratedFramePage{}, err
		}
	}
	if q.Cursor != "" {
		at, id, err := DecodeCuratedFrameCursor(q.Cursor)
		if err != nil {
			return CuratedFramePage{}, err
		}
		if where == "" {
			where = " WHERE "
		} else {
			where += " AND "
		}
		where += "(captured_at, id) < (?, ?)"
		args = append(args, at, id)
		offset = 0
	}

	pageArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, movie_id, file_id, title, code, actors_json, position_sec, captured_at, tags_json
		FROM curated_frames`+where+`
		ORDER BY captured_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, pageArgs...)
	if err != nil {
		return CuratedFramePage{}, err
	}
	defer rows.Close()

	out := make([]CuratedFrameMeta, 0, limit)
	for rows.Next() {
		var m CuratedFrameMeta
		var actorsJSON, tagsJSON string
		if err := rows.Scan(&m.ID, &m.MovieID, &m.FileID, &m.Title, &m.Code, &actorsJSON, &m.PositionSec, &m.CapturedAt, &tagsJSON); err != nil {
			return CuratedFramePage{}, err
		}
		_ = scanCuratedMeta(actorsJSON, tagsJSON, &m)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return CuratedFramePage{}, err
	}
	if err := rows.Close(); err != nil {
		return CuratedFramePage{}, err
	}
	if err := s.loadCuratedFrameMotions(ctx, out); err != nil {
		return CuratedFramePage{}, err
	}
	next := ""
	if len(out) == limit {
		next = encodeCuratedFrameCursor(out[len(out)-1])
	}
	return CuratedFramePage{Items: out, Total: total, Limit: limit, Offset: offset, NextCursor: next}, nil
}

// ListCuratedFramesByCapturedAtDesc returns all curated frames ordered by capture time, newest first.
func (s *SQLiteStore) ListCuratedFramesByCapturedAtDesc(ctx context.Context) ([]CuratedFrameMeta, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, movie_id, file_id, title, code, actors_json, position_sec, captured_at, tags_json
		FROM curated_frames
		ORDER BY captured_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CuratedFrameMeta
	for rows.Next() {
		var m CuratedFrameMeta
		var actorsJSON, tagsJSON string
		if err := rows.Scan(&m.ID, &m.MovieID, &m.FileID, &m.Title, &m.Code, &actorsJSON, &m.PositionSec, &m.CapturedAt, &tagsJSON); err != nil {
			return nil, err
		}
		_ = scanCuratedMeta(actorsJSON, tagsJSON, &m)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := s.loadCuratedFrameMotions(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func listCuratedFrameJSONFacet(ctx context.Context, db *sql.DB, column string) ([]CuratedFrameFacet, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+column+` FROM curated_frames`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var values []string
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			continue
		}
		seen := map[string]struct{}{}
		for _, value := range values {
			name := strings.TrimSpace(value)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			counts[name]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]CuratedFrameFacet, 0, len(counts))
	for name, count := range counts {
		out = append(out, CuratedFrameFacet{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// ListCuratedFrameActors returns actor name facets with occurrence counts across all curated frames.
func (s *SQLiteStore) ListCuratedFrameActors(ctx context.Context) ([]CuratedFrameFacet, error) {
	return listCuratedFrameJSONFacet(ctx, s.db, "actors_json")
}

// ListCuratedFrameTags returns tag facets with occurrence counts across all curated frames.
func (s *SQLiteStore) ListCuratedFrameTags(ctx context.Context) ([]CuratedFrameFacet, error) {
	return listCuratedFrameJSONFacet(ctx, s.db, "tags_json")
}

// GetCuratedFrameImage returns the full-resolution image blob for a curated frame.
func (s *SQLiteStore) GetCuratedFrameImage(ctx context.Context, id string) ([]byte, error) {
	var blob []byte
	err := s.db.QueryRowContext(ctx, `SELECT image_blob FROM curated_frames WHERE id = ?`, id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return blob, nil
}

// GetCuratedFrameThumbnail returns the thumbnail blob for a curated frame, falling back to the full image.
func (s *SQLiteStore) GetCuratedFrameThumbnail(ctx context.Context, id string) ([]byte, error) {
	var thumb []byte
	err := s.db.QueryRowContext(ctx, `SELECT CASE WHEN length(thumb_blob) > 0 THEN thumb_blob ELSE image_blob END FROM curated_frames WHERE id = ?`, id).Scan(&thumb)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return thumb, nil
}

// FindNearbyCuratedFrame returns the curated frame closest to a playback position within the given threshold.
func (s *SQLiteStore) FindNearbyCuratedFrame(ctx context.Context, movieID string, positionSec, thresholdSec float64) (*CuratedFrameMeta, error) {
	if strings.TrimSpace(movieID) == "" || thresholdSec <= 0 {
		return nil, nil
	}

	var meta CuratedFrameMeta
	var actorsJSON, tagsJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, movie_id, file_id, title, code, actors_json, position_sec, captured_at, tags_json
		FROM curated_frames
		WHERE movie_id = ? AND (? = '' OR file_id = ?) AND ABS(position_sec - ?) <= ?
		ORDER BY ABS(position_sec - ?) ASC, captured_at DESC
		LIMIT 1
	`, movieID, contracts.MovieFileSelection(ctx), contracts.MovieFileSelection(ctx), positionSec, thresholdSec, positionSec).Scan(
		&meta.ID,
		&meta.MovieID,
		&meta.FileID,
		&meta.Title,
		&meta.Code,
		&actorsJSON,
		&meta.PositionSec,
		&meta.CapturedAt,
		&tagsJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = scanCuratedMeta(actorsJSON, tagsJSON, &meta)
	return &meta, nil
}

// ErrCuratedFrameNotFound is returned when a curated frame id does not exist.
var ErrCuratedFrameNotFound = errors.New("curated frame not found")

// ErrCuratedFrameDuplicateID is returned when a curated frame id already exists.
var ErrCuratedFrameDuplicateID = errors.New("curated frame id already exists")

// CuratedFrameExportRow is metadata plus PNG/JPEG image bytes for WebP export.
type CuratedFrameExportRow struct {
	CuratedFrameMeta
	ImageBlob []byte
}

// ListCuratedFramesForExport returns rows in the same order as ids (after caller dedupes).
func (s *SQLiteStore) ListCuratedFramesForExport(ctx context.Context, ids []string) ([]CuratedFrameExportRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	byID := make(map[string]CuratedFrameExportRow, len(ids))
	if err := forEachInClauseBatch(ids, func(batch []string) error {
		q := fmt.Sprintf(`
			SELECT id, movie_id, file_id, title, code, actors_json, position_sec, captured_at, tags_json, image_blob
			FROM curated_frames WHERE id IN (%s)
		`, inClausePlaceholders(len(batch)))
		rows, err := s.db.QueryContext(ctx, q, inClauseArgs(batch)...)
		if err != nil {
			return err
		}

		for rows.Next() {
			var r CuratedFrameExportRow
			var actorsJSON, tagsJSON string
			if err := rows.Scan(&r.ID, &r.MovieID, &r.FileID, &r.Title, &r.Code, &actorsJSON, &r.PositionSec, &r.CapturedAt, &tagsJSON, &r.ImageBlob); err != nil {
				_ = rows.Close()
				return err
			}
			_ = scanCuratedMeta(actorsJSON, tagsJSON, &r.CuratedFrameMeta)
			byID[r.ID] = r
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		return rows.Close()
	}); err != nil {
		return nil, err
	}

	out := make([]CuratedFrameExportRow, 0, len(ids))
	for _, id := range ids {
		r, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrCuratedFrameNotFound, id)
		}
		out = append(out, r)
	}
	return out, nil
}

// UpdateCuratedFrameTags replaces the tags_json array for a curated frame.
func (s *SQLiteStore) UpdateCuratedFrameTags(ctx context.Context, id string, tags []string) error {
	tagsJSON, err := json.Marshal(tags)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE curated_frames SET tags_json = ? WHERE id = ?`, string(tagsJSON), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteCuratedFrame removes a curated frame row by ID.
func (s *SQLiteStore) DeleteCuratedFrame(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM curated_frames WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CountCuratedFrames returns the total number of curated frames.
func (s *SQLiteStore) CountCuratedFrames(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM curated_frames`).Scan(&n)
	return n, err
}
