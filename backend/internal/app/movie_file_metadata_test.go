package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func createSyntheticMP4(t *testing.T, dest string) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not available")
	}
	args := []string{
		"-v", "error", "-y",
		"-f", "lavfi", "-i", "color=c=black:s=640x360:d=2",
		"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
		"-t", "2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		dest,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		fallback := []string{
			"-v", "error", "-y",
			"-f", "lavfi", "-i", "color=c=black:s=640x360:d=2",
			"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
			"-t", "2",
			"-c:v", "mpeg4", "-pix_fmt", "yuv420p",
			"-c:a", "aac",
			dest,
		}
		if out2, err2 := exec.Command(ffmpeg, fallback...).CombinedOutput(); err2 != nil {
			t.Fatalf("ffmpeg failed (libx264: %v: %s; mpeg4: %v: %s)", err, string(out), err2, string(out2))
		}
	}
}

func TestMovieFileMediaMetadataScanAndEnrich(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	lib := t.TempDir()
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(root, "app.db")
	cfg.CacheDir = filepath.Join(root, "cache")
	cfg.OrganizeLibrary = false

	videoPath := filepath.Join(lib, "META-100.mp4")
	createSyntheticMP4(t, videoPath)
	stat, err := os.Stat(videoPath)
	if err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, lib, "lib"); err != nil {
		t.Fatal(err)
	}

	a := newTestApp(t, store, cfg)
	defer a.Close()

	// 1. Scan imports file and populates file_size, duration_sec, resolution and media_probe_cache.
	var buf bytes.Buffer
	paths := []string{lib}
	a.runScan(ctx, &buf, startScanTask(a, store, ctx, paths), paths)

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("ListMovies = %+v, err=%v", page, err)
	}
	movieID := page.Items[0].ID

	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || len(detail.Files) != 1 {
		t.Fatalf("GetMovieDetail = %+v, err=%v", detail, err)
	}
	f := detail.Files[0]
	if f.FileSize != stat.Size() {
		t.Fatalf("fileSize = %d, want %d", f.FileSize, stat.Size())
	}
	if f.DurationSec <= 1.5 || f.DurationSec >= 3.0 {
		t.Fatalf("durationSec = %v, want ~2.0", f.DurationSec)
	}
	if f.Resolution != "640×360" {
		t.Fatalf("resolution = %q, want 640×360", f.Resolution)
	}

	cached, err := store.GetMediaProbeCache(ctx, filepath.Clean(videoPath))
	if err != nil || cached == nil {
		t.Fatalf("GetMediaProbeCache = %+v, err=%v", cached, err)
	}
	if cached.VideoWidth != 640 || cached.VideoHeight != 360 {
		t.Fatalf("cached dimensions = %dx%d, want 640x360", cached.VideoWidth, cached.VideoHeight)
	}

	// 2. Re-scanning unchanged file preserves all metadata fields.
	a.runScan(ctx, &buf, startScanTask(a, store, ctx, paths), paths)
	detail2, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || len(detail2.Files) != 1 {
		t.Fatalf("GetMovieDetail after rescan = %+v, err=%v", detail2, err)
	}
	if detail2.Files[0].FileSize != stat.Size() || detail2.Files[0].Resolution != "640×360" || detail2.Files[0].DurationSec <= 1.5 {
		t.Fatalf("rescan lost metadata: %+v", detail2.Files[0])
	}

	// 3. Clearing columns (simulating pre-fix DB) and calling GET /api/library/movies/{id} backfills response and SQLite.
	db, err := sql.Open("sqlite", cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE movie_files SET file_size=0, duration_sec=0, resolution='' WHERE id=?`, f.ID); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/library/movies/"+movieID, nil)
	rec := httptest.NewRecorder()
	a.HTTPHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET movie status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var got contracts.MovieDetailDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].FileSize != stat.Size() || got.Files[0].Resolution != "640×360" || got.Files[0].DurationSec <= 1.5 {
		t.Fatalf("HTTP detail files = %+v", got.Files)
	}
	persisted, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || persisted.Files[0].FileSize != stat.Size() || persisted.Files[0].Resolution != "640×360" || persisted.Files[0].DurationSec <= 1.5 {
		t.Fatalf("persisted detail files = %+v, err=%v", persisted.Files, err)
	}

	// 4. Clearing columns again and calling ensureMovieFilesMediaMetadata repopulates SQLite.
	if _, err := db.Exec(`UPDATE movie_files SET file_size=0, duration_sec=0, resolution='' WHERE id=?`, f.ID); err != nil {
		t.Fatal(err)
	}
	a.ensureMovieFilesMediaMetadata(ctx, movieID)
	afterEnsure, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || afterEnsure.Files[0].FileSize != stat.Size() || afterEnsure.Files[0].Resolution != "640×360" || afterEnsure.Files[0].DurationSec <= 1.5 {
		t.Fatalf("after ensure detail files = %+v, err=%v", afterEnsure.Files, err)
	}

	// 5. Vanished files and missing-on-disk files must not error or mutate vanished rows.
	missingPath := filepath.Join(lib, "missing.mp4")
	filesToEnrich := []contracts.MovieFileDTO{
		{ID: "vanished-1", Location: videoPath, Status: "vanished", FileSize: 0, DurationSec: 0, Resolution: ""},
		{ID: "missing-1", Location: missingPath, Status: "present", FileSize: 0, DurationSec: 0, Resolution: ""},
	}
	a.EnrichMovieFilesMetadata(ctx, filesToEnrich)
	if filesToEnrich[0].FileSize != 0 || filesToEnrich[0].DurationSec != 0 || filesToEnrich[0].Resolution != "" {
		t.Fatalf("vanished file mutated: %+v", filesToEnrich[0])
	}
	if filesToEnrich[1].FileSize != 0 || filesToEnrich[1].DurationSec != 0 || filesToEnrich[1].Resolution != "" {
		t.Fatalf("missing file mutated: %+v", filesToEnrich[1])
	}
}
