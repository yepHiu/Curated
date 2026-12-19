package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/comicscanner"
	"curated-backend/internal/contracts"
	"curated-backend/internal/library"
	"curated-backend/internal/photoscanner"
	"curated-backend/internal/scanner"
)

func (a *App) resolveScanPaths(ctx context.Context, paths []string) ([]string, error) {
	if len(paths) == 0 {
		var err error
		paths, err = a.store.ListLibraryPathStrings(ctx)
		if err != nil {
			return nil, err
		}
	}
	return paths, a.store.CheckLegacyPaths(ctx, paths)
}

// StartAutoScanLoop runs periodic library scans until ctx is cancelled. No-op if AutoScanIntervalSeconds <= 0.
func (a *App) StartAutoScanLoop(ctx context.Context) {
	secs := a.cfg.AutoScanIntervalSeconds
	if secs <= 0 {
		return
	}
	interval := time.Duration(secs) * time.Second
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				task, err := a.startLibraryScan(ctx, io.Discard, nil, map[string]any{"trigger": "timer"})
				if err != nil {
					if errors.Is(err, contracts.ErrScanAlreadyRunning) {
						a.logger.Debug("auto scan skipped: scan already in progress")
						continue
					}
					a.logger.Warn("auto scan failed", zap.Error(err))
					continue
				}
				a.logger.Info("auto scan started",
					zap.String("taskId", task.TaskID),
					zap.Int("intervalSeconds", secs),
				)
			}
		}
	}()
}

// StartTaskJanitor runs periodic task cleanup until ctx is cancelled.
// It purges terminal tasks older than 24 hours and enforces the in-memory cap.
func (a *App) StartTaskJanitor(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n := a.tasks.PurgeOldTasks(0) // 0 uses default 24h maxAge
				if n > 0 && a.logger != nil {
					a.logger.Debug("purged old tasks", zap.Int("count", n))
				}
			}
		}
	}()
}

// StartScan starts a library scan, optionally restricted to the given paths.
func (a *App) StartScan(ctx context.Context, paths []string) (contracts.TaskDTO, error) {
	return a.startLibraryScan(ctx, io.Discard, paths, nil)
}

// startLibraryScan starts a library scan task. extraMeta is merged into task metadata (e.g. trigger: fsnotify).
func (a *App) startLibraryScan(ctx context.Context, output io.Writer, paths []string, extraMeta map[string]any) (contracts.TaskDTO, error) {
	if !a.scanning.CompareAndSwap(false, true) {
		return contracts.TaskDTO{}, contracts.ErrScanAlreadyRunning
	}

	release := a.store.ReserveLegacyScan()
	resolved, err := a.resolveScanPaths(ctx, paths)
	if err != nil {
		release()
		a.scanning.Store(false)
		return contracts.TaskDTO{}, err
	}
	paths = resolved

	meta := map[string]any{"paths": paths}
	for k, v := range extraMeta {
		meta[k] = v
	}
	// Legacy scan endpoints currently target the one compatibility library.
	meta["libraryId"] = contracts.LegacyMovieLibraryID
	task := a.tasks.CreateContext(ctx, "scan.library", meta)
	task = a.tasks.Start(task.TaskID, fmt.Sprintf("Scanning %d library path(s)", len(paths)))
	if err := a.store.SaveTask(a.appCtx, task); err != nil {
		release()
		a.scanning.Store(false)
		a.tasks.Fail(task.TaskID, contracts.ErrorCodeScanStart, "failed to persist scan task")
		return contracts.TaskDTO{}, err
	}

	trigger := "requested"
	if extraMeta != nil {
		if v, ok := extraMeta["trigger"]; ok {
			if s, ok := v.(string); ok && s != "" {
				trigger = s
			}
		}
	}
	a.logger.Info("scan.library started",
		zap.String("taskId", task.TaskID),
		zap.String("trigger", trigger),
		zap.Int("pathCount", len(paths)),
		zap.Bool("organizeLibrary", a.OrganizeLibrary()),
	)

	go func() {
		defer func() {
			release()
			a.scanning.Store(false)
			a.tryDrainWatchScanQueue()
		}()
		a.runScan(a.appCtx, output, task.TaskID, paths)
	}()

	return task, nil
}

