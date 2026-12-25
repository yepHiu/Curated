package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/logging"
	"go.uber.org/zap"
)

// ErrMovieNotFound is returned when deleting a non-existent movie id.
var ErrMovieNotFound = errors.New("movie not found")

// deleteMovieDatabaseTx 事务内删除作品索引并收集全部视频与资料资产路径。
func deleteMovieDatabaseTx(ctx context.Context, tx *sql.Tx, movieID string) (diskCleanupPaths []string, err error) {
	movieID = strings.TrimSpace(movieID)
	if movieID == "" {
		return nil, ErrMovieNotFound
	}

	var protected bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movie_files WHERE movie_id=? AND trashed_at<>'')`, movieID).Scan(&protected); err != nil {
		return nil, err
	}
	if protected {
		return nil, ErrFileTrashConflict
	}
	var location string
	err = tx.QueryRowContext(ctx, `SELECT location FROM movies WHERE id = ?`, movieID).Scan(&location)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMovieNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT local_path FROM media_assets WHERE movie_id = ? AND local_path != ''`, movieID)
	if err != nil {
		return nil, err
	}
	assetPaths := make([]string, 0)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if strings.TrimSpace(p) != "" {
			assetPaths = append(assetPaths, p)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	fileRows, err := tx.QueryContext(ctx, `SELECT location FROM movie_files WHERE movie_id=?`, movieID)
	if err != nil {
		return nil, err
	}
	for fileRows.Next() {
		var filePath string
		if err := fileRows.Scan(&filePath); err != nil {
			fileRows.Close()
			return nil, err
		}
		assetPaths = append(assetPaths, filePath)
	}
	if err := fileRows.Err(); err != nil {
		fileRows.Close()
		return nil, err
	}
	fileRows.Close()
	subtitlePaths, err := subtitleCleanupPathsTx(ctx, tx, movieID)
	if err != nil {
		return nil, err
	}
	assetPaths = append(assetPaths, subtitlePaths...)

	if _, err := tx.ExecContext(ctx, `DELETE FROM movie_actors WHERE movie_id = ?`, movieID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM movie_tags WHERE movie_id = ?`, movieID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_assets WHERE movie_id = ?`, movieID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM scan_items WHERE movie_id = ?`, movieID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM library_movie_comments WHERE movie_id = ?`, movieID); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM movies WHERE id = ?`, movieID)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrMovieNotFound
	}

	return collectMovieFilePaths(location, assetPaths), nil
}

// deleteMovieDatabase removes the movie row and related join rows in one transaction.
// It returns paths that DeleteMovie may remove on disk afterward (nil if movie was missing).
func (s *SQLiteStore) deleteMovieDatabase(ctx context.Context, movieID string) (diskCleanupPaths []string, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	paths, err := deleteMovieDatabaseTx(ctx, tx, movieID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.notifyWishlistLinksChanged()
	logging.ForRequest(ctx, s.logger).Info("movie.records_deleted", zap.String("movieId", movieID))
	return paths, nil
}

// DeleteMovieRecordsOnly removes a movie and related rows from the database only; it does not delete
// media files, NFO, or the app cache directory. Use when unbinding library content (e.g. removing a library path).
func (s *SQLiteStore) DeleteMovieRecordsOnly(ctx context.Context, movieID string) error {
	_, err := s.deleteMovieDatabase(ctx, movieID)
	return err
}

// DeleteMovie removes a movie row, related join rows, then best-effort deletes files on disk:
// primary video (movies.location), media_assets.local_path entries, and movie.nfo next to the video.
// When assetCacheRoot is non-empty (typically cfg.CacheDir), the whole directory assetCacheRoot/movieID
// is removed last — this clears downloaded posters/previews stored under the cache when organizeLibrary is off,
// including orphans not recorded in media_assets.
// Database deletion is transactional; file removal runs after commit. File errors are ignored (best-effort).
func (s *SQLiteStore) DeleteMovie(ctx context.Context, movieID string, assetCacheRoot string) error {
	id := strings.TrimSpace(movieID)
	paths, err := s.deleteMovieDatabase(ctx, id)
	if err != nil {
		return err
	}
	removed, failed := 0, 0
	for _, p := range paths {
		deleted, err := safeRemoveFileIfFile(p)
		if err != nil {
			failed++
		} else if deleted {
			removed++
		}
	}
	cacheRemoved, cacheErr := bestEffortRemoveMovieAssetCacheDir(assetCacheRoot, id)
	level := zap.InfoLevel
	if failed > 0 || cacheErr != nil {
		level = zap.WarnLevel
	}
	logging.ForRequest(ctx, s.logger).Log(level, "movie.file_cleanup", zap.String("movieId", id),
		zap.Int("candidates", len(paths)), zap.Int("removed", removed), zap.Int("failed", failed),
		zap.Bool("cacheRemoved", cacheRemoved), zap.Bool("cacheFailed", cacheErr != nil))
	return nil
}

func collectMovieFilePaths(location string, assetLocalPaths []string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		c := filepath.Clean(p)
		if _, ok := seen[c]; ok {
			return
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}

	add(location)
	for _, p := range assetLocalPaths {
		add(p)
	}
	if location != "" {
		nfo := filepath.Join(filepath.Dir(filepath.Clean(location)), "movie.nfo")
		add(nfo)
	}
	return out
}

// safeRemoveFileIfFile deletes a path only if it is an absolute path to a regular file (not a directory).
func safeRemoveFileIfFile(path string) (bool, error) {
	clean := filepath.Clean(path)
	if clean == "" || clean == "." {
		return false, nil
	}
	if !filepath.IsAbs(clean) {
		return false, fmt.Errorf("refuse non-absolute path: %q", path)
	}
	fi, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if fi.IsDir() {
		return false, nil
	}
	err = os.Remove(clean)
	return err == nil, err
}

func movieIDSafeForCacheSubdir(movieID string) bool {
	if strings.TrimSpace(movieID) == "" {
		return false
	}
	if movieID == "." || movieID == ".." {
		return false
	}
	if strings.ContainsAny(movieID, `/\`) {
		return false
	}
	return true
}

// bestEffortRemoveMovieAssetCacheDir deletes {cacheRoot}/{movieID} if it is a directory confined under cacheRoot.
func bestEffortRemoveMovieAssetCacheDir(cacheRoot, movieID string) (bool, error) {
	cacheRoot = strings.TrimSpace(cacheRoot)
	if cacheRoot == "" || !movieIDSafeForCacheSubdir(movieID) {
		return false, nil
	}

	rootAbs, err := filepath.Abs(filepath.Clean(cacheRoot))
	if err != nil || rootAbs == "" || !filepath.IsAbs(rootAbs) {
		return false, err
	}

	target := filepath.Join(rootAbs, movieID)
	targetAbs, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false, err
	}

	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false, err
	}

	fi, err := os.Lstat(targetAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !fi.IsDir() {
		return false, nil
	}
	err = os.RemoveAll(targetAbs)
	return err == nil, err
}
