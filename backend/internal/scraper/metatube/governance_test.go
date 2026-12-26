package metatube

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metatube-community/metatube-sdk-go/engine/providerid"
	"github.com/metatube-community/metatube-sdk-go/model"
	"go.uber.org/zap"

	"curated-backend/internal/scraper"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestGovernanceService(clock *fakeClock, providers []string) *Service {
	known := make(map[string]struct{}, len(providers))
	for _, p := range providers {
		known[p] = struct{}{}
	}
	return &Service{
		logger:           zap.NewNop(),
		health:           make(map[string]ProviderRuntimeHealth),
		now:              clock.Now,
		providerNames:    func() []string { return append([]string(nil), providers...) },
		providerPriority: func(string) float64 { return 1 },
		hasSDKProvider: func(name string) bool {
			_, ok := known[name]
			return ok
		},
	}
}

func TestChainSkipsCooldownProviderAndRecoversAfterExpiry(t *testing.T) {
	clock := newFakeClock()
	service := newTestGovernanceService(clock, []string{"JavBus", "JAV321"})
	var javbusCalls, jav321Calls atomic.Int32
	javbusHealthy := false

	service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
		if provider == "JavBus" {
			javbusCalls.Add(1)
			if !javbusHealthy {
				return nil, errors.New("dial tcp timeout")
			}
		} else {
			jav321Calls.Add(1)
		}
		return []*model.MovieSearchResult{{ID: "id-1", Number: number, Provider: provider, Title: "Hit", Homepage: "https://example/" + provider}}, nil
	}
	service.movieInfo = func(id providerid.ProviderID, lazy bool) (*model.MovieInfo, error) {
		return &model.MovieInfo{
			ID:       id.ID,
			Number:   "ABC-100",
			Title:    "Title " + id.Provider,
			Provider: id.Provider,
			CoverURL: "https://example/" + id.Provider + ".jpg",
			Maker:    "Studio",
		}, nil
	}

	// Trip JavBus cooldown with 3 consecutive network failures via explicit single-source requests.
	for i := 0; i < 3; i++ {
		if _, err := service.Scrape(context.Background(), "m1", fmt.Sprintf("FAIL-%d", i), scraper.MovieScrapeOptions{Provider: "JavBus"}); err == nil {
			t.Fatalf("attempt %d: expected failure", i+1)
		}
	}
	if javbusCalls.Load() != 3 {
		t.Fatalf("javbusCalls=%d want 3", javbusCalls.Load())
	}
	if h := service.ProviderRuntimeHealth("JavBus"); h.CooldownUntil == "" || h.ConsecutiveFailures != 3 {
		t.Fatalf("expected JavBus cooldown after 3 failures, got %+v", h)
	}

	// Chain mode must skip JavBus during cooldown and fall back to JAV321.
	md, err := service.Scrape(context.Background(), "m2", "ABC-100", scraper.MovieScrapeOptions{ProviderChain: []string{"JavBus", "JAV321"}})
	if err != nil || md.Provider != "JAV321" {
		t.Fatalf("expected fallback to JAV321, got md=%+v err=%v", md, err)
	}
	if javbusCalls.Load() != 3 || jav321Calls.Load() != 1 {
		t.Fatalf("cooldown skip violated: javbus=%d jav321=%d", javbusCalls.Load(), jav321Calls.Load())
	}

	// Explicit single-source retry still bypasses cooldown.
	if _, err := service.Scrape(context.Background(), "m3", "RETRY-1", scraper.MovieScrapeOptions{Provider: "JavBus"}); err == nil {
		t.Fatal("expected explicit retry failure")
	}
	if javbusCalls.Load() != 4 {
		t.Fatalf("explicit retry should reach JavBus: javbus=%d want 4", javbusCalls.Load())
	}

	// Advance clock past cooldown expiry (10m) and verify JavBus is scheduled again.
	javbusHealthy = true
	clock.Advance(11 * time.Minute)
	md, err = service.Scrape(context.Background(), "m4", "ABC-101", scraper.MovieScrapeOptions{ProviderChain: []string{"JavBus", "JAV321"}})
	if err != nil || md.Provider != "JavBus" {
		t.Fatalf("expected JavBus recovery after cooldown expiry, got md=%+v err=%v", md, err)
	}
	if javbusCalls.Load() != 5 {
		t.Fatalf("expected JavBus recovered call, javbus=%d want 5", javbusCalls.Load())
	}
}