// runScan 逐视频整理和登记，同番号文件追加并报告任务结果。
func (a *App) runScan(parentCtx context.Context, output io.Writer, taskID string, paths []string) {
	ctx, cancel := context.WithTimeout(parentCtx, time.Duration(a.cfg.Tasks.ScanTimeoutSeconds)*time.Second)
	defer cancel()

	scanStarted := time.Now()
	importedCount := 0
	updatedCount := 0
	skippedCount := 0
	skipReasons := map[string]int{}
	recordSkip := func(reason string) {
		skippedCount++
		skipReasons[reason]++
	}

	const (
		minScanProgressInterval = 250 * time.Millisecond
		scanProgressFileStep    = 50
	)
	var lastProgressEmit time.Time

	summary, err := a.scanner.Scan(ctx, taskID, paths, scanner.Hooks{
		OnProgress: func(processed, total int, message string) {
			now := time.Now()
			shouldEmit := processed == 0 || processed == total ||
				now.Sub(lastProgressEmit) >= minScanProgressInterval ||
				(processed > 0 && processed%scanProgressFileStep == 0)
			if !shouldEmit {
				return
			}
			lastProgressEmit = now

			progress := 100
			if total > 0 {
				progress = int(float64(processed) / float64(total) * 100)
			}

			patch := map[string]any{
				"scanTotal":     total,
				"scanProcessed": processed,
				"scanImported":  importedCount,
				"scanUpdated":   updatedCount,
				"scanSkipped":   skippedCount,
			}
			task := a.tasks.ProgressWithMetadata(taskID, progress, message, patch)
			if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
				a.logger.Error("failed to persist task progress", zap.Error(saveErr), zap.String("taskId", taskID))
			}
			if emitErr := a.emitEvent(output, contracts.EventTaskProgress, contracts.TaskEventDTO{Task: task}); emitErr != nil {
				a.logger.Error("failed to emit task progress", zap.Error(emitErr), zap.String("taskId", taskID))
				return
			}
			if emitErr := a.emitEvent(output, contracts.EventScanProgress, contracts.TaskEventDTO{Task: task}); emitErr != nil {
				a.logger.Error("failed to emit scan progress", zap.Error(emitErr), zap.String("taskId", taskID))
			}
		},
		OnFileDetected: func(result contracts.ScanFileResultDTO) error {
			// Recheck file aliases and the proposed organization folder before
			// recording a scan item or allowing any filesystem change.
			if err := a.store.CheckLegacyPaths(ctx, []string{result.Path, filepath.Join(filepath.Dir(result.Path), result.Number)}); err != nil {
				return err
			}
			// 每个视频单独整理并登记，同目录同番号的文件追加到一部作品。
			if result.Number == "" {
				recordSkip(result.Reason)
				if err := a.store.SaveScanItem(ctx, result); err != nil {
					return err
				}

				if emitErr := a.emitEvent(output, contracts.EventScanFileSkipped, result); emitErr != nil {
					a.logger.Error("failed to emit scan skip event", zap.Error(emitErr), zap.String("taskId", taskID))
				}
				return nil
			}

			if a.OrganizeLibrary() {
				newPath, orgErr := library.OrganizeVideoFile(result.Path, result.Number)
				if orgErr != nil && !errors.Is(orgErr, library.ErrOrganizeConflict) {
					recordSkip("organize_failed")
					result.Status = "skipped"
					result.Reason = "organize_failed: " + orgErr.Error()
					if err := a.store.SaveScanItem(ctx, result); err != nil {
						return err
					}
					if emitErr := a.emitEvent(output, contracts.EventScanFileSkipped, result); emitErr != nil {
						a.logger.Error("failed to emit scan skip event", zap.Error(emitErr), zap.String("taskId", taskID))
					}
					return nil
				}
				if orgErr == nil {
					if !strings.EqualFold(filepath.Clean(result.Path), newPath) {
						a.logger.Info("scan.file.organized", zap.String("taskId", taskID), zap.String("number", result.Number))
					}
					// 已登记文件整理改名时保留稳定 ID 和分片进度。
					if a.subtitles != nil {
						if err := a.subtitles.RelocateAssets(ctx, result.Path, newPath); err != nil {
							a.logger.Warn("subtitle relocation incomplete", zap.String("taskId", taskID), zap.String("number", result.Number))
						}
					}
					if err := a.store.RelocateMovieFile(ctx, result.Path, newPath); err != nil {
						a.logger.Warn("scan.file.relocation_failed", zap.String("taskId", taskID), zap.String("number", result.Number))
						return err
					}
					result.Path = newPath
					result.FileName = filepath.Base(newPath)
				} else {
					// 名称冲突保留源文件原路径并登记，不覆盖另一分片或丢弃文件。
					a.logger.Warn("organize destination occupied; indexing original file", zap.String("taskId", taskID), zap.String("number", result.Number))
				}
			}

			outcome, err := a.store.PersistScanMovie(ctx, result)
			if err != nil {
				a.logger.Error("scan persist movie failed; skipping file",
					zap.Error(err),
					zap.String("taskId", taskID),
					zap.String("number", result.Number),
				)
				recordSkip("persist_failed")
				result.Status = "skipped"
				result.Reason = "persist_failed"
				if saveErr := a.store.SaveScanItem(ctx, result); saveErr != nil {
					a.logger.Error("failed to persist scan skip item after persist error",
						zap.Error(saveErr),
						zap.String("taskId", taskID),
					)
					return nil
				}
				if emitErr := a.emitEvent(output, contracts.EventScanFileSkipped, result); emitErr != nil {
					a.logger.Error("failed to emit scan skip event", zap.Error(emitErr), zap.String("taskId", taskID))
				}
				return nil
			}

			result.MovieID = outcome.MovieID
			result.Status = outcome.Status
			result.Reason = outcome.Reason
			switch result.Status {
			case "imported":
				importedCount++
			case "updated":
				updatedCount++
			default:
				recordSkip(result.Reason)
			}
			if result.Status == "imported" || result.Status == "updated" {
				a.logger.Info("scan.movie.indexed", zap.String("taskId", taskID), zap.String("movieId", result.MovieID),
					zap.String("status", result.Status), zap.String("reason", result.Reason))
			}

			if err := a.store.SaveScanItem(ctx, result); err != nil {
				return err
			}

			if result.Status == "imported" || result.Status == "updated" {
				a.library.UpsertScannedMovie(result)
			}

			switch result.Status {
			case "imported":
				if emitErr := a.emitEvent(output, contracts.EventScanFileImported, result); emitErr != nil {
					a.logger.Error("failed to emit scan import event", zap.Error(emitErr), zap.String("taskId", taskID))
				}
				a.enqueueScrape(parentCtx, output, result, taskID)
			case "updated":
				if emitErr := a.emitEvent(output, contracts.EventScanFileUpdated, result); emitErr != nil {
					a.logger.Error("failed to emit scan update event", zap.Error(emitErr), zap.String("taskId", taskID))
				}
				a.enqueueScrape(parentCtx, output, result, taskID)
			default:
				if emitErr := a.emitEvent(output, contracts.EventScanFileSkipped, result); emitErr != nil {
					a.logger.Error("failed to emit scan skip event", zap.Error(emitErr), zap.String("taskId", taskID))
				}
			}

			return nil
		},
	})
	if err != nil {
		code := contracts.ErrorCodeScanWalk
		if errors.Is(err, context.Canceled) {
			code = contracts.ErrorCodeScanCancelled
		}
		a.logger.Error("scan.library failed",
			zap.Error(err), zap.String("taskId", taskID), zap.String("errorCode", code),
			zap.Int("imported", importedCount), zap.Int("updated", updatedCount),
			zap.Int("skipped", skippedCount), zap.Any("skipReasons", skipReasons),
		)
		task := a.tasks.Fail(taskID, code, err.Error())
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist failed task", zap.Error(saveErr), zap.String("taskId", taskID))
		}
		_ = a.emitEvent(output, contracts.EventTaskFailed, contracts.TaskEventDTO{Task: task})
		return
	}

	summary.Results = nil
	summary.FilesImported = importedCount
	summary.FilesUpdated = updatedCount
	summary.FilesSkipped = skippedCount

	taskMessage := fmt.Sprintf(
		"Scan finished: %d discovered, %d imported, %d updated, %d skipped",
		summary.FilesDiscovered,
		summary.FilesImported,
		summary.FilesUpdated,
		summary.FilesSkipped,
	)
	task := a.tasks.Complete(taskID, taskMessage)
	if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
		a.logger.Error("failed to persist completed task", zap.Error(saveErr), zap.String("taskId", taskID))
	}
	a.logger.Info("scan.library completed",
		zap.String("taskId", taskID),
		zap.Int64("duration_ms", time.Since(scanStarted).Milliseconds()),
		zap.Int("filesDiscovered", summary.FilesDiscovered),
		zap.Int("imported", importedCount),
		zap.Int("updated", updatedCount),
		zap.Int("skipped", skippedCount),
		zap.Any("skipReasons", skipReasons),
	)

	if err := a.emitEvent(output, contracts.EventTaskCompleted, contracts.TaskEventDTO{Task: task}); err != nil {
		a.logger.Error("failed to emit task completion", zap.Error(err), zap.String("taskId", taskID))
		return
	}

	if err := a.emitEvent(output, contracts.EventScanCompleted, struct {
		Task    contracts.TaskDTO        `json:"task"`
		Summary contracts.ScanSummaryDTO `json:"summary"`
	}{
		Task:    task,
		Summary: summary,
	}); err != nil {
		a.logger.Error("failed to emit scan completion", zap.Error(err), zap.String("taskId", taskID))
	}

	if clearErr := a.store.ClearFirstLibraryScanPendingAfterScan(ctx, paths); clearErr != nil {
		a.logger.Warn("failed to clear first_library_scan_pending", zap.Error(clearErr), zap.String("taskId", taskID))
	}
}

