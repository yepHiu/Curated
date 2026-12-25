package storage

import (
	"context"
	"crypto/sha256"
	"curated-backend/internal/storagehealth"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// verifiedMovieRoot 要求逻辑路径与真实路径均在同一库根内，拒绝目录链接跳转和换盘。
func (s *SQLiteStore) verifiedMovieRoot(ctx context.Context, path string) (string, error) {
	roots, err := s.ListLibraryPaths(ctx)
	if err != nil {
		return "", err
	}
	var root, id string
	for _, r := range roots {
		if pathUnderLibraryRoot(path, r.Path) && len(r.Path) > len(root) {
			root, id = r.Path, r.ID
		}
	}
	if root == "" || !filepath.IsAbs(path) {
		return "", ErrFileTrashIdentity
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", ErrFileTrashIdentity
	}
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil {
		return "", ErrFileTrashIdentity
	}
	realParent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || realParent != filepath.Join(realRoot, rel) {
		return "", ErrFileTrashIdentity
	}
	probe, err := storagehealth.NewDefaultProbe().Probe(ctx, root)
	if err != nil || !probe.PathReadable || probe.VolumeID == "" {
		return "", ErrFileTrashIdentity
	}
	binding, ok, err := s.GetLibraryPathStorageBinding(ctx, id)
	if err != nil || ok && binding.VolumeID != "" && binding.VolumeID != probe.VolumeID {
		return "", ErrFileTrashIdentity
	}
	return realParent, nil
}

// purgeName 生成与本次回收绑定的临时文件名，扫描器不会登记这个无视频扩展名的文件。
func purgeName(file, stamp string) string {
	return fmt.Sprintf(".curated-delete-%x", sha256.Sum256([]byte(file+"\x00"+stamp)))
}

// PurgeMovieFile 先记录删除意图，隔离目标后复核身份。中断后只处理同一批次的暂存文件。
func (s *SQLiteStore) PurgeMovieFile(ctx context.Context, movie, file, stamp string) error {
	if stamp == "" {
		return ErrFileTrashConflict
	}
	s.fileLifecycle.Lock()
	defer s.fileLifecycle.Unlock()
	f, err := s.recycleTarget(ctx, movie, file, stamp)
	if err != nil {
		return err
	}
	if f.status != "present" || f.identity.OSFileID == "" || f.hash == "" {
		return ErrFileTrashIdentity
	}
	parent, err := s.verifiedMovieRoot(ctx, f.path)
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(parent)
	if err != nil {
		return ErrFileTrashIdentity
	}
	defer dir.Close()
	name, stage := filepath.Base(f.path), purgeName(file, stamp)
	// 0 为正常回收，1 已登记删除意图，2 已隔离且验证原文件，可以安全重试清理。
	advance := func(from, to int) error {
		res, err := s.db.ExecContext(ctx, `UPDATE movie_files SET purge_pending=? WHERE id=? AND movie_id=? AND trashed_at=? AND location=? AND purge_pending=? AND movie_id IN (SELECT id FROM movies WHERE coalesce(trashed_at,'')='')`, to, file, movie, stamp, f.path, from)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrFileTrashConflict
		}
		f.pending = to
		return nil
	}
	_, stageErr := dir.Lstat(stage)
	if f.pending == 0 {
		if !errors.Is(stageErr, os.ErrNotExist) || f.fingerprint(f.path) != nil {
			return ErrFileTrashIdentity
		}
		if err = advance(0, 1); err != nil {
			return err
		}
	}
	if f.pending == 1 {
		if errors.Is(stageErr, os.ErrNotExist) {
			if f.fingerprint(f.path) != nil {
				return ErrFileTrashIdentity
			}
			if err = dir.Rename(name, stage); err != nil {
				_ = advance(1, 0)
				return err
			}
		} else if stageErr != nil {
			return stageErr
		}
		if f.fingerprint(filepath.Join(parent, stage)) != nil {
			return ErrFileTrashIdentity
		}
		if err = advance(1, 2); err != nil {
			return err
		}
	}
	if f.pending != 2 {
		return ErrFileTrashConflict
	}
	if _, err = dir.Lstat(stage); !errors.Is(err, os.ErrNotExist) {
		if err != nil || f.fingerprint(filepath.Join(parent, stage)) != nil {
			return ErrFileTrashIdentity
		}
		if err = dir.Remove(stage); err != nil {
			return err
		}
	}
	// 单文件清理不调用整片删除，不碰共享资源、历史萃取或同目录字幕。
	res, err := s.db.ExecContext(ctx, `DELETE FROM movie_files WHERE id=? AND movie_id=? AND trashed_at=? AND purge_pending=2`, file, movie, stamp)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrFileTrashConflict
	}
	s.InvalidateStreamPathCache()
	return nil
}
