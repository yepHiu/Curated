package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scanner"
	"curated-backend/internal/storage"
)

func TestImportScanQueueRestartAndScope(t *testing.T) {
	ctx := t.Context()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	scraper := newBlockingMovieScraper()
	close(scraper.release)
	makeApp := func() *App {
		a := newScrapeQueueTestApp(t, store, scraper, 1)
		a.scanner = scanner.NewService(a.logger)
		a.cfg.Tasks.ScanTimeoutSeconds = 10
		return a
	}
	first := makeApp()
	first.scanning.Store(true)
	root := t.TempDir()
	lib, err := store.AddLibraryPath(ctx, root, "movies")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []contracts.TaskDTO
	for i, name := range []string{"ABC-123-CD1.mp4", "ABC-123-CD2.mp4", "XYZ-555.mp4"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			break
		}
		job, err := first.StartImportScan(ctx, contracts.ImportScan{ImportTaskID: name, Type: "scan.library", LibraryID: lib.ID, Root: root, Files: []string{path}})
		if err != nil || job.Status != contracts.TaskPending {
			t.Fatalf("queue %+v %v", job, err)
		}
		jobs = append(jobs, job)
	}
	a := makeApp()
	defer a.Close()
	a.restoreImportScans()
	wait := func(job contracts.TaskDTO, want string) contracts.TaskDTO {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for time.Now().Before(until) {
			task, ok := a.tasks.Get(job.TaskID)
			if ok && task.FinishedAt != "" && !a.scanGate(job.Type).Load() {
				if task.Status != want {
					t.Fatalf("scan failed: %+v", task)
				}
				return task
			}
			time.Sleep(time.Millisecond * 5)
		}
		t.Fatalf("timeout %s", job.TaskID)
		return contracts.TaskDTO{}
	}
	for _, job := range jobs {
		if task := wait(job, contracts.TaskCompleted); task.Metadata["scanTotal"] != 1 {
			t.Fatalf("unexpected scan scope %+v", task)
		}
	}
	again, err := a.StartImportScan(ctx, contracts.ImportScan{ImportTaskID: "ABC-123-CD1.mp4", Type: "scan.library", LibraryID: lib.ID, Root: root, Files: []string{filepath.Join(root, "ABC-123-CD1.mp4")}})
	if err != nil || again.Status != contracts.TaskCompleted || again.TaskID != jobs[0].TaskID {
		t.Fatalf("replay %+v %v", again, err)
	}
	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil || page.Total != 1 {
		t.Fatalf("movies=%+v %v", page, err)
	}
	files, err := store.ListMovieFiles(ctx, page.Items[0].ID, "ABC-123")
	if err != nil || len(files) != 2 {
		t.Fatalf("files=%+v %v", files, err)
	}
	if p, err := store.GetLibraryPath(ctx, lib.ID); err != nil || !p.FirstLibraryScanPending {
		t.Fatalf("full scan pending cleared: %+v %v", p, err)
	}
	for _, kind := range []string{contracts.TaskTypeScanComics, contracts.TaskTypeScanPhotos} {
		dir := t.TempDir()
		var id string
		if kind == contracts.TaskTypeScanComics {
			p, e := store.AddComicLibraryPath(ctx, dir, "books")
			if e != nil {
				t.Fatal(e)
			}
			id = p.ID
		} else {
			p, e := store.AddPhotoLibraryPath(ctx, dir, "photos")
			if e != nil {
				t.Fatal(e)
			}
			id = p.ID
		}
		for _, name := range []string{"old.cbz", "new.cbz"} {
			path := filepath.Join(dir, name)
			f, e := os.Create(path)
			if e != nil {
				t.Fatal(e)
			}
			z := zip.NewWriter(f)
			w, e := z.Create("001.jpg")
			if e != nil {
				t.Fatal(e)
			}
			if _, e = w.Write([]byte("page")); e != nil {
				t.Fatal(e)
			}
			if e = z.Close(); e != nil {
				t.Fatal(e)
			}
			f.Close()
			job, e := a.StartImportScan(ctx, contracts.ImportScan{ImportTaskID: name, Type: kind, LibraryID: id, Root: dir, Files: []string{path}})
			if e != nil {
				t.Fatal(e)
			}
			task := wait(job, contracts.TaskCompleted)
			if task.Metadata["filesDiscovered"] != 1 || task.Metadata["updated"] != 0 {
				t.Fatalf("old pages touched %+v", task)
			}
		}
	}
	job, err := a.StartImportScan(ctx, contracts.ImportScan{
		ImportTaskID: "partial", Type: "scan.library", LibraryID: lib.ID, Root: root,
		Files: []string{filepath.Join(root, "missing.mp4"), filepath.Join(root, "XYZ-555.mp4")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if task := wait(job, contracts.TaskPartialFailed); task.Metadata["unavailableFiles"] != 1 || task.Metadata["scanImported"] != 1 {
		t.Fatalf("missing file prevented sibling scan: %+v", task)
	}
	if pending, err := store.PendingImportScans(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("unfinished jobs %+v %v", pending, err)
	}
}

func TestImportWatchMatchesOnlyPublishedFile(t *testing.T) {
	a := &App{}
	path := filepath.Join(t.TempDir(), "item.mp4")
	done := a.TrackImportFile("scan.library", path)
	ignore := a.ignoreImportedFile("scan.library")
	if !ignore(path) || ignore(path+".other") {
		t.Fatal("publication scope")
	}
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	done(true)
	if !ignore(path) {
		t.Fatal("late create event not merged")
	}
	if err := os.WriteFile(path, []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if ignore(path) {
		t.Fatal("external edit suppressed")
	}
}
