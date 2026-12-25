package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"testing"
)

// TestMovieFileLTXIdentity 验证整理、重扫和明确替换时自动与手动标记的归属。
func TestMovieFileLTXIdentity(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	id := addMultipartFile(t, s, root+"/ltx", "DEMO-123.mp4", "DEMO-123")
	files, err := s.ListMovieFiles(ctx, id, "DEMO-123")
	if err != nil || len(files) != 1 || files[0].LtxAuto {
		t.Fatalf("folder matched: %+v %v", files, err)
	}
	file := files[0]
	item := contracts.ScanFileResultDTO{Path: file.Location, Number: "DEMO-123", FileName: file.FileName}
	if _, err := s.db.Exec(`UPDATE movie_files SET ltx_manual=1,partial_hash='old' WHERE id=?`, file.ID); err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{"old", "new"} {
		if _, err := s.PersistScanMovieWithIdentity(ctx, item, ScannedFileIdentity{PartialHash: hash}); err != nil {
			t.Fatal(err)
		}
		rows, err := s.ListMovieFiles(ctx, id, item.Number)
		if err != nil || len(rows) != 1 || rows[0].LtxManual != (hash == "old") {
			t.Fatalf("hash %s: %+v %v", hash, rows, err)
		}
	}
	addMultipartFile(t, s, root, "DEMO-123-Ltx.mp4", item.Number)
	var marked int
	if err := s.db.QueryRow(`SELECT count(*) FROM movie_files WHERE ltx_auto=1`).Scan(&marked); err != nil || marked != 1 {
		t.Fatalf("marked %d: %v", marked, err)
	}
}