// StartComicScan starts an async comic library scan task through the App-owned task manager.
func (a *App) StartComicScan(ctx context.Context, paths []contracts.ComicLibraryPathDTO) (contracts.TaskDTO, error) {
	return a.startComicScan(ctx, paths, nil)
}

func (a *App) startComicScan(ctx context.Context, paths []contracts.ComicLibraryPathDTO, extraMeta map[string]any) (contracts.TaskDTO, error) {
	if a.tasks == nil {
		return contracts.TaskDTO{}, errors.New("comic scan task manager is not available")
	}
	if a.store == nil {
		return contracts.TaskDTO{}, errors.New("comic scan store is not available")
	}
	if !a.comicScanning.CompareAndSwap(false, true) {
		return contracts.TaskDTO{}, contracts.ErrScanAlreadyRunning
	}
	meta := map[string]any{
		"libraryPathCount": len(paths),
	}
	for k, v := range extraMeta {
		meta[k] = v
	}
	task := a.tasks.CreateContext(ctx, contracts.TaskTypeScanComics, meta)
	task = a.tasks.Start(task.TaskID, "Scanning comics")
	a.saveTaskSnapshot(ctx, task)

	scanPaths := append([]contracts.ComicLibraryPathDTO(nil), paths...)
	go func() {
		defer func() {
			a.comicScanning.Store(false)
			a.tryDrainComicWatchScanQueue()
		}()
		a.runComicScanTask(a.appCtx, task.TaskID, scanPaths)
	}()

	return task, nil
}

