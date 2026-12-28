package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/assets"
	"curated-backend/internal/contracts"
	"curated-backend/internal/library"
	"curated-backend/internal/logging"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

// enqueueScrape runs runScrape in a goroutine bounded by scrapeSem (config scraper.maxConcurrent).
func (a *App) enqueueScrape(parentCtx context.Context, output io.Writer, result contracts.ScanFileResultDTO, parentScanTaskID string) {
	a.scrapeWg.Add(1)
	go func(r contracts.ScanFileResultDTO, parent string) {
		defer a.scrapeWg.Done()
		if err := a.acquireScrapeSlot(parentCtx); err != nil {
			a.logger.Info("scan scrape cancelled before start", zap.String("parentScanTaskId", parent),
				zap.String("movieId", r.MovieID),
				zap.Error(err),
			)
			return
		}
		defer a.releaseScrapeSlot()
		a.ensureMovieFilesMediaMetadata(parentCtx, r.MovieID)
		// 先复用愿望资料，命中后不再重复请求整个刮削链。
		if a.reuseWishlistForMovie(parentCtx, r.MovieID) {
			a.logger.Info("scrape.wishlist.reused", zap.String("parentScanTaskId", parent), zap.String("movieId", r.MovieID))
			return
		}
		a.runScrape(parentCtx, output, r, parent)
	}(result, parentScanTaskID)
}

// beginMovieScrapeTask creates and persists the scrape.movie task and emits task started.
func (a *App) beginMovieScrapeTask(ctx context.Context, output io.Writer, result contracts.ScanFileResultDTO, parentScanTaskID string) contracts.TaskDTO {
	md := map[string]any{
		"movieId": result.MovieID,
		"number":  result.Number,
		"path":    result.Path,
	}
	if parentScanTaskID != "" {
		md["parentScanTaskId"] = parentScanTaskID
		// A fast child can finish before the scan publishes its own terminal event.
		if parent, ok := a.tasks.Get(parentScanTaskID); ok && parent.Metadata["trigger"] == "fsnotify" {
			md["parentScanTrigger"] = "fsnotify"
		}
	}
	task := a.tasks.CreateContext(ctx, "scrape.movie", md)
	task = a.tasks.Start(task.TaskID, fmt.Sprintf("Scraping metadata for %s", result.Number))
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist scraper task", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	if err := a.store.StartMovieMetadataScrapeAttempt(ctx, result.MovieID, task.TaskID, time.Now()); err != nil {
		a.logger.Error("failed to persist metadata scrape attempt", zap.Error(err), zap.String("taskId", task.TaskID), zap.String("movieId", result.MovieID))
	}
	if err := a.emitEvent(output, contracts.EventTaskStarted, contracts.TaskEventDTO{Task: task}); err != nil {
		a.logger.Error("failed to emit scraper task start", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	return task
}

func (a *App) finishMovieMetadataScrapeAttempt(parentCtx context.Context, result contracts.ScanFileResultDTO, task contracts.TaskDTO) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), 5*time.Second)
	defer cancel()
	status := "completed"
	if task.Status != contracts.TaskCompleted {
		status = "failed"
	}
	err := a.store.FinishMovieMetadataScrapeAttempt(ctx, storage.MovieMetadataScrapeAttempt{
		MovieID:       result.MovieID,
		TaskID:        task.TaskID,
		Status:        status,
		ErrorCode:     task.ErrorCode,
		ErrorCategory: task.ErrorCategory,
		ErrorMessage:  task.ErrorMessage,
		Provider:      task.Provider,
	}, time.Now())
	if err != nil {
		a.logger.Error("failed to finish metadata scrape attempt", zap.Error(err), zap.String("taskId", task.TaskID), zap.String("movieId", result.MovieID))
	}
}

