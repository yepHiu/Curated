package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storagehealth"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// ListTrashedMovieFiles 按回收时间分页，同名文件保留完整路径与稳定身份。
func (s *SQLiteStore) ListTrashedMovieFiles(ctx context.Context, limit, offset int) ([]contracts.TrashedMovieFileDTO, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.id,f.movie_id,m.code,f.trashed_at,coalesce(m.trashed_at,'')<>'',f.purge_pending<>0,
 coalesce(nullif(f.original_location,''),f.location),f.part_index,f.status,f.file_size,f.duration_sec,f.resolution,f.ltx_auto,f.ltx_manual
 FROM movie_files f JOIN movies m ON m.id=f.movie_id WHERE f.trashed_at<>'' ORDER BY f.trashed_at DESC,f.id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []contracts.TrashedMovieFileDTO{}
	for rows.Next() {
		var f contracts.TrashedMovieFileDTO
		if err := rows.Scan(&f.ID, &f.MovieID, &f.Code, &f.TrashedAt, &f.MovieTrashed, &f.PurgePending, &f.Location, &f.PartIndex, &f.Status, &f.FileSize, &f.DurationSec, &f.Resolution, &f.LtxAuto, &f.LtxManual); err != nil {
			return nil, err
		}
		f.FileName = filepath.Base(f.Location)
		items = append(items, f)
	}
	return items, rows.Err()
}

var (
	ErrFileTrashConflict = errors.New("file trash state changed")
	ErrFileTrashLast     = errors.New("last movie file")
	ErrFileTrashIdentity = errors.New("file unavailable or identity changed")
	ErrFileTrashBusy     = errors.New("movie file in use")
)

// BeginMovieFileScan 在自动整理前检查回收状态，调用方须在本次文件处理结束后释放读锁。
func (s *SQLiteStore) BeginMovieFileScan(ctx context.Context, path string) (release func(), skip bool, err error) {
	s.fileLifecycle.RLock()
	if protected, e := s.TransferProtected(ctx, path); e != nil || protected {
		if e != nil {
			s.fileLifecycle.RUnlock()
			return nil, false, e
		}
		return s.fileLifecycle.RUnlock, true, nil
	}
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movie_files WHERE location=? AND trashed_at<>'')`, filepath.Clean(path)).Scan(&skip)
	if err != nil {
		s.fileLifecycle.RUnlock()
		return nil, false, err
	}
	return s.fileLifecycle.RUnlock, skip, nil
}

type recycleTarget struct {
	path, status, stamp string
	identity            storagehealth.FileIdentity
	hash                string
	pending             int
}

// recycleTarget 校验作品归属和回收批次，已整片回收时禁止操作单个文件。
func (s *SQLiteStore) recycleTarget(ctx context.Context, movie, file, stamp string) (recycleTarget, error) {
	var f recycleTarget
	err := s.db.QueryRowContext(ctx, `SELECT f.location,f.status,f.trashed_at,f.os_file_id,f.file_size,f.file_mtime_ns,f.partial_hash,f.purge_pending FROM movie_files f JOIN movies m ON m.id=f.movie_id WHERE m.id=? AND f.id=? AND coalesce(m.trashed_at,'')=''`, movie, file).Scan(&f.path, &f.status, &f.stamp, &f.identity.OSFileID, &f.identity.Size, &f.identity.MtimeNS, &f.hash, &f.pending)
	if errors.Is(err, sql.ErrNoRows) || f.stamp != stamp {
		return f, ErrFileTrashConflict
	}
	return f, err
}

// fingerprint 仅接受真实普通文件，核对扫描时已有的身份并在回收时补齐旧库缺失的指纹。
func (f *recycleTarget) fingerprint(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ErrFileTrashIdentity
	}
	id, err := storagehealth.ReadFileIdentity(path)
	if err != nil || id.OSFileID == "" {
		return ErrFileTrashIdentity
	}
	if f.identity.OSFileID != "" && id.OSFileID != f.identity.OSFileID || f.identity.Size != 0 && id.Size != f.identity.Size || f.identity.MtimeNS != 0 && id.MtimeNS != f.identity.MtimeNS {
		return ErrFileTrashIdentity
	}
	hash, _, err := storagehealth.ComputePartialHash(path)
	if err != nil || f.hash != "" && f.hash != hash {
		return ErrFileTrashIdentity
	}
	f.identity = id
	f.hash = hash
	return nil
}

// ChangeMovieFileTrash 空时间戳表示回收，恢复必须匹配本次回收时间。指纹读取不占用 SQLite 写连接。
func (s *SQLiteStore) ChangeMovieFileTrash(ctx context.Context, movie, file, stamp string) error {
	s.fileLifecycle.Lock()
	defer s.fileLifecycle.Unlock()
	f, err := s.recycleTarget(ctx, movie, file, stamp)
	if err != nil {
		return err
	}
	if f.pending != 0 {
		return ErrFileTrashConflict
	}
	if f.status == "present" {
		if err = f.fingerprint(f.path); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	next := ""
	if stamp == "" {
		var others int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM movie_files WHERE movie_id=? AND id<>? AND trashed_at=''`, movie, file).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrFileTrashLast
		}
		next = time.Now().UTC().Format(time.RFC3339Nano)
	}
	res, err := tx.ExecContext(ctx, `UPDATE movie_files SET trashed_at=?,os_file_id=?,file_size=?,file_mtime_ns=?,partial_hash=? WHERE movie_id=? AND id=? AND trashed_at=? AND location=? AND status=? AND movie_id IN (SELECT id FROM movies WHERE coalesce(trashed_at,'')='')`, next, f.identity.OSFileID, f.identity.Size, f.identity.MtimeNS, f.hash, movie, file, stamp, f.path, f.status)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrFileTrashConflict
	}
	if next != "" {
		if _, err = tx.ExecContext(ctx, `UPDATE movie_file_recovery_candidates SET status='expired' WHERE status='pending' AND (candidate_file_id=? OR vanished_file_id=?)`, file, file); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM playback_progress WHERE movie_id=? AND file_id=?`, movie, file); err != nil {
			return err
		}
	}
	// 只填补缺失的作品级续播，不覆盖用户后来播放的另一份文件。
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO playback_progress(movie_id,file_id,position_sec,duration_sec,updated_at)
 SELECT f.movie_id,f.id,p.position_sec,p.duration_sec,p.updated_at FROM movie_files f JOIN movie_file_progress p ON p.file_id=f.id WHERE f.movie_id=? AND f.trashed_at='' AND f.status='present' ORDER BY p.updated_at DESC LIMIT 1`, movie); err != nil {
		return err
	}
	if err = updateMoviePrimaryLocationTx(ctx, tx, movie); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.InvalidateStreamPathCache()
	return nil
}