func (a *App) runComicScanTask(ctx context.Context, taskID string, paths []contracts.ComicLibraryPathDTO) {
	if ctx == nil {
		ctx = context.Background()
	}
	summary, err := comicscanner.NewService(a.store).Scan(ctx, paths)
	if err != nil {
		task := a.tasks.Fail(taskID, contracts.ErrorCodeComicArchiveReadFailed, err.Error())
		a.saveTaskSnapshot(ctx, task)
		return
	}
	metadata := comicScanSummaryMetadata(summary)
	if len(summary.Errors) > 0 {
		task := a.tasks.PartialFail(taskID, contracts.ErrorCodeComicArchiveReadFailed, "comic scan completed with errors", metadata)
		a.saveTaskSnapshot(ctx, task)
		return
	}
	task := a.tasks.ProgressWithMetadata(taskID, 100, "Comic scan complete", metadata)
	task = a.tasks.Complete(taskID, "Comic scan complete")
	a.saveTaskSnapshot(ctx, task)
}

func (a *App) saveTaskSnapshot(ctx context.Context, task contracts.TaskDTO) {
	if a == nil || a.store == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.store.SaveTask(ctx, task); err != nil && a.logger != nil {
		a.logger.Warn("save task snapshot failed", zap.Error(err), zap.String("taskId", task.TaskID))
	}
}