// runMovieScrapeBody runs scraper, persists metadata, NFO/assets hooks; ctx must be the scrape timeout context.
func (a *App) runMovieScrapeBody(ctx context.Context, parentCtx context.Context, output io.Writer, task contracts.TaskDTO, result contracts.ScanFileResultDTO) {
	scrapeStarted := time.Now()
	a.ensureMovieFilesMediaMetadata(ctx, result.MovieID)
	scrapeOpts := a.movieScrapeOptionsForRun()
	metadata, err := a.scraper.Scrape(ctx, result.MovieID, result.Number, scrapeOpts)
	if err != nil {
		code := contracts.ErrorCodeScraperRun
		category := classifyNetworkError(err)
		a.logger.Warn("scrape.movie.failed", zap.String("taskId", task.TaskID), zap.String("movieId", result.MovieID),
			zap.String("stage", "fetch"), zap.String("errorCategory", category))
		task = a.tasks.Fail(task.TaskID, code, err.Error())
		task.ErrorCategory = category
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist failed scraper task", zap.Error(saveErr), zap.String("taskId", task.TaskID))
		}
		a.finishMovieMetadataScrapeAttempt(parentCtx, result, task)
		_ = a.emitEvent(output, contracts.EventTaskFailed, contracts.TaskEventDTO{Task: task})
		_ = a.emitEvent(output, contracts.EventScraperFailed, struct {
			Task    contracts.TaskDTO `json:"task"`
			MovieID string            `json:"movieId"`
			Number  string            `json:"number"`
			Error   string            `json:"error"`
		}{
			Task:    task,
			MovieID: result.MovieID,
			Number:  result.Number,
			Error:   err.Error(),
		})
		return
	}

	task = a.tasks.Progress(task.TaskID, 80, "Persisting scraped metadata")
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist scraper progress", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	if err := a.emitEvent(output, contracts.EventTaskProgress, contracts.TaskEventDTO{Task: task}); err != nil {
		a.logger.Error("failed to emit scraper progress", zap.Error(err), zap.String("taskId", task.TaskID))
	}

	triggerKind := "scrape"
	batchID := ""
	if parent, ok := task.Metadata["parentScanTaskId"].(string); ok && strings.TrimSpace(parent) != "" {
		triggerKind = "scan"
		batchID = "scan-" + strings.TrimSpace(parent)
	} else if task.TaskID != "" {
		batchID = "task-" + strings.TrimSpace(task.TaskID)
	}
	if err := a.store.SaveMovieMetadataWithBatch(ctx, storage.MetadataSaveOptions{
		BatchID:     batchID,
		TriggerKind: triggerKind,
		TaskID:      task.TaskID,
	}, metadata); err != nil {
		a.logger.Warn("scrape.movie.failed", zap.String("taskId", task.TaskID), zap.String("movieId", result.MovieID), zap.String("stage", "save_metadata"))
		task = a.tasks.Fail(task.TaskID, contracts.ErrorCodeScraperRun, err.Error())
		task.ErrorCategory = classifyNetworkError(err)
		task.Provider = strings.TrimSpace(metadata.Provider)
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist scraper failure", zap.Error(saveErr), zap.String("taskId", task.TaskID))
		}
		a.finishMovieMetadataScrapeAttempt(parentCtx, result, task)
		_ = a.emitEvent(output, contracts.EventTaskFailed, contracts.TaskEventDTO{Task: task})
		_ = a.emitEvent(output, contracts.EventScraperFailed, struct {
			Task    contracts.TaskDTO `json:"task"`
			MovieID string            `json:"movieId"`
			Number  string            `json:"number"`
			Error   string            `json:"error"`
		}{
			Task:    task,
			MovieID: result.MovieID,
			Number:  result.Number,
			Error:   err.Error(),
		})
		return
	}

	a.library.ApplyScrapedMetadata(metadata)
	a.enqueueAutoActorProfileScrapes(ctx, metadata.Actors, "auto.movie-metadata", false)

	task = a.tasks.Complete(task.TaskID, fmt.Sprintf("Metadata saved for %s", result.Number))
	task.Provider = strings.TrimSpace(metadata.Provider)
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist completed scraper task", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	a.finishMovieMetadataScrapeAttempt(parentCtx, result, task)
	a.logger.Info("scrape.movie completed",
		zap.String("taskId", task.TaskID),
		zap.String("movieId", result.MovieID),
		zap.Int("actorCount", len(metadata.Actors)), zap.Int("tagCount", len(metadata.Tags)),
		zap.String("provider", task.Provider),
		zap.Int64("duration_ms", time.Since(scrapeStarted).Milliseconds()),
	)
	if err := a.emitEvent(output, contracts.EventTaskCompleted, contracts.TaskEventDTO{Task: task}); err != nil {
		a.logger.Error("failed to emit scraper completion", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	if err := a.emitEvent(output, contracts.EventScraperMetadataSaved, struct {
		Task     contracts.TaskDTO `json:"task"`
		MovieID  string            `json:"movieId"`
		Number   string            `json:"number"`
		Title    string            `json:"title"`
		Provider string            `json:"provider"`
	}{
		Task:     task,
		MovieID:  metadata.MovieID,
		Number:   metadata.Number,
		Title:    metadata.Title,
		Provider: metadata.Provider,
	}); err != nil {
		a.logger.Error("failed to emit metadata saved event", zap.Error(err), zap.String("taskId", task.TaskID))
	}

	if a.OrganizeLibrary() {
		nfoDir := filepath.Dir(result.Path)
		if err := library.WriteMovieNFO(nfoDir, metadata); err != nil {
			a.logger.Warn("failed to write movie.nfo", zap.Error(err), zap.String("taskId", task.TaskID), zap.String("dir", nfoDir))
		}
	}

	assetDest := filepath.Join(a.cfg.CacheDir, metadata.MovieID)
	if a.OrganizeLibrary() {
		assetDest = filepath.Dir(result.Path)
	}
	a.scrapeWg.Go(func() { a.runAssetDownload(parentCtx, output, metadata, assetDest, task.TaskID) })
}

func (a *App) runScrape(parentCtx context.Context, output io.Writer, result contracts.ScanFileResultDTO, parentScanTaskID string) {
	ctx, cancel := context.WithTimeout(parentCtx, time.Duration(a.cfg.Scraper.TaskTimeoutSeconds)*time.Second)
	defer cancel()
	task := a.beginMovieScrapeTask(ctx, output, result, parentScanTaskID)
	a.runMovieScrapeBody(ctx, parentCtx, output, task, result)
}

func scanFileResultFromMovieDetail(detail contracts.MovieDetailDTO) (contracts.ScanFileResultDTO, error) {
	if strings.TrimSpace(detail.Code) == "" {
		return contracts.ScanFileResultDTO{}, contracts.ErrScrapeMovieNoCode
	}
	if strings.TrimSpace(detail.Location) == "" {
		return contracts.ScanFileResultDTO{}, contracts.ErrScrapeMovieNoLocation
	}
	return contracts.ScanFileResultDTO{
		Path:     detail.Location,
		FileName: filepath.Base(detail.Location),
		Number:   detail.Code,
		MovieID:  detail.ID,
		Status:   "updated",
	}, nil
}

// startAsyncMovieMetadataScrape enqueues runMovieScrapeBody in a goroutine (same pipeline as scan-triggered scrape).
func (a *App) startAsyncMovieMetadataScrape(ctx context.Context, detail contracts.MovieDetailDTO) (contracts.TaskDTO, error) {
	result, err := scanFileResultFromMovieDetail(detail)
	if err != nil {
		return contracts.TaskDTO{}, err
	}
	if existingID, ok := a.lookupMovieScrape(result.MovieID); ok {
		if existing, found := a.tasks.Get(existingID); found {
			logging.ForRequest(ctx, a.logger).Info("scrape.movie.reused_task", zap.String("taskId", existingID), zap.String("movieId", result.MovieID))
			return existing, nil
		}
	}
	task := a.beginMovieScrapeTask(ctx, io.Discard, result, "")
	if existingID, claimed := a.claimMovieScrape(result.MovieID, task.TaskID); !claimed {
		a.persistFailedScrapeTask(task.TaskID, "duplicate movie scrape skipped")
		if existing, found := a.tasks.Get(existingID); found {
			logging.ForRequest(ctx, a.logger).Info("scrape.movie.reused_task", zap.String("taskId", existingID), zap.String("movieId", result.MovieID))
			return existing, nil
		}
		return task, nil
	}
	a.scrapeWg.Add(1)
	go func() {
		defer a.scrapeWg.Done()
		defer a.finishMovieScrape(result.MovieID, task.TaskID)
		scrapeCtx, cancel := context.WithTimeout(a.appCtx, time.Duration(a.cfg.Scraper.TaskTimeoutSeconds)*time.Second)
		defer cancel()
		if err := a.acquireScrapeSlot(scrapeCtx); err != nil {
			failed := a.persistFailedScrapeTask(task.TaskID, err.Error())
			a.finishMovieMetadataScrapeAttempt(a.appCtx, result, failed)
			return
		}
		defer a.releaseScrapeSlot()
		a.runMovieScrapeBody(scrapeCtx, a.appCtx, io.Discard, task, result)
	}()
	return task, nil
}

// StartMovieMetadataRefresh enqueues a single-movie rescrape (same pipeline as scan-triggered scrape).
// It returns the scrape task immediately; work continues in a background goroutine.
func (a *App) StartMovieMetadataRefresh(ctx context.Context, movieID string) (contracts.TaskDTO, error) {
	detail, err := a.store.GetMovieDetail(ctx, movieID)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.TaskDTO{}, contracts.ErrScrapeMovieNotFound
	}
	if err != nil {
		return contracts.TaskDTO{}, err
	}
	return a.startAsyncMovieMetadataScrape(ctx, detail)
}