func TestEmptySearchResultDoesNotTriggerCooldown(t *testing.T) {
	clock := newFakeClock()
	service := newTestGovernanceService(clock, []string{"JavBus"})
	service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
		return nil, nil
	}

	for i := 0; i < 4; i++ {
		_, err := service.Scrape(context.Background(), "m", fmt.Sprintf("MISS-%d", i), scraper.MovieScrapeOptions{Provider: "JavBus"})
		if err == nil {
			t.Fatalf("attempt %d: expected empty error", i)
		}
	}
	h := service.ProviderRuntimeHealth("JavBus")
	if h.ConsecutiveFailures != 0 || h.CooldownUntil != "" || h.ErrorCategory != "provider_empty_result" {
		t.Fatalf("empty results must not trip cooldown: %+v", h)
	}
}

func TestAutoGlobalBoundedRacingAndEarlyStop(t *testing.T) {
	providers := make([]string, 35)
	for i := range providers {
		providers[i] = fmt.Sprintf("Provider%02d", i+1)
	}
	providers[0] = "JavBus"
	providers[1] = "DMM"
	providers[2] = "Fanza"
	providers[3] = "JavDB"
	providers[4] = "MGStage"
	providers[5] = "JAV321"

	t.Run("early_stop_on_high_quality_hit", func(t *testing.T) {
		clock := newFakeClock()
		service := newTestGovernanceService(clock, providers)
		var calls, active, peak atomic.Int32
		var mu sync.Mutex
		var queried []string

		service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
			cur := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); cur > old && !peak.CompareAndSwap(old, cur); old = peak.Load() {
			}
			calls.Add(1)
			mu.Lock()
			queried = append(queried, provider)
			mu.Unlock()
			if provider == "JavBus" {
				return []*model.MovieSearchResult{{ID: "1", Number: number, Provider: provider, Title: "Exact", Homepage: "https://example/" + provider}}, nil
			}
			time.Sleep(40 * time.Millisecond)
			return []*model.MovieSearchResult{{ID: "1", Number: number, Provider: provider, Title: "Slow", Homepage: "https://example/" + provider}}, nil
		}
		service.movieInfo = func(id providerid.ProviderID, lazy bool) (*model.MovieInfo, error) {
			return &model.MovieInfo{
				ID:       id.ID,
				Number:   "SSIS-001",
				Title:    "High Quality " + id.Provider,
				Provider: id.Provider,
				CoverURL: "https://example/cover.jpg",
				Maker:    "S1",
			}, nil
		}

		md, err := service.Scrape(context.Background(), "m1", "SSIS-001", scraper.MovieScrapeOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if md.Provider != "JavBus" {
			t.Fatalf("winner=%q want JavBus", md.Provider)
		}
		if peak.Load() > 3 {
			t.Fatalf("peak concurrency=%d want <= 3", peak.Load())
		}
		if calls.Load() > 3 {
			t.Fatalf("expected early stop within first wave (<=3 of 35), got calls=%d (%v)", calls.Load(), queried)
		}
		t.Logf("G4 early-stop: providers=%d queried=%d peak_concurrency=%d winner=%s", len(providers), calls.Load(), peak.Load(), md.Provider)
	})

	t.Run("all_miss_capped_at_six_of_thirty_five", func(t *testing.T) {
		clock := newFakeClock()
		service := newTestGovernanceService(clock, providers)
		var calls, active, peak atomic.Int32
		service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
			cur := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); cur > old && !peak.CompareAndSwap(old, cur); old = peak.Load() {
			}
			calls.Add(1)
			time.Sleep(15 * time.Millisecond)
			return nil, nil
		}
		_, err := service.Scrape(context.Background(), "m2", "NOPE-999", scraper.MovieScrapeOptions{})
		if err == nil {
			t.Fatal("expected error when all candidates miss")
		}
		if peak.Load() > 3 {
			t.Fatalf("peak concurrency=%d want <= 3", peak.Load())
		}
		if calls.Load() != 6 {
			t.Fatalf("total calls=%d want 6 (capped from 35)", calls.Load())
		}
		t.Logf("G4 all-miss: providers=%d queried=%d peak_concurrency=%d", len(providers), calls.Load(), peak.Load())
	})
}

