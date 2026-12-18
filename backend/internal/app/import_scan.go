package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

type importScanQueue struct {
	mu      sync.Mutex
	stopped bool
	workers sync.WaitGroup
	pending map[string][]storage.PendingImportScan
}

func (a *App) scanGate(kind string) *atomic.Bool {
	switch kind {
	case contracts.TaskTypeScanComics:
		return &a.comicScanning
	case contracts.TaskTypeScanPhotos:
		return &a.photoScanning
	default:
		return &a.scanning
	}
}

func (a *App) restoreImportScans() {
	jobs, err := a.store.PendingImportScans(a.appCtx)
	if err != nil {
		a.logger.Error("load pending import scans", zap.Error(err))
		return
	}
	for _, job := range jobs {
		a.scheduleImportScan(job)
	}
}

func (a *App) StartImportScan(ctx context.Context, batch contracts.ImportScan) (contracts.TaskDTO, error) {
	if len(batch.Files) == 0 || batch.ImportTaskID == "" {
		return contracts.TaskDTO{}, errors.New("empty import scan")
	}
	task := contracts.TaskDTO{TaskID: batch.Type + "-" + batch.ImportTaskID, Type: batch.Type, Status: contracts.TaskPending, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	inserted, err := a.store.QueueImportScan(ctx, task, batch)
	if err != nil {
		return contracts.TaskDTO{}, err
	}
	if !inserted {
		return a.store.ScanTask(ctx, task.TaskID)
	}
	return a.scheduleImportScan(storage.PendingImportScan{Task: task, Batch: batch}), nil
}

func (a *App) scheduleImportScan(job storage.PendingImportScan) contracts.TaskDTO {
	job.Task.Metadata = map[string]any{"trigger": "import", "importTaskId": job.Batch.ImportTaskID, "libraryPathId": job.Batch.LibraryID, "libraryPathCount": 1, "fileCount": len(job.Batch.Files)}
	a.tasks.Restore(job.Task)
	q := &a.importQueue
	kind := job.Task.Type
	q.mu.Lock()
	if q.pending == nil {
		q.pending = make(map[string][]storage.PendingImportScan)
	}
	q.pending[kind] = append(q.pending[kind], job)
	q.mu.Unlock()
	a.drainImportScans(kind)
	return job.Task
}

// Manual scans keep the existing busy response. Imports get priority over
// debounced watch work when the current scan releases its per-library gate.
func (a *App) releaseScan(kind string) {
	a.scanGate(kind).Store(false)
	if a.drainImportScans(kind) {
		return
	}
	switch kind {
	case contracts.TaskTypeScanComics:
		a.tryDrainComicWatchScanQueue()
	case contracts.TaskTypeScanPhotos:
		a.tryDrainPhotoWatchScanQueue()
	default:
		a.tryDrainWatchScanQueue()
	}
}
func (a *App) drainImportScans(kind string) bool {
	q := &a.importQueue
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		// Also suppress a new watch scan when releasing the last active scan.
		return true
	}
	jobs := q.pending[kind]
	if len(jobs) == 0 || a.appCtx.Err() != nil || !a.scanGate(kind).CompareAndSwap(false, true) {
		return false
	}
	job := jobs[0]
	jobs[0] = storage.PendingImportScan{}
	q.pending[kind] = jobs[1:]
	q.workers.Go(func() {
		defer a.releaseScan(kind)
		a.runImportScan(job)
	})
	return true
}

func (a *App) runImportScan(job storage.PendingImportScan) {
	ctx := a.appCtx
	b := job.Batch
	id := job.Task.TaskID
	a.saveTaskSnapshot(ctx, a.tasks.Start(id, "Scanning imported files"))
	// Revalidate the library binding after waiting in the queue or restarting.
	var root string
	switch b.Type {
	case "scan.library":
		p, err := a.store.GetLibraryPath(ctx, b.LibraryID)
		if err == nil {
			root = p.Path
		}
	case contracts.TaskTypeScanComics:
		p, err := a.store.GetComicLibraryPath(ctx, b.LibraryID)
		if err == nil {
			root = p.Path
		}
	case contracts.TaskTypeScanPhotos:
		p, err := a.store.GetPhotoLibraryPath(ctx, b.LibraryID)
		if err == nil {
			root = p.Path
		}
	}
	fail := func() {
		a.saveTaskSnapshot(ctx, a.tasks.Fail(id, contracts.ErrorCodeScanWalk, "import target or published file unavailable"))
	}
	if root == "" || filepath.Clean(root) != filepath.Clean(b.Root) || len(b.Files) == 0 || job.Task.Type != b.Type {
		fail()
		return
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		fail()
		return
	}
	defer dir.Close()
	var movies []string
	var comics []contracts.ComicLibraryPathDTO
	var photos []contracts.PhotoLibraryPathDTO
	missing := 0
	for _, path := range b.Files {
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) {
			fail()
			return
		}
		info, err := dir.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			missing++
			continue
		}
		switch b.Type {
		case "scan.library":
			movies = append(movies, path)
		case contracts.TaskTypeScanComics:
			comics = append(comics, contracts.ComicLibraryPathDTO{ID: b.LibraryID, Path: path})
		case contracts.TaskTypeScanPhotos:
			photos = append(photos, contracts.PhotoLibraryPathDTO{ID: b.LibraryID, Path: path})
		}
	}
	if missing == len(b.Files) {
		fail()
		return
	}
	if missing > 0 {
		a.tasks.ProgressWithMetadata(id, 0, "Scanning available files", map[string]any{"unavailableFiles": missing})
	}
	switch b.Type {
	case "scan.library":
		a.runScan(ctx, io.Discard, id, movies)
	case contracts.TaskTypeScanComics:
		a.runComicScanTask(ctx, id, comics)
	case contracts.TaskTypeScanPhotos:
		a.runPhotoScanTask(ctx, id, photos)
	}
}

// A file can disappear while an import waits behind a full scan. Report this
// without dropping the rest of the batch or indexing a guessed replacement.
func (a *App) finishScan(id, message string) contracts.TaskDTO {
	task, _ := a.tasks.Get(id)
	if missing, _ := task.Metadata["unavailableFiles"].(int); missing > 0 {
		return a.tasks.PartialFail(id, contracts.ErrorCodeScanWalk, "Some imported files are no longer available", nil)
	}
	return a.tasks.Complete(id, message)
}
