package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestFileTrashScope 校验迁移默认值和在库、回收两个集合的范围。
func TestFileTrashScope(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	id := addMultipartFile(t, s, root, "DEMO-123-CD1.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-123-CD2.mp4", "DEMO-123")
	before, err := s.GetMovieDetail(ctx, id)
	if err != nil || before.FileCount != 2 {
		t.Fatal(err, before)
	}
	if _, err = s.db.Exec(`UPDATE movie_files SET trashed_at='2026-12-26' WHERE id=?`, before.Files[1].ID); err != nil {
		t.Fatal(err)
	}
	after, err := s.GetMovieDetail(ctx, id)
	if err != nil || after.FileCount != 1 || len(after.Files) != 1 {
		t.Fatal(err, after)
	}
	bin, err := s.ListTrashedMovieFiles(ctx, 20, 0)
	if err != nil || len(bin) != 1 || bin[0].ID != before.Files[1].ID {
		t.Fatal(err, bin)
	}
}

// TestFileTrashLifecycle 验证续播和恢复只使用目标文件自己的进度。
func TestFileTrashLifecycle(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	id := addMultipartFile(t, s, root, "DEMO-123-CD1.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-123-CD2.mp4", "DEMO-123")
	d, _ := s.GetMovieDetail(ctx, id)
	first, second := d.Files[0], d.Files[1]
	for i, f := range d.Files {
		if err := s.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, f.ID), id, float64(20+i), 100); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ChangeMovieFileTrash(ctx, id, second.ID, ""); err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPlaybackProgress(ctx, id)
	if err != nil || p == nil || p.FileID != first.ID || p.PositionSec != 20 {
		t.Fatal(p, err)
	}
	if err := s.ChangeMovieFileTrash(ctx, id, first.ID, ""); !errors.Is(err, ErrFileTrashLast) {
		t.Fatal(err)
	}
	result, err := s.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Number: d.Code, Path: second.Location}, ScannedFileIdentity{})
	if err != nil || result.Status != "skipped" {
		t.Fatal(err, result)
	}
	bin, _ := s.ListTrashedMovieFiles(ctx, 10, 0)
	if err := s.ChangeMovieFileTrash(ctx, id, second.ID, "stale"); !errors.Is(err, ErrFileTrashConflict) {
		t.Fatal(err)
	}
	if err := s.ChangeMovieFileTrash(ctx, id, second.ID, bin[0].TrashedAt); err != nil {
		t.Fatal(err)
	}
	p, err = s.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, second.ID), id)
	if err != nil || p == nil || p.PositionSec != 21 {
		t.Fatal(err, p)
	}
}

// TestFileTrashConcurrent 并发操作仅能回收两个文件中的一个。
func TestFileTrashConcurrent(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	id := addMultipartFile(t, s, root, "DEMO-123-CD1.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-123-CD2.mp4", "DEMO-123")
	d, _ := s.GetMovieDetail(ctx, id)
	results := make(chan error, 2)
	for _, f := range d.Files {
		// 模拟两个客户端同时提交。
		go func() { results <- s.ChangeMovieFileTrash(ctx, id, f.ID, "") }()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrFileTrashLast || b == nil && a == ErrFileTrashLast) {
		t.Fatal(a, b)
	}
}

// TestFilePurgeIsolation 同名文件、换盘或原路径替换时不能删除其他视频。
func TestFilePurgeIsolation(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	p, err := s.AddLibraryPath(ctx, root, "lib")
	if err != nil {
		t.Fatal(err)
	}
	movie := addMultipartFile(t, s, filepath.Join(root, "a"), "DEMO-123.mp4", "DEMO-123")
	addMultipartFile(t, s, filepath.Join(root, "b"), "DEMO-123.mp4", "DEMO-123")
	d, _ := s.GetMovieDetail(ctx, movie)
	file, other := d.Files[0], d.Files[1]
	subtitle := file.Location + ".srt"
	if err = os.WriteFile(subtitle, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.ChangeMovieFileTrash(ctx, movie, file.ID, ""); err != nil {
		t.Fatal(err)
	}
	bin, _ := s.ListTrashedMovieFiles(ctx, 10, 0)
	stamp := bin[0].TrashedAt
	if _, err = s.DeleteLibraryPathAndPruneOrphanMovies(ctx, p.ID); err != ErrFileTrashConflict {
		t.Fatal(err)
	}
	if err = s.TrashMovie(ctx, movie); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteMoviePermanently(ctx, movie, root); err != ErrFileTrashConflict {
		t.Fatal(err)
	}
	if err = s.RestoreMovie(ctx, movie); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(file.Location, file.Location+".old"); err != nil {
		t.Fatal(err)
	}
	if err = s.PurgeMovieFile(ctx, movie, file.ID, stamp); err != ErrFileTrashIdentity {
		t.Fatal(err)
	}
	if err = os.WriteFile(file.Location, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.PurgeMovieFile(ctx, movie, file.ID, stamp); err != ErrFileTrashIdentity {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file.Location); err != nil || string(b) != "replacement" {
		t.Fatal(err)
	}
	if err = os.Remove(file.Location); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(file.Location+".old", file.Location); err != nil {
		t.Fatal(err)
	}
	if err = s.PurgeMovieFile(ctx, movie, file.ID, stamp); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{other.Location, subtitle} {
		if _, err = os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = os.Stat(file.Location); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	addMultipartFile(t, s, filepath.Dir(file.Location), file.FileName, d.Code)
	after, _ := s.GetMovieDetail(ctx, movie)
	for _, row := range after.Files {
		if row.ID == file.ID {
			t.Fatal("reused deleted file ID")
		}
	}
}

// TestFilePurgeRetry 验证隔离后进程中断，再次确认不删除原路径上的新文件。
func TestFilePurgeRetry(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	if _, err := s.AddLibraryPath(ctx, root, "lib"); err != nil {
		t.Fatal(err)
	}
	id := addMultipartFile(t, s, root, "DEMO-123-CD1.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-123-CD2.mp4", "DEMO-123")
	d, _ := s.GetMovieDetail(ctx, id)
	f := d.Files[1]
	if err := s.ChangeMovieFileTrash(ctx, id, f.ID, ""); err != nil {
		t.Fatal(err)
	}
	bin, _ := s.ListTrashedMovieFiles(ctx, 1, 0)
	stamp := bin[0].TrashedAt
	if _, err := s.db.Exec(`UPDATE movie_files SET purge_pending=1 WHERE id=?`, f.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.Location, filepath.Join(root, purgeName(f.ID, stamp))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Location, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeMovieFile(ctx, id, f.ID, stamp); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(f.Location); err != nil || string(b) != "new" {
		t.Fatal(err)
	}
}