// runActorScrapeBody preserves existing fields during automatic backfill and refreshes them on manual requests.
func (a *App) runActorScrapeBody(ctx context.Context, task contracts.TaskDTO, actorName string, automatic bool) {
	actorScrapeStarted := time.Now()
	profile, err := a.scraper.ScrapeActor(ctx, actorName)
	if err != nil {
		task = a.tasks.Fail(task.TaskID, contracts.ErrorCodeScraperRun, err.Error())
		task.ErrorCategory = classifyNetworkError(err)
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist failed actor scrape task", zap.Error(saveErr), zap.String("taskId", task.TaskID))
		}
		return
	}

	task = a.tasks.Progress(task.TaskID, 80, "Saving actor profile")
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist actor scrape progress", zap.Error(err), zap.String("taskId", task.TaskID))
	}

	saved := true
	if automatic {
		saved, err = a.store.FillMissingActorProfile(ctx, profile)
	} else {
		err = a.store.UpdateActorProfile(ctx, profile)
	}
	if err != nil {
		task = a.tasks.Fail(task.TaskID, contracts.ErrorCodeScraperRun, err.Error())
		task.ErrorCategory = classifyNetworkError(err)
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist failed actor scrape task", zap.Error(saveErr), zap.String("taskId", task.TaskID))
		}
		return
	}
	if avatarURL := strings.TrimSpace(profile.AvatarURL); saved && avatarURL != "" {
		// Drain the cache write before the store closes, independently of the provider slot.
		a.scrapeWg.Go(func() { a.downloadActorAvatar(actorName, avatarURL, profile.Homepage) })
	}

	task = a.tasks.Complete(task.TaskID, fmt.Sprintf("Actor profile saved: %s", actorName))
	task.Provider = strings.TrimSpace(profile.Provider)
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist completed actor scrape task", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	a.logger.Info("scrape.actor completed",
		zap.String("taskId", task.TaskID),
		zap.String("actorName", actorName),
		zap.Int64("duration_ms", time.Since(actorScrapeStarted).Milliseconds()),
	)
}

