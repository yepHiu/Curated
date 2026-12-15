package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/assets"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
)

type stubActorAutoScrapeScraper struct {
	mu         sync.Mutex
	actorCalls []string
	profile    *scraper.ActorProfile
}

func (s *stubActorAutoScrapeScraper) Scrape(ctx context.Context, movieID string, number string, opts scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	_ = ctx
	_ = movieID
	_ = number
	_ = opts
	return scraper.Metadata{}, errors.New("not used in test")
}

// ScrapeActor records requests and optionally returns a successful profile for the requested name.
func (s *stubActorAutoScrapeScraper) ScrapeActor(ctx context.Context, displayName string) (scraper.ActorProfile, error) {
	_ = ctx
	s.mu.Lock()
	s.actorCalls = append(s.actorCalls, displayName)
	s.mu.Unlock()
	if s.profile != nil {
		profile := *s.profile
		profile.DisplayName = displayName
		return profile, nil
	}
	return scraper.ActorProfile{}, errors.New("test actor scrape failure")
}

func (s *stubActorAutoScrapeScraper) ListProviders() []string {
	return nil
}

func (s *stubActorAutoScrapeScraper) CheckProviderHealth(ctx context.Context, name string) (status string, latencyMs int64, err error) {
	_ = ctx
	_ = name
	return "", 0, errors.New("not used in test")
}

func (s *stubActorAutoScrapeScraper) ActorCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.actorCalls))
	copy(out, s.actorCalls)
	return out
}

func seedMovieWithActors(t *testing.T, store *storage.SQLiteStore, code string, actors []string) {
	t.Helper()
	ctx := context.Background()
	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-" + code,
		Path:     filepath.Join(`D:\Media`, code+".mp4"),
		FileName: code + ".mp4",
		Number:   code,
	})
	if err != nil {
		t.Fatalf("persist scan movie: %v", err)
	}
	if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
		MovieID: outcome.MovieID,
		Number:  code,
		Title:   code,
		Actors:  actors,
	}); err != nil {
		t.Fatalf("save movie metadata: %v", err)
	}
}

func waitForActorTaskCount(t *testing.T, tm *tasks.Manager, want int) []contracts.TaskDTO {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		recent := tm.ListRecentFinished(20)
		count := 0
		for _, task := range recent {
			if task.Type == "scrape.actor" {
				count++
			}
		}
		if count == want {
			return recent
		}
		time.Sleep(20 * time.Millisecond)
	}
	recent := tm.ListRecentFinished(20)
	t.Fatalf("timed out waiting for %d scrape.actor tasks, got %+v", want, recent)
	return nil
}

// TestAutoQueueMissingActorProfileScrapes_QueuesOnlyMissingActorsWhenEnabled covers movie-triggered backfill with a biography.
func TestAutoQueueMissingActorProfileScrapes_QueuesOnlyMissingActorsWhenEnabled(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	seedMovieWithActors(t, store, "ABC-100", []string{"Actor Missing", "Actor Ready"})
	if err := store.UpdateActorProfile(ctx, scraper.ActorProfile{
		DisplayName: "Actor Ready",
		AvatarURL:   "https://example.test/avatar.jpg",
	}); err != nil {
		t.Fatalf("update actor profile: %v", err)
	}

	if err := store.UpdateActorProfile(ctx, scraper.ActorProfile{
		DisplayName: "Actor Missing", Summary: "existing bio",
	}); err != nil {
		t.Fatal(err)
	}
	scraperStub := &stubActorAutoScrapeScraper{}
	tm := tasks.NewManager()
	a := &App{
		cfg: config.Config{
			Scraper: config.ScraperConfig{TaskTimeoutSeconds: 1},
		},
		logger:                          zap.NewNop(),
		store:                           store,
		scraper:                         scraperStub,
		tasks:                           tm,
		appCtx:                          ctx,
		scrapeSem:                       make(chan struct{}, 2),
		autoActorProfileScrape:          true,
		autoActorProfileScrapePending:   make(map[string]struct{}),
		autoActorProfileScrapeAttempted: make(map[string]time.Time),
	}

	defer a.Close() // Drain task persistence before the deferred store close.

	a.enqueueAutoActorProfileScrapes(ctx, []string{"Actor Missing", "Actor Ready", "Actor Missing"}, "auto.movie-metadata", false)

	waitForActorTaskCount(t, tm, 1)
	if got := scraperStub.ActorCalls(); len(got) != 1 || got[0] != "Actor Missing" {
		t.Fatalf("actor scrape calls = %#v, want [Actor Missing]", got)
	}
}

