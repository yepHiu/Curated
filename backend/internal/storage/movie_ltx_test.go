package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"testing"
	"time"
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

// TestLTXFileBinAndSavedView 验证手动版本与自动版本的汇总、同片去重、回收和恢复联动。
func TestLTXFileBinAndSavedView(t *testing.T) {
	s, root := multipartStore(t)
	ctx := context.Background()
	id := addMultipartFile(t, s, root, "DEMO-123-CD1.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-123-CD2-LTX.mp4", "DEMO-123")
	addMultipartFile(t, s, root, "DEMO-345.mp4", "DEMO-345")
	d, err := s.GetMovieDetail(ctx, id)
	if err != nil || !d.HasLtx || len(d.Files) != 2 {
		t.Fatal(d, err)
	}
	first, second := d.Files[0].ID, d.Files[1].ID
	_, err = s.CreateSavedView(ctx, "version", "LTX", contracts.SavedViewFiltersV1{SchemaVersion: 1, LtxOnly: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// 列表、保存视图和独立卡片都必须反映最后一次写入。
	check := func(total int) {
		t.Helper()
		list, err := s.ListMovies(ctx, contracts.ListMoviesRequest{LtxOnly: true, Limit: 1})
		if err != nil || list.Total != total || len(list.Items) != total {
			t.Fatal(list, err)
		}
		view, err := s.RunSavedView(ctx, "version", 1, 0)
		if err != nil || view.Total != total {
			t.Fatal(view, err)
		}
		cards, err := s.MovieCards(ctx, []string{id})
		if err != nil || len(cards.Items) != 1 || cards.Items[0].HasLtx != (total == 1) {
			t.Fatal(cards, err)
		}
	}
	for _, manual := range []bool{true, true, false} {
		row, err := s.SetMovieFileLTX(ctx, id, first, manual)
		if err != nil || !row.HasLtx || row.LtxManual != manual {
			t.Fatal(row, err)
		}
		check(1)
	}
	if err := s.ChangeMovieFileTrash(ctx, id, second, ""); err != nil {
		t.Fatal(err)
	}
	check(0)
	if _, err := s.SetMovieFileLTX(ctx, id, second, true); err != ErrFileTrashConflict {
		t.Fatal(err)
	}
	bin, err := s.ListTrashedMovieFiles(ctx, 20, 0)
	if err != nil || len(bin) != 1 || !bin[0].LtxAuto {
		t.Fatal(bin, err)
	}
	if err := s.ChangeMovieFileTrash(ctx, id, second, bin[0].TrashedAt); err != nil {
		t.Fatal(err)
	}
	check(1)
}