func TestAutoGlobalPrefersHealthyLowLatencyProviders(t *testing.T) {
	clock := newFakeClock()
	providers := []string{"JavBus", "DMM", "Fanza", "JavDB", "MGStage", "JAV321", "AVBASE", "Prestige"}
	service := newTestGovernanceService(clock, providers)

	// Cool down JavBus, make DMM slow (1500ms) with 1 failure, make AVBASE & Prestige fast & healthy.
	service.health["JavBus"] = ProviderRuntimeHealth{
		ConsecutiveFailures: 3,
		CooldownUntil:       clock.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
	}
	service.health["DMM"] = ProviderRuntimeHealth{
		LastOKAt:            clock.Now().Add(-1 * time.Minute).UTC().Format(time.RFC3339),
		ConsecutiveFailures: 1,
		AvgLatencyMs:        1500,
	}
	service.health["Prestige"] = ProviderRuntimeHealth{
		LastOKAt:     clock.Now().Add(-1 * time.Minute).UTC().Format(time.RFC3339),
		AvgLatencyMs: 80,
	}
	service.health["AVBASE"] = ProviderRuntimeHealth{
		LastOKAt:     clock.Now().Add(-1 * time.Minute).UTC().Format(time.RFC3339),
		AvgLatencyMs: 120,
	}

	candidates, skipped := service.selectAutoGlobalProviders()
	if len(skipped) != 1 || !strings.Contains(skipped[0].Error(), "JavBus") {
		t.Fatalf("expected JavBus skipped in cooldown, got %v", skipped)
	}
	if len(candidates) != 6 {
		t.Fatalf("candidates=%v want len 6", candidates)
	}
	if candidates[0] != "Prestige" || candidates[1] != "AVBASE" {
		t.Fatalf("expected healthy low-latency providers first, got %v", candidates)
	}
	for _, c := range candidates {
		if c == "JavBus" {
			t.Fatalf("cooled provider JavBus must not appear in candidates: %v", candidates)
		}
		if c == "DMM" {
			t.Fatalf("failing/slow DMM should be ranked below the top 6 healthy/untested candidates: %v", candidates)
		}
	}
	t.Logf("G3/G4 health order: candidates=%v skipped=%v (DMM demoted past cutoff)", candidates, skipped)
}

func TestWishlistAutoGlobalIsBounded(t *testing.T) {
	clock := newFakeClock()
	providers := make([]string, 20)
	for i := range providers {
		providers[i] = fmt.Sprintf("P%02d", i+1)
	}
	providers[0] = "JavBus"
	providers[1] = "DMM"
	service := newTestGovernanceService(clock, providers)
	service.health["JavBus"] = ProviderRuntimeHealth{
		ConsecutiveFailures: 3,
		CooldownUntil:       clock.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
	}

	var calls atomic.Int32
	service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
		calls.Add(1)
		return nil, nil
	}
	_, err := service.ScrapeWishlist(context.Background(), "w1", "ABC-555", scraper.MovieScrapeOptions{})
	if err == nil {
		t.Fatal("expected not found")
	}
	if calls.Load() != 6 {
		t.Fatalf("wishlist auto-global calls=%d want 6 (out of 20 with 1 cooled)", calls.Load())
	}
	t.Logf("G4 wishlist all-miss: providers=%d queried=%d (JavBus cooled & skipped)", len(providers), calls.Load())
}