func TestAutoQueueMissingActorProfileScrapes_DisabledSkipsAll(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	seedMovieWithActors(t, store, "ABC-101", []string{"Actor Missing"})

	scraperStub := &stubActorAutoScrapeScraper{}
	tm := tasks.NewManager()
	a := &App{
		cfg: config.Config{
			Scraper: config.ScraperConfig{TaskTimeoutSeconds: 1},
		},
		logger:                          zap.NewNop(),
		store:                           store,
		scraper:                         scraperStub,
		tasks:                           tm,
		appCtx:                          ctx,
		scrapeSem:                       make(chan struct{}, 1),
		autoActorProfileScrape:          false,
		autoActorProfileScrapePending:   make(map[string]struct{}),
		autoActorProfileScrapeAttempted: make(map[string]time.Time),
	}

	a.enqueueAutoActorProfileScrapes(ctx, []string{"Actor Missing"}, "auto.movie-metadata", false)
	time.Sleep(100 * time.Millisecond)

	if got := scraperStub.ActorCalls(); len(got) != 0 {
		t.Fatalf("actor scrape calls = %#v, want none", got)
	}
	if recent := tm.ListRecentFinished(10); len(recent) != 0 {
		t.Fatalf("expected no finished tasks, got %+v", recent)
	}
}

func newAutoActorSweepApp(t *testing.T, store *storage.SQLiteStore, scraperStub *stubActorAutoScrapeScraper, enabled bool) (*App, *tasks.Manager) {
	t.Helper()
	tm := tasks.NewManager()
	return &App{
		cfg: config.Config{
			Scraper: config.ScraperConfig{TaskTimeoutSeconds: 1},
		},
		logger:                          zap.NewNop(),
		store:                           store,
		scraper:                         scraperStub,
		tasks:                           tm,
		appCtx:                          context.Background(),
		scrapeSem:                       make(chan struct{}, 2),
		autoActorProfileScrape:          enabled,
		autoActorProfileScrapePending:   make(map[string]struct{}),
		autoActorProfileScrapeAttempted: make(map[string]time.Time),
	}, tm
}

// TestMissingLibraryActorProfileSweep_QueuesOnlyMissingActors verifies that a remote avatar is sufficient.
func TestMissingLibraryActorProfileSweep_QueuesOnlyMissingActors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "sweep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	seedMovieWithActors(t, store, "ABC-200", []string{"Sweep Missing", "Sweep Ready"})
	if err := store.UpdateActorProfile(ctx, scraper.ActorProfile{
		DisplayName: "Sweep Ready",
		AvatarURL:   "https://example.test/avatar.jpg",
	}); err != nil {
		t.Fatalf("update actor profile: %v", err)
	}

	scraperStub := &stubActorAutoScrapeScraper{}
	a, tm := newAutoActorSweepApp(t, store, scraperStub, true)
	defer a.Close()
	a.enqueueMissingLibraryActorProfileSweep(ctx)

	waitForActorTaskCount(t, tm, 1)
	if got := scraperStub.ActorCalls(); len(got) != 1 || got[0] != "Sweep Missing" {
		t.Fatalf("actor scrape calls = %#v, want [Sweep Missing]", got)
	}
}

