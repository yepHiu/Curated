package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"path/filepath"
)

// ListTrashedMovieFiles 按回收时间分页，同名文件保留完整路径与稳定身份。
func (s *SQLiteStore) ListTrashedMovieFiles(ctx context.Context, limit, offset int) ([]contracts.TrashedMovieFileDTO, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.id,f.movie_id,m.code,f.trashed_at,coalesce(m.trashed_at,'')<>'',f.purge_pending,
 coalesce(nullif(f.original_location,''),f.location),f.part_index,f.status,f.file_size,f.duration_sec,f.resolution
 FROM movie_files f JOIN movies m ON m.id=f.movie_id WHERE f.trashed_at<>'' ORDER BY f.trashed_at DESC,f.id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []contracts.TrashedMovieFileDTO{}
	for rows.Next() {
		var f contracts.TrashedMovieFileDTO
		if err := rows.Scan(&f.ID, &f.MovieID, &f.Code, &f.TrashedAt, &f.MovieTrashed, &f.PurgePending, &f.Location, &f.PartIndex, &f.Status, &f.FileSize, &f.DurationSec, &f.Resolution); err != nil {
			return nil, err
		}
		f.FileName = filepath.Base(f.Location)
		items = append(items, f)
	}
	return items, rows.Err()
}
