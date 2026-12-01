package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// userCoverFileMu 串行化同一进程内的封面缓存写入，避免列表和读取同时改文件。
var userCoverFileMu sync.Mutex

// MovieUserCover 是一部作品当前的用户封面。刮削资产不在这张表里。
type MovieUserCover struct {
	MovieID    string
	SourceKind string
	FrameIDs   []string
	LayoutJSON string
	CropJSON   string
	FullMIME   string
	FullBlob   []byte
	WallMIME   string
	WallBlob   []byte
	CreatedAt  string
	UpdatedAt  string
}

// UserCoverPoster 是列表渲染所需的封面版本，不携带图片字节。
type UserCoverPoster struct {
	SourceKind   string
	UpdatedAt    string
	CoverVersion string
	ThumbVersion string
}

type userCoverHeader struct {
	MovieID    string
	SourceKind string
	UpdatedAt  string
	FullMIME   string
	WallMIME   string
	FullLen    int
	WallLen    int
}

// CuratedFrameImage 是合成封面时读取的萃取帧原图。
type CuratedFrameImage struct {
	ID      string
	MovieID string
	Blob    []byte
}

// CuratedFrameImagesByIDs 按 ID 读取萃取帧原图。缺失的 ID 不会出现在结果里。
func (s *SQLiteStore) CuratedFrameImagesByIDs(ctx context.Context, ids []string) (map[string]CuratedFrameImage, error) {
	out := map[string]CuratedFrameImage{}
	if len(ids) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(ids))
	seen := map[string]struct{}{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if err := forEachInClauseBatch(unique, func(batch []string) error {
		query := fmt.Sprintf(`SELECT id, movie_id, image_blob FROM curated_frames WHERE id IN (%s)`, inClausePlaceholders(len(batch)))
		rows, err := s.db.QueryContext(ctx, query, inClauseArgs(batch)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row CuratedFrameImage
			if err := rows.Scan(&row.ID, &row.MovieID, &row.Blob); err != nil {
				return err
			}
			out[row.ID] = row
		}
		return rows.Err()
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// UpsertMovieUserCover 用新的用户封面替换这部作品上的旧封面。
func (s *SQLiteStore) UpsertMovieUserCover(ctx context.Context, cover MovieUserCover) error {
	frameIDs, err := json.Marshal(cover.FrameIDs)
	if err != nil {
		return err
	}
	now := nowUTC()
	if strings.TrimSpace(cover.CreatedAt) == "" {
		cover.CreatedAt = now
	}
	cover.UpdatedAt = now
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO movie_user_covers (
			movie_id, source_kind, frame_ids_json, layout_json, crop_json,
			full_mime, full_blob, wall_mime, wall_blob, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(movie_id) DO UPDATE SET
			source_kind = excluded.source_kind,
			frame_ids_json = excluded.frame_ids_json,
			layout_json = excluded.layout_json,
			crop_json = excluded.crop_json,
			full_mime = excluded.full_mime,
			full_blob = excluded.full_blob,
			wall_mime = excluded.wall_mime,
			wall_blob = excluded.wall_blob,
			updated_at = excluded.updated_at
	`, cover.MovieID, cover.SourceKind, string(frameIDs), cover.LayoutJSON, cover.CropJSON,
		cover.FullMIME, cover.FullBlob, cover.WallMIME, cover.WallBlob, cover.CreatedAt, cover.UpdatedAt)
	return err
}

// GetMovieUserCover 读取一部作品的用户封面；没有时返回 sql.ErrNoRows。
func (s *SQLiteStore) GetMovieUserCover(ctx context.Context, movieID string) (MovieUserCover, error) {
	var cover MovieUserCover
	var frameJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT movie_id, source_kind, frame_ids_json, layout_json, crop_json,
			full_mime, full_blob, wall_mime, wall_blob, created_at, updated_at
		FROM movie_user_covers WHERE movie_id = ?
	`, movieID).Scan(
		&cover.MovieID, &cover.SourceKind, &frameJSON, &cover.LayoutJSON, &cover.CropJSON,
		&cover.FullMIME, &cover.FullBlob, &cover.WallMIME, &cover.WallBlob, &cover.CreatedAt, &cover.UpdatedAt,
	)
	if err != nil {
		return MovieUserCover{}, err
	}
	if err := json.Unmarshal([]byte(frameJSON), &cover.FrameIDs); err != nil {
		return MovieUserCover{}, err
	}
	return cover, nil
}

// DeleteMovieUserCover 删除用户封面并清掉可再生的缓存文件。没有记录时返回 false。
func (s *SQLiteStore) DeleteMovieUserCover(ctx context.Context, movieID, cacheDir string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM movie_user_covers WHERE movie_id = ?`, movieID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if dir, dirErr := userCoverDir(cacheDir, movieID); dirErr == nil {
		_ = os.RemoveAll(dir)
	}
	return count > 0, nil
}

// BatchUserCoverPosters 为已设置用户封面的作品准备缓存文件并返回封面版本。
func (s *SQLiteStore) BatchUserCoverPosters(ctx context.Context, movieIDs []string, cacheDir string) (map[string]UserCoverPoster, error) {
	out := map[string]UserCoverPoster{}
	if len(movieIDs) == 0 {
		return out, nil
	}
	headers := map[string]userCoverHeader{}
	if err := forEachInClauseBatch(movieIDs, func(batch []string) error {
		query := fmt.Sprintf(`
			SELECT movie_id, source_kind, updated_at, full_mime, length(full_blob), wall_mime, length(wall_blob)
			FROM movie_user_covers WHERE movie_id IN (%s)
		`, inClausePlaceholders(len(batch)))
		rows, err := s.db.QueryContext(ctx, query, inClauseArgs(batch)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var header userCoverHeader
			if err := rows.Scan(&header.MovieID, &header.SourceKind, &header.UpdatedAt, &header.FullMIME, &header.FullLen, &header.WallMIME, &header.WallLen); err != nil {
				return err
			}
			headers[header.MovieID] = header
		}
		return rows.Err()
	}); err != nil {
		return nil, err
	}
	for id, header := range headers {
		coverInfo, thumbInfo, err := s.ensureUserCoverFiles(ctx, cacheDir, header)
		if err != nil {
			return nil, err
		}
		out[id] = UserCoverPoster{
			SourceKind:   header.SourceKind,
			UpdatedAt:    header.UpdatedAt,
			CoverVersion: localAssetVersionFromStat(coverInfo),
			ThumbVersion: localAssetVersionFromStat(thumbInfo),
		}
	}
	return out, nil
}

// OpenUserCoverFile 打开用户封面的详情图或墙卡图。没有用户封面时返回 sql.ErrNoRows。
func (s *SQLiteStore) OpenUserCoverFile(ctx context.Context, movieID, kind, cacheDir string) (*os.File, error) {
	header, err := s.userCoverHeader(ctx, movieID)
	if err != nil {
		return nil, err
	}
	if _, _, err := s.ensureUserCoverFiles(ctx, cacheDir, header); err != nil {
		return nil, err
	}
	path, err := userCoverKindPath(cacheDir, header, kind)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// userCoverHeader 只读取封面元数据，列表探测时不把图片载入内存。
func (s *SQLiteStore) userCoverHeader(ctx context.Context, movieID string) (userCoverHeader, error) {
	var header userCoverHeader
	err := s.db.QueryRowContext(ctx, `
		SELECT movie_id, source_kind, updated_at, full_mime, length(full_blob), wall_mime, length(wall_blob)
		FROM movie_user_covers WHERE movie_id = ?
	`, movieID).Scan(&header.MovieID, &header.SourceKind, &header.UpdatedAt, &header.FullMIME, &header.FullLen, &header.WallMIME, &header.WallLen)
	return header, err
}

// ensureUserCoverFiles 在缓存目录复原封面文件。修订一致时不重写，避免版本号抖动。
func (s *SQLiteStore) ensureUserCoverFiles(ctx context.Context, cacheDir string, header userCoverHeader) (os.FileInfo, os.FileInfo, error) {
	userCoverFileMu.Lock()
	defer userCoverFileMu.Unlock()
	dir, err := userCoverDir(cacheDir, header.MovieID)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	coverPath, err := userCoverKindPath(cacheDir, header, "cover")
	if err != nil {
		return nil, nil, err
	}
	thumbPath, err := userCoverKindPath(cacheDir, header, "thumb")
	if err != nil {
		return nil, nil, err
	}
	want := userCoverRevision(header)
	have, _ := os.ReadFile(filepath.Join(dir, "revision.txt"))
	coverInfo, coverErr := os.Stat(coverPath)
	thumbInfo, thumbErr := os.Stat(thumbPath)
	if string(have) == want && coverErr == nil && thumbErr == nil && coverInfo.Size() == int64(header.FullLen) && thumbInfo.Size() == int64(header.WallLen) {
		return coverInfo, thumbInfo, nil
	}
	var full, wall []byte
	if err := s.db.QueryRowContext(ctx, `SELECT full_blob, wall_blob FROM movie_user_covers WHERE movie_id = ?`, header.MovieID).Scan(&full, &wall); err != nil {
		return nil, nil, err
	}
	if err := removeUserCoverImages(dir); err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(coverPath, full); err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(thumbPath, wall); err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(filepath.Join(dir, "revision.txt"), []byte(want)); err != nil {
		return nil, nil, err
	}
	coverInfo, err = os.Stat(coverPath)
	if err != nil {
		return nil, nil, err
	}
	thumbInfo, err = os.Stat(thumbPath)
	if err != nil {
		return nil, nil, err
	}
	return coverInfo, thumbInfo, nil
}

// userCoverRevision 把更新时间和两端字节数绑成缓存修订。
func userCoverRevision(header userCoverHeader) string {
	return fmt.Sprintf("%s\n%d\n%d\n", header.UpdatedAt, header.FullLen, header.WallLen)
}

// userCoverDir 用作品 ID 的哈希做目录名，避免 ID 中的分隔符逃出缓存根。
func userCoverDir(cacheDir, movieID string) (string, error) {
	cacheDir = strings.TrimSpace(cacheDir)
	movieID = strings.TrimSpace(movieID)
	if cacheDir == "" || movieID == "" {
		return "", fmt.Errorf("user cover cache location missing")
	}
	sum := sha256.Sum256([]byte(movieID))
	return filepath.Join(cacheDir, "user-covers", hex.EncodeToString(sum[:])), nil
}

// userCoverKindPath 返回详情图或墙卡图的缓存路径。
func userCoverKindPath(cacheDir string, header userCoverHeader, kind string) (string, error) {
	dir, err := userCoverDir(cacheDir, header.MovieID)
	if err != nil {
		return "", err
	}
	switch kind {
	case "cover":
		return filepath.Join(dir, "cover"+userCoverExt(header.FullMIME)), nil
	case "thumb":
		return filepath.Join(dir, "thumb"+userCoverExt(header.WallMIME)), nil
	default:
		return "", fmt.Errorf("invalid user cover kind")
	}
}

// userCoverExt 把保存的媒体类型映射为文件后缀。
func userCoverExt(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}

// removeUserCoverImages 清掉旧后缀的封面文件，避免类型切换后读到上一张。
func removeUserCoverImages(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "cover.") || strings.HasPrefix(name, "thumb.") {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// writeFileAtomic 先写临时文件再替换，避免读到半张图片。
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}
