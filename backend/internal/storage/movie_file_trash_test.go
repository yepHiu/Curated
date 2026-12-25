package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"errors"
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