// normalizeActorScrapePendingKey matches the normalized_name used by the sweep query.
func normalizeActorScrapePendingKey(actorName string) string {
	return storage.NormalizeActorIdentity(actorName)
}

// claimAutoActorProfileScrape reserves an actor for one automatic task at a time.
func (a *App) claimAutoActorProfileScrape(actorName string, respectCooldown bool) bool {
	key := normalizeActorScrapePendingKey(actorName)
	if key == "" {
		return false
	}
	a.autoActorProfileScrapePendingMu.Lock()
	defer a.autoActorProfileScrapePendingMu.Unlock()
	if a.autoActorProfileScrapePending == nil {
		a.autoActorProfileScrapePending = make(map[string]struct{})
	}
	if _, exists := a.autoActorProfileScrapePending[key]; exists {
		return false
	}
	if a.autoActorProfileScrapeAttempted == nil {
		a.autoActorProfileScrapeAttempted = make(map[string]time.Time)
	}
	if respectCooldown {
		if at, ok := a.autoActorProfileScrapeAttempted[key]; ok && time.Since(at) < autoActorProfileScrapeCooldown {
			return false
		}
	}
	a.autoActorProfileScrapePending[key] = struct{}{}
	return true
}

// releaseAutoActorProfileScrape starts the cooldown only if a provider lookup took place.
func (a *App) releaseAutoActorProfileScrape(actorName string, attempted bool) {
	key := normalizeActorScrapePendingKey(actorName)
	if key == "" {
		return
	}
	a.autoActorProfileScrapePendingMu.Lock()
	delete(a.autoActorProfileScrapePending, key)
	if attempted {
		a.autoActorProfileScrapeAttempted[key] = time.Now()
	}
	a.autoActorProfileScrapePendingMu.Unlock()
}

