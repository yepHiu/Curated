package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"curated-backend/internal/contracts"
)

// streamPathCacheTTL 是媒体绝对路径缓存的有效期。库根变化会提前清空。
var streamPathCacheTTL = 5 * time.Second

var (
	// ErrMovieVideoNotFound is returned when the movie id does not exist in SQLite.
	ErrMovieVideoNotFound = errors.New("movie not found")
	// ErrMovieVideoNoLocation is returned when the movie row has an empty location.
	ErrMovieVideoNoLocation = errors.New("movie has no video file path")
	// ErrMovieVideoForbidden is returned when location is not under any configured library root.
	ErrMovieVideoForbidden = errors.New("video path outside library roots")
	// ErrMovieVideoNotFile is returned when location is not a regular file.
	ErrMovieVideoNotFile = errors.New("video path is not a regular file")
)

// movieFileRef 是播放路径需要的文件身份，不包含作品详情。
type movieFileRef struct {
	movieExists bool
	fileID      string
	location    string
}

// ResolvePrimaryVideoPath returns the selected movie file (or legacy default) after the same
// validation as OpenMovieVideoFile (library roots, regular file, exists).
func (s *SQLiteStore) ResolvePrimaryVideoPath(ctx context.Context, movieID string) (string, error) {
	requested := contracts.MovieFileSelection(ctx)
	if cached, ok := s.cachedStreamPath(movieID, requested); ok {
		// Directory entries may have been replaced with aliases since the cache hit.
		if err := s.CheckLegacyPaths(ctx, []string{cached}); err != nil {
			return "", ErrMovieVideoForbidden
		}
		if err := requireRegularFile(cached); err == nil {
			return cached, nil
		}
		s.dropStreamPath(movieID, requested)
	}
	ref, err := s.lookupMovieFileRef(ctx, movieID)
	if err != nil {
		return "", err
	}
	if !ref.movieExists || (requested != "" && ref.fileID == "") {
		return "", ErrMovieVideoNotFound
	}
	loc := strings.TrimSpace(ref.location)
	if ref.fileID == "" || loc == "" {
		return "", ErrMovieVideoNoLocation
	}
	absVideo, err := filepath.Abs(filepath.Clean(loc))
	if err != nil {
		return "", err
	}
	roots, err := s.cachedLibraryRoots(ctx)
	if err != nil {
		return "", err
	}
	if !pathAllowedByRoots(absVideo, roots) || s.CheckLegacyPaths(ctx, []string{absVideo}) != nil {
		return "", ErrMovieVideoForbidden
	}
	if err := requireRegularFile(absVideo); err != nil {
		return "", err
	}
	s.storeStreamPath(movieID, requested, absVideo)
	if ref.fileID != requested {
		s.storeStreamPath(movieID, ref.fileID, absVideo)
	}
	return absVideo, nil
}