func TestMissingLibraryActorProfileSweep_CooldownSkipsRetryUntilMovieTrigger(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "cooldown.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	seedMovieWithActors(t, store, "ABC-201", []string{"Cooldown Actor"})

	scraperStub := &stubActorAutoScrapeScraper{}
	a, tm := newAutoActorSweepApp(t, store, scraperStub, true)
	defer a.Close()
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	waitForActorTaskCount(t, tm, 1)

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		a.autoActorProfileScrapePendingMu.Lock()
		empty := len(a.autoActorProfileScrapePending) == 0
		a.autoActorProfileScrapePendingMu.Unlock()
		if empty {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	a.enqueueMissingLibraryActorProfileSweep(ctx)
	time.Sleep(80 * time.Millisecond)
	if got := scraperStub.ActorCalls(); len(got) != 1 {
		t.Fatalf("after cooldown sweep actor scrape calls = %#v, want 1", got)
	}

	a.enqueueAutoActorProfileScrapes(ctx, []string{"Cooldown Actor"}, "auto.movie-metadata", false)
	waitForActorTaskCount(t, tm, 2)
	if got := scraperStub.ActorCalls(); len(got) != 2 {
		t.Fatalf("movie trigger should retry after cooldown, calls = %#v", got)
	}
}

func TestMissingLibraryActorProfileSweep_DisabledSkipsAll(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "disabled-sweep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	seedMovieWithActors(t, store, "ABC-202", []string{"Disabled Sweep"})
	scraperStub := &stubActorAutoScrapeScraper{}
	a, tm := newAutoActorSweepApp(t, store, scraperStub, false)
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	time.Sleep(80 * time.Millisecond)

	if got := scraperStub.ActorCalls(); len(got) != 0 {
		t.Fatalf("actor scrape calls = %#v, want none", got)
	}
	if recent := tm.ListRecentFinished(10); len(recent) != 0 {
		t.Fatalf("expected no finished tasks, got %+v", recent)
	}
}

// TestMissingLibraryActorProfileSweep_FillsAvatarAndKeepsProfile exercises the downloader and both avatar sources.
func TestMissingLibraryActorProfileSweep_FillsAvatarAndKeepsProfile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "avatars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	seedMovieWithActors(t, store, "ABC-203", []string{"Bio Only", "Local"})
	if err := store.UpdateActorProfile(ctx, scraper.ActorProfile{
		DisplayName: "Bio Only", Summary: "original", Provider: "old", ProviderActorID: "12", Height: 170,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateActorAvatarCache(ctx, "Local", "local.png", 200, ""); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Serve a small valid image without contacting an external provider.
		w.Header().Set("Content-Type", "image/png")
		if err := png.Encode(w, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	url := server.URL + "/avatar.png"
	stub := &stubActorAutoScrapeScraper{profile: &scraper.ActorProfile{
		AvatarURL: url, Summary: "replacement", Provider: "new", ProviderActorID: "34", Birthday: "2000-01-01",
	}}
	a, _ := newAutoActorSweepApp(t, store, stub, true)
	defer a.Close()
	a.assets = assets.NewService(a.logger, root, time.Second, 1, 0)
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	a.scrapeWg.Wait()
	profile, err := store.GetActorProfile(ctx, "Bio Only")
	if err != nil {
		t.Fatal(err)
	}
	if profile.AvatarURL != url || !profile.HasLocalAvatar || profile.Summary != "original" || profile.Height != 170 ||
		profile.Provider != "old" || profile.ProviderActorID != "12" || profile.Birthday != "2000-01-01" {
		t.Fatalf("unexpected backfill: %+v", profile)
	}
	a.enqueueAutoActorProfileScrapes(ctx, []string{"Bio Only", "Local"}, "auto.movie-metadata", false)
	a.scrapeWg.Wait()
	if calls := stub.ActorCalls(); len(calls) != 1 || calls[0] != "Bio Only" {
		t.Fatalf("unexpected actor calls: %v", calls)
	}
}

// TestMissingLibraryActorProfileSweep_SkipsCoolingBatch ensures failed lookups do not starve less popular actors.
func TestMissingLibraryActorProfileSweep_SkipsCoolingBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "batches.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	names := make([]string, autoActorProfileSweepBatchLimit+1)
	for i := range names {
		names[i] = fmt.Sprintf("Actor %03d", i)
	}
	seedMovieWithActors(t, store, "ABC-204", names)
	stub := &stubActorAutoScrapeScraper{}
	a, _ := newAutoActorSweepApp(t, store, stub, true)
	defer a.Close()
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	a.scrapeWg.Wait()
	if got := len(stub.ActorCalls()); got != autoActorProfileSweepBatchLimit {
		t.Fatalf("first batch size = %d", got)
	}
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	a.scrapeWg.Wait()
	if got := stub.ActorCalls(); len(got) != len(names) || got[len(got)-1] != names[len(names)-1] {
		t.Fatalf("second batch did not reach final actor: %v", got)
	}
}

// TestMissingLibraryActorProfileSweep_DisabledWhileQueued checks that unstarted lookups can run on re-enable.
func TestMissingLibraryActorProfileSweep_DisabledWhileQueued(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "toggle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	seedMovieWithActors(t, store, "ABC-205", []string{"Waiting"})
	stub := &stubActorAutoScrapeScraper{}
	a, tm := newAutoActorSweepApp(t, store, stub, true)
	defer a.Close()
	a.scrapeSem = make(chan struct{}, 1)
	if err := a.acquireScrapeSlot(ctx); err != nil {
		t.Fatal(err)
	}
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	a.autoActorProfileScrapeMu.Lock()
	a.autoActorProfileScrape = false
	a.autoActorProfileScrapeMu.Unlock()
	a.releaseScrapeSlot()
	a.scrapeWg.Wait()
	if recent := tm.ListRecentFinished(1); len(recent) != 1 || recent[0].Status != contracts.TaskCancelled || len(stub.ActorCalls()) != 0 {
		t.Fatalf("expected cancellation before provider request, got %+v", recent)
	}
	a.autoActorProfileScrapeMu.Lock()
	a.autoActorProfileScrape = true
	a.autoActorProfileScrapeMu.Unlock()
	a.enqueueMissingLibraryActorProfileSweep(ctx)
	a.scrapeWg.Wait()
	if got := stub.ActorCalls(); len(got) != 1 || got[0] != "Waiting" {
		t.Fatalf("unexpected calls after re-enable: %v", got)
	}
}