func (a *App) createActorProfileScrapeTask(ctx context.Context, actorName string, metadata map[string]any) (contracts.TaskDTO, error) {
	task := a.tasks.CreateContext(ctx, "scrape.actor", metadata)
	task = a.tasks.Start(task.TaskID, fmt.Sprintf("Scraping actor profile: %s", actorName))
	if err := a.store.SaveTask(ctx, task); err != nil {
		return contracts.TaskDTO{}, err
	}
	return task, nil
}

// enqueueActorProfileScrapeTask shares the global concurrency limit with movie scrapes.
func (a *App) enqueueActorProfileScrapeTask(task contracts.TaskDTO, actorName string, automatic bool) {
	a.scrapeWg.Add(1)
	go func(t contracts.TaskDTO, name string) {
		// Allow automatic batches to wait for a slot without consuming the provider timeout.
		defer a.scrapeWg.Done()
		timeout := time.Duration(a.cfg.Scraper.TaskTimeoutSeconds) * time.Second
		scrapeCtx := a.appCtx
		attempted := false
		if automatic {
			// Read attempted at exit so cancellation leaves the actor eligible on re-enable.
			defer func() { a.releaseAutoActorProfileScrape(name, attempted) }()
		} else {
			var cancel context.CancelFunc
			scrapeCtx, cancel = context.WithTimeout(scrapeCtx, timeout)
			defer cancel()
		}
		if err := a.acquireScrapeSlot(scrapeCtx); err != nil {
			a.persistFailedScrapeTask(t.TaskID, err.Error())
			return
		}
		defer a.releaseScrapeSlot()
		if automatic {
			if !a.AutoActorProfileScrape() {
				t = a.tasks.Cancel(t.TaskID, "Automatic actor scraping disabled")
				if err := a.store.SaveTask(scrapeCtx, t); err != nil {
					a.logger.Warn("failed to persist cancelled actor scrape", zap.Error(err), zap.String("taskId", t.TaskID))
				}
				return
			}
			var cancel context.CancelFunc
			scrapeCtx, cancel = context.WithTimeout(scrapeCtx, timeout)
			defer cancel()
		}
		attempted = true
		a.runActorScrapeBody(scrapeCtx, t, name, automatic)
	}(task, actorName)
}

// enqueueAutoActorProfileScrapes resolves aliases before deduplicating the missing-avatar candidates.
func (a *App) enqueueAutoActorProfileScrapes(ctx context.Context, actorNames []string, trigger string, respectCooldown bool) {
	if !a.AutoActorProfileScrape() {
		return
	}
	trigger = strings.TrimSpace(trigger)
	if trigger == "" {
		trigger = "auto.movie-metadata"
	}
	seen := make(map[string]struct{}, len(actorNames))
	for _, rawName := range actorNames {
		name, err := a.store.ActorNeedingProfileScrape(ctx, rawName)
		if err != nil {
			a.logger.Warn("failed to check actor scrape eligibility", zap.Error(err), zap.String("actorName", rawName))
			continue
		}
		key := normalizeActorScrapePendingKey(name)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		if !a.claimAutoActorProfileScrape(name, respectCooldown) {
			continue
		}

		task, err := a.createActorProfileScrapeTask(ctx, name, map[string]any{
			"actorName": name,
			"trigger":   trigger,
		})
		if err != nil {
			a.releaseAutoActorProfileScrape(name, false)
			a.logger.Warn("failed to enqueue auto actor profile scrape", zap.Error(err), zap.String("actorName", name))
			continue
		}
		a.enqueueActorProfileScrapeTask(task, name, true)
	}
}

// StartActorProfileScrape resolves aliases and enqueues Metatube lookup for the canonical actor.
func (a *App) StartActorProfileScrape(ctx context.Context, actorName string) (contracts.TaskDTO, error) {
	actorName = strings.TrimSpace(actorName)
	if actorName == "" {
		return contracts.TaskDTO{}, fmt.Errorf("actor name is required")
	}
	canonicalName, err := a.store.ResolveActorCanonicalName(ctx, actorName)
	if err != nil {
		if errors.Is(err, contracts.ErrActorNotFound) {
			return contracts.TaskDTO{}, contracts.ErrActorNotFound
		}
		return contracts.TaskDTO{}, err
	}
	actorName = canonicalName

	task, err := a.createActorProfileScrapeTask(ctx, actorName, map[string]any{"actorName": actorName})
	if err != nil {
		return contracts.TaskDTO{}, err
	}
	a.enqueueActorProfileScrapeTask(task, actorName, false)
	return task, nil
}

