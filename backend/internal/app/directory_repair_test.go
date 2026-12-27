package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

func TestDirectoryRepair(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	root := filepath.Join(dir, "media")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, data string) {
		must(os.WriteFile(filepath.Join(root, rel), []byte(data), 0644))
	}
	must(os.MkdirAll(filepath.Join(root, "DEMO-123"), 0755))
	write("DEMO-123.mp4", "version")
	write("DEMO-123/DEMO-123.mp4", "original")
	write("DEMO-123/movie.nfo", "<movie><originaltitle>DEMO-123</originaltitle></movie>")
	write("DEMO-123/cover.jpg", "correct")
	write("cover.jpg", "shared")
	write("T28-123.mp4", "new")
	write("other.mp4", "unknown")
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(dir, "db")
	cfg.CacheDir = filepath.Join(dir, "cache")
	cfg.OrganizeLibrary = false
	store, err := storage.NewSQLiteStore(cfg.DatabasePath)
	must(err)
	defer store.Close()
	must(store.Migrate(ctx))
	p, err := store.AddLibraryPath(ctx, root, "media")
	must(err)
	a := newTestApp(t, store, cfg)
	defer a.Close()
	src := filepath.Join(root, "DEMO-123.mp4")
	old, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: src, Number: "DEMO-123"}, storage.ScannedFileIdentity{})
	must(err)
	must(store.SaveMovieMetadata(ctx, scraper.Metadata{MovieID: old.MovieID, Number: "DEMO-123", Title: "Sample", CoverURL: "https://example.org/cover.jpg"}))
	must(store.UpdateMediaAssetLocalPath(ctx, old.MovieID, "cover", "https://example.org/cover.jpg", filepath.Join(root, "cover.jpg")))
	preview := func() contracts.DirectoryRepairReport {
		plan, err := a.RepairDirectory(ctx, p.ID, contracts.DirectoryRepairRequest{Action: "preview"})
		must(err)
		return plan
	}
	apply := func(id string) (contracts.DirectoryRepairReport, error) {
		return a.RepairDirectory(ctx, p.ID, contracts.DirectoryRepairRequest{Action: "apply", PreviewID: id})
	}
	first := preview()
	if len(first.Items) != 3 || first.Items[0].Images != 1 || first.Items[0].Target != filepath.Join("DEMO-123", "DEMO-123 (2).mp4") {
		t.Fatalf("preview: %+v", first)
	}
	if _, err := os.Stat(filepath.Join(root, "T28-123")); !os.IsNotExist(err) {
		t.Fatal("preview created directory")
	}
	write("T28-123.mp4", "changed source")
	if _, err := apply(first.PreviewID); !errors.Is(err, contracts.ErrDirectoryChanged) {
		t.Fatal("stale plan accepted", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("stale preview moved a file")
	}
	result, err := apply(preview().PreviewID)
	must(err)
	if result.Items[0].Status != "moved" || result.Items[1].Status != "moved" || result.Items[2].Status != "unknown" {
		t.Fatalf("result: %+v", result)
	}
	detail, err := store.GetMovieDetail(ctx, old.MovieID)
	must(err)
	if len(detail.Files) != 1 || detail.Files[0].ID != old.FileID || detail.Location != filepath.Join(root, first.Items[0].Target) || detail.Location != detail.Files[0].Location {
		t.Fatalf("file identity or projection changed: %+v", detail.Files)
	}
	img, err := store.OpenMovieAssetFile(ctx, old.MovieID, "cover", cfg.CacheDir)
	must(err)
	img.Close()
	if img.Name() != filepath.Join(root, "DEMO-123", "cover.jpg") {
		t.Fatal(img.Name())
	}
	for name, want := range map[string]string{"cover.jpg": "shared", "DEMO-123/DEMO-123.mp4": "original", first.Items[0].Target: "version", "T28-123/T28-123.mp4": "changed source", "other.mp4": "unknown"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		must(err)
		if string(data) != want {
			t.Fatal(name)
		}
	}
	// Simulate a rescan that moved the video but left the shared cover reference behind.
	must(store.UpdateMediaAssetLocalPath(ctx, old.MovieID, "cover", "https://example.org/cover.jpg", filepath.Join(root, "cover.jpg")))
	art := preview()
	if len(art.Items) != 2 || art.Items[1].Status != "relink" {
		t.Fatalf("art-only preview: %+v", art)
	}
	fixed, err := apply(art.PreviewID)
	must(err)
	if fixed.Items[1].Status != "linked" {
		t.Fatalf("art-only repair: %+v", fixed)
	}
	if again := preview(); len(again.Items) != 1 || again.Items[0].Status != "unknown" {
		t.Fatalf("repeat: %+v", again)
	}
}
