package storage

import (
	"context"
	"curated-backend/internal/contracts"
)

// 列表、卡片和保存视图共用文件范围。失联保留版本，回收不计入。
const sqlMovieHasLtx = `EXISTS (SELECT 1 FROM movie_files lf WHERE lf.movie_id=m.id AND lf.trashed_at='' AND (lf.ltx_auto=1 OR lf.ltx_manual=1))`

// SetMovieFileLTX 只写手动来源，同一事务返回实际文件与作品状态，防止与回收交错。
func (s *SQLiteStore) SetMovieFileLTX(ctx context.Context, movieID, fileID string, manual bool) (contracts.MovieFileLTXDTO, error) {
	result := contracts.MovieFileLTXDTO{MovieID: movieID, FileID: fileID}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `UPDATE movie_files SET ltx_manual=? WHERE movie_id=? AND id=? AND trashed_at='' AND ltx_manual<>? AND EXISTS(SELECT 1 FROM movies m WHERE m.id=movie_files.movie_id AND coalesce(m.trashed_at,'')='')`, manual, movieID, fileID, manual)
	if err != nil {
		return result, err
	}
	var recycled bool
	err = tx.QueryRowContext(ctx, `SELECT f.ltx_auto, f.ltx_manual, (f.trashed_at<>'' OR coalesce(m.trashed_at,'')<>''), `+sqlMovieHasLtx+` FROM movies m JOIN movie_files f ON f.movie_id=m.id WHERE m.id=? AND f.id=?`, movieID, fileID).Scan(&result.LtxAuto, &result.LtxManual, &recycled, &result.HasLtx)
	if err != nil {
		return result, err
	}
	if recycled {
		return result, ErrFileTrashConflict
	}
	return result, tx.Commit()
}