func comicScanSummaryMetadata(summary comicscanner.Summary) map[string]any {
	errorItems := make([]map[string]any, 0, len(summary.Errors))
	for _, item := range summary.Errors {
		errorItems = append(errorItems, map[string]any{
			"path":      item.Path,
			"errorCode": item.ErrorCode,
			"message":   item.Message,
		})
	}
	return map[string]any{
		"filesDiscovered": summary.FilesDiscovered,
		"imported":        summary.Imported,
		"updated":         summary.Updated,
		"skipped":         summary.Skipped,
		"errorItems":      errorItems,
	}
}

// StartPhotoScan starts an async photo library scan task through the App-owned task manager.
func (a *App) StartPhotoScan(ctx context.Context, paths []contracts.PhotoLibraryPathDTO) (contracts.TaskDTO, error) {
	return a.startPhotoScan(ctx, paths, nil)
}

func (a *App) startPhotoScan(ctx context.Context, paths []contracts.PhotoLibraryPathDTO, extraMeta map[string]any) (contracts.TaskDTO, error) {
	if a.tasks == nil {
		return contracts.TaskDTO{}, errors.New("photo scan task manager is not available")
	}
	if a.store == nil {
		return contracts.TaskDTO{}, errors.New("photo scan store is not available")
	}
	if !a.photoScanning.CompareAndSwap(false, true) {
		return contracts.TaskDTO{}, contracts.ErrScanAlreadyRunning
	}
	meta := map[string]any{
		"libraryPathCount": len(paths),
	}
	for k, v := range extraMeta {
		meta[k] = v
	}
	task := a.tasks.CreateContext(ctx, contracts.TaskTypeScanPhotos, meta)
	task = a.tasks.Start(task.TaskID, "Scanning photo books")
	a.saveTaskSnapshot(ctx, task)

	scanPaths := append([]contracts.PhotoLibraryPathDTO(nil), paths...)
	go func() {
		defer func() {
			a.photoScanning.Store(false)
			a.tryDrainPhotoWatchScanQueue()
		}()
		a.runPhotoScanTask(a.appCtx, task.TaskID, scanPaths)
	}()

	return task, nil
}

func (a *App) runPhotoScanTask(ctx context.Context, taskID string, paths []contracts.PhotoLibraryPathDTO) {
	if ctx == nil {
		ctx = context.Background()
	}
	summary, err := photoscanner.NewService(a.store).Scan(ctx, paths)
	if err != nil {
		task := a.tasks.Fail(taskID, contracts.ErrorCodePhotoArchiveReadFailed, err.Error())
		a.saveTaskSnapshot(ctx, task)
		return
	}
	metadata := photoScanSummaryMetadata(summary)
	if len(summary.Errors) > 0 {
		task := a.tasks.PartialFail(taskID, contracts.ErrorCodePhotoArchiveReadFailed, "photo scan completed with errors", metadata)
		a.saveTaskSnapshot(ctx, task)
		return
	}
	task := a.tasks.ProgressWithMetadata(taskID, 100, "Photo scan complete", metadata)
	task = a.tasks.Complete(taskID, "Photo scan complete")
	a.saveTaskSnapshot(ctx, task)
}

func photoScanSummaryMetadata(summary photoscanner.Summary) map[string]any {
	errorItems := make([]map[string]any, 0, len(summary.Errors))
	for _, item := range summary.Errors {
		errorItems = append(errorItems, map[string]any{
			"path":      item.Path,
			"errorCode": item.ErrorCode,
			"message":   item.Message,
		})
	}
	return map[string]any{
		"filesDiscovered": summary.FilesDiscovered,
		"imported":        summary.Imported,
		"updated":         summary.Updated,
		"skipped":         summary.Skipped,
		"errorItems":      errorItems,
	}
}