// matchConfiguredLibraryPath returns the canonical configured path if req matches a library path (case-fold on Windows).
func matchConfiguredLibraryPath(req string, configured []contracts.LibraryPathDTO) (canonical string, ok bool) {
	reqClean := filepath.Clean(strings.TrimSpace(req))
	if reqClean == "." || reqClean == "" {
		return "", false
	}
	for _, c := range configured {
		cp := filepath.Clean(strings.TrimSpace(c.Path))
		if cp == "" || cp == "." {
			continue
		}
		if strings.EqualFold(reqClean, cp) {
			return cp, true
		}
	}
	return "", false
}

// StartMetadataRefreshForLibraryPaths queues metadata rescrape for all indexed movies under the given paths.
// Each requested path must match a configured library root; non-matching paths are listed in invalidPaths.
func (a *App) StartMetadataRefreshForLibraryPaths(ctx context.Context, requestedPaths []string) (contracts.MetadataRefreshQueuedDTO, error) {
	out := contracts.MetadataRefreshQueuedDTO{}
	if len(requestedPaths) == 0 {
		return out, nil
	}

	configured, err := a.store.ListLibraryPaths(ctx)
	if err != nil {
		return out, err
	}

	resolvedRoots := make([]string, 0, len(requestedPaths))
	seenRoot := make(map[string]struct{})
	for _, raw := range requestedPaths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		canon, ok := matchConfiguredLibraryPath(p, configured)
		if !ok {
			out.InvalidPaths = append(out.InvalidPaths, raw)
			continue
		}
		key := strings.ToLower(canon)
		if _, dup := seenRoot[key]; dup {
			continue
		}
		seenRoot[key] = struct{}{}
		resolvedRoots = append(resolvedRoots, canon)
	}

	if len(resolvedRoots) == 0 {
		return out, nil
	}

	ids, err := a.store.ListMovieIDsUnderLibraryRoots(ctx, resolvedRoots)
	if err != nil {
		return out, err
	}

	queued, skipped := 0, 0
	for _, id := range ids {
		detail, derr := a.store.GetMovieDetail(ctx, id)
		if derr != nil {
			skipped++
			continue
		}
		_, serr := a.startAsyncMovieMetadataScrape(ctx, detail)
		if serr != nil {
			skipped++
			continue
		}
		queued++
	}
	out.Queued = queued
	out.Skipped = skipped
	return out, nil
}