func TestMovieScrapeSingleflightAndShortTTLCache(t *testing.T) {
	clock := newFakeClock()
	service := newTestGovernanceService(clock, []string{"JavBus"})
	service.moviePositiveCacheTTL = 5 * time.Minute

	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
		calls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return []*model.MovieSearchResult{{ID: "id-1", Number: number, Provider: provider, Title: "Cached Movie", Homepage: "https://example/movie"}}, nil
	}
	service.movieInfo = func(id providerid.ProviderID, lazy bool) (*model.MovieInfo, error) {
		return &model.MovieInfo{
			ID:       id.ID,
			Number:   "ABC-777",
			Title:    "Cached Movie",
			Provider: id.Provider,
			Actors:   []string{"Alice"},
			CoverURL: "https://example/cover.jpg",
		}, nil
	}

	const concurrent = 8
	results := make([]scraper.Metadata, concurrent)
	errs := make([]error, concurrent)
	var wg sync.WaitGroup
	for i := 0; i < concurrent; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code := "ABC-777"
			if i%2 == 1 {
				code = " abc-777 "
			}
			results[i], errs[i] = service.Scrape(context.Background(), fmt.Sprintf("movie-%d", i), code, scraper.MovieScrapeOptions{})
		}(i)
	}
	<-started
	time.Sleep(40 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("singleflight calls=%d want 1 for %d concurrent requests", calls.Load(), concurrent)
	}
	for i := 0; i < concurrent; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d failed: %v", i, errs[i])
		}
		wantID := fmt.Sprintf("movie-%d", i)
		if results[i].MovieID != wantID {
			t.Fatalf("caller %d got MovieID=%q want %q", i, results[i].MovieID, wantID)
		}
	}
	// Mutate slice in caller 0 and ensure caller 1 and cache remain untouched.
	results[0].Actors[0] = "MUTATED"
	cached, err := service.Scrape(context.Background(), "movie-cache", "ABC-777", scraper.MovieScrapeOptions{})
	if err != nil {
		t.Fatalf("cache hit failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected cache hit without upstream call, calls=%d", calls.Load())
	}
	if cached.MovieID != "movie-cache" || cached.Actors[0] != "Alice" {
		t.Fatalf("cache isolation broken: %+v", cached)
	}

	// Advance past TTL and verify fresh fetch occurs.
	clock.Advance(6 * time.Minute)
	if _, err := service.Scrape(context.Background(), "movie-after-ttl", "ABC-777", scraper.MovieScrapeOptions{}); err != nil {
		t.Fatalf("post-TTL fetch failed: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected post-TTL refresh, calls=%d want 2", calls.Load())
	}
	t.Logf("G6 movie singleflight+cache: concurrent=%d upstream_calls_before_ttl=%d after_ttl=%d", concurrent, 1, calls.Load())
}

