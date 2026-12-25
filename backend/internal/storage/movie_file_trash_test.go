package storage

import (
	"context"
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