// lookupMovieFileRef 只用一条查询读取选中分片的路径。未指定时取上次播放，否则取首片。
func (s *SQLiteStore) lookupMovieFileRef(ctx context.Context, movieID string) (movieFileRef, error) {
	requested := contracts.MovieFileSelection(ctx)
	var foundID string
	var fileID, location sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT m.id, mf.id, mf.location
		FROM movies m
		LEFT JOIN movie_files mf ON mf.movie_id = m.id AND mf.id = (
			CASE
				WHEN ? <> '' THEN ?
				ELSE COALESCE(
					(SELECT pp.file_id FROM playback_progress pp
						INNER JOIN movie_files owned ON owned.id = pp.file_id AND owned.movie_id = pp.movie_id
						WHERE pp.movie_id = m.id AND TRIM(pp.file_id) <> ''),
					(SELECT id FROM movie_files WHERE movie_id = m.id ORDER BY part_index, location LIMIT 1)
				)
			END
		)
		WHERE m.id = ?
	`, requested, requested, movieID).Scan(&foundID, &fileID, &location)
	if errors.Is(err, sql.ErrNoRows) {
		return movieFileRef{}, nil
	}
	if err != nil {
		return movieFileRef{}, err
	}
	return movieFileRef{movieExists: true, fileID: fileID.String, location: location.String}, nil
}

// cachedStreamPath 返回未过期的绝对路径。
func (s *SQLiteStore) cachedStreamPath(movieID, fileID string) (string, bool) {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	entry, ok := s.streamPaths[streamPathKey(movieID, fileID)]
	if !ok || !entry.expires.After(time.Now()) {
		return "", false
	}
	return entry.abs, true
}

// storeStreamPath 记下通过库根和 stat 校验的路径。
func (s *SQLiteStore) storeStreamPath(movieID, fileID, abs string) {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	if s.streamPaths == nil {
		s.streamPaths = map[string]streamPathEntry{}
	}
	s.streamPaths[streamPathKey(movieID, fileID)] = streamPathEntry{abs: abs, expires: time.Now().Add(streamPathCacheTTL)}
}

// dropStreamPath 丢弃一次 stat 失败的缓存项。
func (s *SQLiteStore) dropStreamPath(movieID, fileID string) {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	delete(s.streamPaths, streamPathKey(movieID, fileID))
}

// cachedLibraryRoots 复用已加载的库根，直到设置或路径变更把它清空。
func (s *SQLiteStore) cachedLibraryRoots(ctx context.Context) ([]string, error) {
	s.streamMu.Lock()
	if s.streamRootsFresh {
		roots := append([]string(nil), s.streamRoots...)
		s.streamMu.Unlock()
		return roots, nil
	}
	s.streamMu.Unlock()
	rows, err := s.ListLibraryPaths(ctx)
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(rows))
	for _, row := range rows {
		root := strings.TrimSpace(row.Path)
		if root == "" {
			continue
		}
		absRoot, err := filepath.Abs(filepath.Clean(root))
		if err != nil {
			continue
		}
		roots = append(roots, absRoot)
	}
	s.streamMu.Lock()
	s.streamRoots = append([]string(nil), roots...)
	s.streamRootsFresh = true
	s.streamMu.Unlock()
	return roots, nil
}

// InvalidateStreamPathCache 在资料库路径或设置变更后丢弃流媒体授权缓存。
func (s *SQLiteStore) InvalidateStreamPathCache() {
	s.streamMu.Lock()
	s.streamRootsFresh = false
	s.streamRoots = nil
	s.streamPaths = nil
	s.streamMu.Unlock()
}

// streamPathKey 把作品和分片组成缓存键。
func streamPathKey(movieID, fileID string) string {
	return movieID + "\x00" + fileID
}

// pathAllowedByRoots 判断绝对路径是否落在任一资料库根下。
func pathAllowedByRoots(absVideo string, roots []string) bool {
	for _, root := range roots {
		if pathUnderLibraryRoot(absVideo, root) {
			return true
		}
	}
	return false
}

// requireRegularFile 用一次 stat 确认路径存在且是普通文件。
func requireRegularFile(absVideo string) error {
	st, err := os.Stat(absVideo)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrMovieVideoNotFound
		}
		return err
	}
	if !st.Mode().IsRegular() {
		return ErrMovieVideoNotFile
	}
	return nil
}

// OpenMovieVideoFile opens the on-disk primary video for a movie after validating it lies under
// a configured library path (same roots as GET /api/settings libraryPaths).
func (s *SQLiteStore) OpenMovieVideoFile(ctx context.Context, movieID string) (*os.File, string, error) {
	absVideo, err := s.ResolvePrimaryVideoPath(ctx, movieID)
	if err != nil {
		return nil, "", err
	}

	f, err := os.Open(absVideo)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", ErrMovieVideoNotFound
		}
		return nil, "", err
	}
	return f, filepath.Base(absVideo), nil
}

// pathUnderLibraryRoot reports whether target is root or a path inside root (filepath.Rel, rejects "..").
func pathUnderLibraryRoot(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return !strings.HasPrefix(rel, "..")
}