func (a *App) runAssetDownload(parentCtx context.Context, output io.Writer, metadata scraper.Metadata, destDir, parentTaskID string) {
	ctx, cancel := context.WithTimeout(parentCtx, time.Duration(a.cfg.Assets.TaskTimeoutSeconds)*time.Second)
	defer cancel()

	task := a.tasks.CreateContext(ctx, "asset.download", map[string]any{
		"movieId": metadata.MovieID,
		"number":  metadata.Number,
	})
	a.logger.Info("assets.download.started", zap.String("taskId", task.TaskID), zap.String("parentTaskId", parentTaskID), zap.String("movieId", metadata.MovieID))
	task = a.tasks.Start(task.TaskID, fmt.Sprintf("Downloading assets for %s", metadata.Number))
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist asset task", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	_ = a.emitEvent(output, contracts.EventTaskStarted, contracts.TaskEventDTO{Task: task})

	downloaded, err := a.assets.DownloadAllTo(ctx, metadata, destDir)
	if err != nil {
		task = a.tasks.Fail(task.TaskID, contracts.ErrorCodeAssetDownload, err.Error())
		task.ErrorCategory = classifyNetworkError(err)
		task.Provider = strings.TrimSpace(metadata.Provider)
		if saveErr := a.store.SaveTask(ctx, task); saveErr != nil {
			a.logger.Error("failed to persist failed asset task", zap.Error(saveErr), zap.String("taskId", task.TaskID))
		}
		_ = a.emitEvent(output, contracts.EventTaskFailed, contracts.TaskEventDTO{Task: task})
		_ = a.emitEvent(output, contracts.EventAssetDownloadFailed, struct {
			Task    contracts.TaskDTO `json:"task"`
			MovieID string            `json:"movieId"`
			Number  string            `json:"number"`
			Error   string            `json:"error"`
		}{
			Task:    task,
			MovieID: metadata.MovieID,
			Number:  metadata.Number,
			Error:   err.Error(),
		})
		return
	}

	saveFailures := 0
	for index, asset := range downloaded {
		progress := int(float64(index+1) / float64(len(downloaded)) * 100)
		task = a.tasks.Progress(task.TaskID, progress, fmt.Sprintf("Downloaded %s asset", asset.Type))
		if err := a.store.SaveTask(ctx, task); err != nil {
			a.logger.Error("failed to persist asset progress", zap.Error(err), zap.String("taskId", task.TaskID))
		}
		if err := a.store.UpdateMediaAssetLocalPath(ctx, metadata.MovieID, asset.Type, asset.SourceURL, asset.LocalPath); err != nil {
			saveFailures++
			a.logger.Error("failed to persist asset local path", zap.Error(err), zap.String("taskId", task.TaskID))
		}
		_ = a.emitEvent(output, contracts.EventTaskProgress, contracts.TaskEventDTO{Task: task})
		_ = a.emitEvent(output, contracts.EventAssetDownloaded, struct {
			Task      contracts.TaskDTO `json:"task"`
			MovieID   string            `json:"movieId"`
			Number    string            `json:"number"`
			Type      string            `json:"type"`
			SourceURL string            `json:"sourceUrl"`
			LocalPath string            `json:"localPath"`
		}{
			Task:      task,
			MovieID:   metadata.MovieID,
			Number:    metadata.Number,
			Type:      asset.Type,
			SourceURL: asset.SourceURL,
			LocalPath: asset.LocalPath,
		})
	}

	a.logger.Info("assets.download.result", zap.String("taskId", task.TaskID), zap.Int("downloaded", len(downloaded)), zap.Int("saveFailures", saveFailures))
	task = a.tasks.Complete(task.TaskID, fmt.Sprintf("Downloaded %d assets for %s", len(downloaded), metadata.Number))
	task.Provider = strings.TrimSpace(metadata.Provider)
	if err := a.store.SaveTask(ctx, task); err != nil {
		a.logger.Error("failed to persist completed asset task", zap.Error(err), zap.String("taskId", task.TaskID))
	}
	_ = a.emitEvent(output, contracts.EventTaskCompleted, contracts.TaskEventDTO{Task: task})
}

func (a *App) downloadActorAvatar(actorName, sourceURL, referer string) {
	ctx, cancel := context.WithTimeout(a.appCtx, 45*time.Second)
	defer cancel()
	localPath, httpStatus, err := a.assets.DownloadActorAvatar(ctx, actorName, sourceURL, assets.ImageFetchOptions{Referer: referer})
	if err != nil {
		if saveErr := a.store.UpdateActorAvatarCache(ctx, actorName, "", httpStatus, err.Error()); saveErr != nil && a.logger != nil {
			a.logger.Warn("failed to persist actor avatar failure", zap.Error(saveErr), zap.String("actorName", actorName))
		}
		return
	}
	if err := a.store.UpdateActorAvatarCache(ctx, actorName, localPath, httpStatus, ""); err != nil && a.logger != nil {
		a.logger.Warn("failed to persist actor avatar cache", zap.Error(err), zap.String("actorName", actorName))
	}
}

func classifyNetworkError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "lookup "):
		return "dns_failure"
	case strings.Contains(msg, "timeout"):
		return "connect_timeout"
	case strings.Contains(msg, "tls"):
		return "tls_failure"
	case strings.Contains(msg, "restricted"), strings.Contains(msg, "geo"), strings.Contains(msg, "region"):
		return "region_restricted"
	case strings.Contains(msg, "hotlink"), strings.Contains(msg, "referer"), strings.Contains(msg, "forbidden"):
		return "hotlink_denied"
	case strings.Contains(msg, "no results"):
		return "provider_empty_result"
	case strings.Contains(msg, "parse"):
		return "parser_failed"
	default:
		return "provider_invalid_content"
	}
}