func TestMovieScrapeNegativeCacheForEmptyResult(t *testing.T) {
	clock := newFakeClock()
	service := newTestGovernanceService(clock, []string{"JavBus"})
	service.movieNegativeCacheTTL = 2 * time.Minute

	var emptyCalls, errCalls atomic.Int32
	service.movieSearch = func(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
		if strings.HasPrefix(number, "ERR-") {
			errCalls.Add(1)
			return nil, errors.New("HTTP 403 forbidden")
		}
		emptyCalls.Add(1)
		return nil, nil
	}

	// Empty result in auto-global is negative-cached.
	if _, err := service.Scrape(context.Background(), "m1", "MISS-100", scraper.MovieScrapeOptions{}); err == nil {
		t.Fatal("expected empty error")
	}
	if _, err := service.Scrape(context.Background(), "m2", "MISS-100", scraper.MovieScrapeOptions{}); err == nil {
		t.Fatal("expected cached empty error")
	}
	if emptyCalls.Load() != 1 {
		t.Fatalf("negative cache miss: emptyCalls=%d want 1", emptyCalls.Load())
	}

	// Explicit single-source retry bypasses negative cache.
	if _, err := service.Scrape(context.Background(), "m3", "MISS-101", scraper.MovieScrapeOptions{Provider: "JavBus"}); err == nil {
		t.Fatal("expected single empty error")
	}
	if _, err := service.Scrape(context.Background(), "m4", "MISS-101", scraper.MovieScrapeOptions{Provider: "JavBus"}); err == nil {
		t.Fatal("expected explicit retry empty error")
	}
	if emptyCalls.Load() != 3 {
		t.Fatalf("explicit retry should bypass negative cache: emptyCalls=%d want 3", emptyCalls.Load())
	}

	// After TTL, MISS-100 fetches again.
	clock.Advance(3 * time.Minute)
	if _, err := service.Scrape(context.Background(), "m5", "MISS-100", scraper.MovieScrapeOptions{}); err == nil {
		t.Fatal("expected post-TTL empty error")
	}
	if emptyCalls.Load() != 4 {
		t.Fatalf("expected post-TTL re-query: emptyCalls=%d want 4", emptyCalls.Load())
	}

	// Transient/HTTP 403 errors must NEVER be negative-cached.
	if _, err := service.Scrape(context.Background(), "m6", "ERR-403", scraper.MovieScrapeOptions{}); err == nil {
		t.Fatal("expected 403 error")
	}
	if _, err := service.Scrape(context.Background(), "m7", "ERR-403", scraper.MovieScrapeOptions{}); err == nil {
		t.Fatal("expected 403 retry error")
	}
	if errCalls.Load() != 2 {
		t.Fatalf("403 error must not be negative-cached: errCalls=%d want 2", errCalls.Load())
	}
	t.Logf("G6 negative cache: empty_cached_calls=1 explicit_bypass_calls=2 post_ttl=1 http403_retries=%d", errCalls.Load())
}

func TestActorScrapeSingleflightAndTTLCache(t *testing.T) {
	clock := newFakeClock()
	service := newTestGovernanceService(clock, []string{"JavBus"})
	service.actorPositiveCacheTTL = 15 * time.Minute
	var searchCalls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})

	service.actorSearch = func(keyword string, fallback bool) ([]*model.ActorSearchResult, error) {
		searchCalls.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return []*model.ActorSearchResult{{ID: "a1", Name: "Yua Mikami", Provider: "JavBus", Homepage: "https://example/actor"}}, nil
	}
	service.actorInfo = func(id providerid.ProviderID, lazy bool) (*model.ActorInfo, error) {
		return &model.ActorInfo{ID: id.ID, Provider: id.Provider, Name: "Yua Mikami", Summary: "bio", Images: []string{"https://example/avatar.jpg"}}, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "Yua Mikami"
			if i%2 == 1 {
				name = " yua mikami "
			}
			if _, err := service.ScrapeActor(context.Background(), name); err != nil {
				t.Errorf("caller %d failed: %v", i, err)
			}
		}(i)
	}
	<-started
	time.Sleep(40 * time.Millisecond)
	close(release)
	wg.Wait()

	if searchCalls.Load() != 1 {
		t.Fatalf("actor singleflight calls=%d want 1", searchCalls.Load())
	}
	if _, err := service.ScrapeActor(context.Background(), "Yua Mikami"); err != nil {
		t.Fatal(err)
	}
	if searchCalls.Load() != 1 {
		t.Fatalf("expected actor cache hit, calls=%d want 1", searchCalls.Load())
	}
	clock.Advance(16 * time.Minute)
	if _, err := service.ScrapeActor(context.Background(), "Yua Mikami"); err != nil {
		t.Fatal(err)
	}
	if searchCalls.Load() != 2 {
		t.Fatalf("expected actor post-TTL refresh, calls=%d want 2", searchCalls.Load())
	}
	t.Logf("G6 actor singleflight+cache: concurrent=6 upstream_calls_before_ttl=1 after_ttl=%d", searchCalls.Load())
}
