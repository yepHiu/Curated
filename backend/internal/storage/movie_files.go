package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"sort"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/library/moviecode"
)

// ListMovieFiles 返回作品尚未回收的文件，数字分片顺序稳定，未标序号者按文件名排列。
// For vanished files whose original path was reused by another version, Location exposes original_location.
func (s *SQLiteStore) ListMovieFiles(ctx context.Context, movieID, code string) ([]contracts.MovieFileDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, location, original_location, part_index, status, vanished_at, vanished_reason, file_size, duration_sec, resolution, ltx_auto, ltx_manual
		FROM movie_files
		WHERE movie_id = ? AND trashed_at=''`, movieID)
	if err != nil {
		return nil, err
	}
	files := make([]contracts.MovieFileDTO, 0)
	for rows.Next() {
		var file contracts.MovieFileDTO
		var origLoc string
		if err := rows.Scan(
			&file.ID, &file.Location, &origLoc, &file.PartIndex,
			&file.Status, &file.VanishedAt, &file.VanishedReason,
			&file.FileSize, &file.DurationSec, &file.Resolution, &file.LtxAuto, &file.LtxManual,
		); err != nil {
			rows.Close()
			return nil, err
		}
		if origLoc != "" {
			file.Location = origLoc
		}
		if file.Status == "" {
			file.Status = "present"
		}
		file.FileName = filepath.Base(file.Location)
		if file.PartIndex == 0 {
			file.PartIndex = moviecode.ExtractPartIndex(file.Location, code)
		}
		files = append(files, file)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(files, func(i, j int) bool {
		// 未标分片的原始文件在明确序号前，序号按数字而非字典排序。
		if files[i].PartIndex != files[j].PartIndex {
			return files[i].PartIndex < files[j].PartIndex
		}
		if strings.EqualFold(files[i].FileName, files[j].FileName) {
			return files[i].Location < files[j].Location
		}
		return strings.ToLower(files[i].FileName) < strings.ToLower(files[j].FileName)
	})
	return files, nil
}

// GetMoviePlaybackDetail 校验文件归属并选择可播放视频；失联分片拒绝播放并优先回落到在线分片。
func (s *SQLiteStore) GetMoviePlaybackDetail(ctx context.Context, movieID string) (contracts.MovieDetailDTO, error) {
	detail, err := s.GetMovieDetail(ctx, movieID)
	if err != nil {
		return detail, err
	}
	selected := contracts.MovieFileSelection(ctx)
	if selected != "" {
		for _, file := range detail.Files {
			if file.ID == selected {
				if file.Status == "vanished" {
					return contracts.MovieDetailDTO{}, contracts.ErrMovieFileVanished
				}
				detail.Location = file.Location
				detail.SelectedFileID = file.ID
				return detail, nil
			}
		}
		return contracts.MovieDetailDTO{}, sql.ErrNoRows
	}

	// No explicit selection: prefer saved playback_progress file if still present.
	var savedFileID string
	_ = s.db.QueryRowContext(ctx, `SELECT file_id FROM playback_progress WHERE movie_id = ?`, movieID).Scan(&savedFileID)
	if savedFileID != "" {
		for _, file := range detail.Files {
			if file.ID == savedFileID && file.Status != "vanished" {
				detail.Location = file.Location
				detail.SelectedFileID = file.ID
				return detail, nil
			}
		}
	}
	for _, file := range detail.Files {
		if file.Status != "vanished" {
			detail.Location = file.Location
			detail.SelectedFileID = file.ID
			return detail, nil
		}
	}
	if len(detail.Files) > 0 {
		return contracts.MovieDetailDTO{}, contracts.ErrMovieFileVanished
	}
	return detail, nil
}

// updateMoviePrimaryLocationTx keeps movies.location pointing at the first present part (or first part if all vanished).
func updateMoviePrimaryLocationTx(ctx context.Context, tx *sql.Tx, movieID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE movies SET
			location = COALESCE((
				SELECT location FROM movie_files
				WHERE movie_id = ? AND trashed_at='' AND status = 'present'
				ORDER BY part_index, location LIMIT 1
			), (
				SELECT COALESCE(NULLIF(original_location, ''), location) FROM movie_files
				WHERE movie_id = ? AND trashed_at=''
				ORDER BY part_index, location LIMIT 1
			), location),
			updated_at = ?
		WHERE id = ?`, movieID, movieID, nowUTC(), movieID)
	return err
}

// saveScanMovieFileTx 追加或重复识别同一作品文件，绝不覆盖另一分片路径。
func saveScanMovieFileTx(ctx context.Context, tx *sql.Tx, movieID, code, path string) error {
	id := newDistinctFileID(movieID, path, ScannedFileIdentity{})
	_, err := tx.ExecContext(ctx, `INSERT INTO movie_files(id, movie_id, location, part_index, status, last_seen_at)
 VALUES(?, ?, ?, ?, 'present', ?) ON CONFLICT(location) DO UPDATE SET part_index=excluded.part_index, status='present', vanished_at='', vanished_reason='', last_seen_at=excluded.last_seen_at
 WHERE movie_files.trashed_at='' AND movie_files.movie_id=excluded.movie_id`, id, movieID, path, moviecode.ExtractPartIndex(path, code), nowUTC())
	if err != nil {
		return err
	}
	// location 仅作为旧客户端的首个在线文件投影；新播放器明确传递文件 ID。
	return updateMoviePrimaryLocationTx(ctx, tx, movieID)
}

