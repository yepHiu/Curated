package app

import (
	"bytes"
	"context"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"os"
	"path/filepath"
	"testing"
)

// TestFileTrashOrganizeRescan 验证自动整理在移动或改名之前跳过回收路径。
func TestFileTrashOrganizeRescan(t *testing.T) {
	root := t.TempDir()
	lib := t.TempDir()
	ctx := context.Background()
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(root, "app.db")
	cfg.CacheDir = filepath.Join(root, "cache")
	cfg.OrganizeLibrary = true
	s, err := storage.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddLibraryPath(ctx, lib, "lib"); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, name := range []string{"DEMO-123-CD1.mp4", "DEMO-123-CD2.mp4"} {
		path := filepath.Join(lib, name)
		if err = os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		out, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "DEMO-123", Path: path})
		if err != nil {
			t.Fatal(err)
		}
		id = out.MovieID
	}
	d, _ := s.GetMovieDetail(ctx, id)
	if err = s.ChangeMovieFileTrash(ctx, id, d.Files[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, s, cfg)
	defer a.Close()
	var buf bytes.Buffer
	paths := []string{lib}
	a.runScan(ctx, &buf, startScanTask(a, s, ctx, paths), paths)
	if _, err = os.Stat(d.Files[0].Location); err != nil {
		t.Fatal(err)
	}
	after, err := s.GetMovieDetail(ctx, id)
	if err != nil || after.FileCount != 1 || after.Files[0].ID != d.Files[1].ID || after.Files[0].Location == d.Files[1].Location {
		t.Fatal(err, after)
	}
}
