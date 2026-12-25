package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
)

type scrapeActivity struct {
	mu          sync.Mutex
	outstanding int
	finished    int
}

func (a *App) scrapeQueueSnapshot() contracts.ScrapeQueueDTO {
	q := &a.scrapeActivity
	q.mu.Lock()
	defer q.mu.Unlock()
	running := len(a.scrapeSem)
	return contracts.ScrapeQueueDTO{Running: running, Waiting: q.outstanding - running, Finished: q.finished}
}

func (a *App) acquireScrapeSlot(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	q := &a.scrapeActivity
	q.mu.Lock()
	q.outstanding++
	q.mu.Unlock()
	select {
	case a.scrapeSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		a.finishScrapeSlot(false)
		return ctx.Err()
	}
}

func (a *App) releaseScrapeSlot() {
	a.finishScrapeSlot(true)
}

func (a *App) finishScrapeSlot(acquired bool) {
	q := &a.scrapeActivity
	q.mu.Lock()
	defer q.mu.Unlock()
	if acquired {
		<-a.scrapeSem
	}
	q.outstanding--
	q.finished++
	if q.outstanding == 0 {
		q.finished = 0
	}
}

func (a *App) lookupMovieScrape(movieID string) (string, bool) {
	id := strings.TrimSpace(movieID)
	if id == "" {
		return "", false
	}
	a.scrapeMovieMu.Lock()
	defer a.scrapeMovieMu.Unlock()
	taskID, ok := a.scrapeMovieInflight[id]
	return taskID, ok && strings.TrimSpace(taskID) != ""
}

func (a *App) claimMovieScrape(movieID, taskID string) (existingTaskID string, claimed bool) {
	id := strings.TrimSpace(movieID)
	if id == "" {
		return "", true
	}
	a.scrapeMovieMu.Lock()
	defer a.scrapeMovieMu.Unlock()
	if a.scrapeMovieInflight == nil {
		a.scrapeMovieInflight = make(map[string]string)
	}
	if existing, ok := a.scrapeMovieInflight[id]; ok && strings.TrimSpace(existing) != "" {
		return existing, false
	}
	a.scrapeMovieInflight[id] = strings.TrimSpace(taskID)
	return "", true
}

func (a *App) finishMovieScrape(movieID, taskID string) {
	id := strings.TrimSpace(movieID)
	if id == "" {
		return
	}
	a.scrapeMovieMu.Lock()
	defer a.scrapeMovieMu.Unlock()
	if a.scrapeMovieInflight[id] == strings.TrimSpace(taskID) {
		delete(a.scrapeMovieInflight, id)
	}
}

func (a *App) persistFailedScrapeTask(taskID, message string) contracts.TaskDTO {
	task := a.tasks.Fail(taskID, contracts.ErrorCodeScraperRun, message)
	parent := context.Background()
	if a.appCtx != nil {
		parent = a.appCtx
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	if err := a.store.SaveTask(ctx, task); err != nil && a.logger != nil {
		a.logger.Error("failed to persist cancelled scraper task", zap.Error(err), zap.String("taskId", taskID))
	}
	return task
}