// RelocateMovieFile 在扫描整理改名后同步已登记的子路径和旧主路径投影，不改变文件 ID。
func (s *SQLiteStore) RelocateMovieFile(ctx context.Context, oldPath, newPath string) error {
	return s.relocateMovieFile(ctx, oldPath, newPath, "", nil)
}

func (s *SQLiteStore) relocateMovieFile(ctx context.Context, oldPath, newPath, expectedID string, images []string) error {
	if filepath.Clean(oldPath) == filepath.Clean(newPath) {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if expectedID != "" {
		var movieID string
		if err := tx.QueryRowContext(ctx, `SELECT f.movie_id FROM movie_files f JOIN movies m ON m.id=f.movie_id
        WHERE f.id=? AND f.location=? AND f.status='present' AND f.trashed_at='' AND f.purge_pending=0 AND coalesce(m.trashed_at,'')=''`, expectedID, oldPath).Scan(&movieID); err != nil {
			return err
		}
		if err := repairImagesTx(ctx, tx, movieID, filepath.Dir(oldPath), filepath.Dir(newPath), images); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE movie_files SET location=?, original_location='', status='present', vanished_at='', vanished_reason='', last_seen_at=? WHERE trashed_at='' AND location=?`, newPath, nowUTC(), oldPath); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE movies SET location=? WHERE trashed_at='' AND location=?`, newPath, oldPath); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.InvalidateStreamPathCache()
	return nil
}

// LookupCachedFileMediaMeta returns cached duration and resolution when path, size, and mtime match.
func (s *SQLiteStore) LookupCachedFileMediaMeta(ctx context.Context, cleanPath string, size, mtimeNS int64) (durationSec float64, resolution string, ok bool) {
	if size <= 0 || mtimeNS == 0 {
		return 0, "", false
	}
	var dur float64
	var res string
	err := s.db.QueryRowContext(ctx, `
		SELECT duration_sec, resolution FROM movie_files
		WHERE location = ? AND status = 'present' AND file_size = ? AND file_mtime_ns = ?
		  AND duration_sec > 0 AND resolution != ''
		LIMIT 1`, filepath.Clean(cleanPath), size, mtimeNS).Scan(&dur, &res)
	if err != nil || dur <= 0 || strings.TrimSpace(res) == "" {
		return 0, "", false
	}
	return dur, strings.TrimSpace(res), true
}

// UpdateMovieFileMediaMetadata fills known media properties on a present movie_files row without overwriting existing non-empty values with zeros/empties.
func (s *SQLiteStore) UpdateMovieFileMediaMetadata(ctx context.Context, fileID string, size, mtimeNS int64, durationSec float64, resolution string) error {
	fileID = strings.TrimSpace(fileID)
	resolution = strings.TrimSpace(resolution)
	if fileID == "" || (size <= 0 && mtimeNS == 0 && durationSec <= 0 && resolution == "") {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE movie_files SET
			file_size = CASE WHEN ? > 0 THEN ? ELSE file_size END,
			file_mtime_ns = CASE WHEN ? > 0 THEN ? ELSE file_mtime_ns END,
			duration_sec = CASE WHEN ? > 0 THEN ? ELSE duration_sec END,
			resolution = CASE WHEN ? != '' THEN ? ELSE resolution END
		WHERE id = ? AND status = 'present'`,
		size, size,
		mtimeNS, mtimeNS,
		durationSec, durationSec,
		resolution, resolution,
		fileID)
	return err
}

// UpdateMovieFileMediaMetadataByPath fills known media properties on a present movie_files row matched by location without overwriting existing non-empty values with zeros/empties.
func (s *SQLiteStore) UpdateMovieFileMediaMetadataByPath(ctx context.Context, cleanPath string, size, mtimeNS int64, durationSec float64, resolution string) error {
	cleanPath = filepath.Clean(strings.TrimSpace(cleanPath))
	resolution = strings.TrimSpace(resolution)
	if cleanPath == "" || cleanPath == "." || (size <= 0 && mtimeNS == 0 && durationSec <= 0 && resolution == "") {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE movie_files SET
			file_size = CASE WHEN ? > 0 THEN ? ELSE file_size END,
			file_mtime_ns = CASE WHEN ? > 0 THEN ? ELSE file_mtime_ns END,
			duration_sec = CASE WHEN ? > 0 THEN ? ELSE duration_sec END,
			resolution = CASE WHEN ? != '' THEN ? ELSE resolution END
		WHERE location = ? AND status = 'present'`,
		size, size,
		mtimeNS, mtimeNS,
		durationSec, durationSec,
		resolution, resolution,
		cleanPath)
	return err
}
