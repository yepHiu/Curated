package metatube

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/scraper"
)

const (
	defaultMoviePositiveCacheTTL = 5 * time.Minute
	defaultMovieNegativeCacheTTL = 2 * time.Minute
	defaultActorPositiveCacheTTL = 15 * time.Minute
	defaultActorNegativeCacheTTL = 2 * time.Minute
	defaultScraperCacheMaxSize   = 512
)

type cacheEntry[T any] struct {
	val       T
	err       error
	negative  bool
	expiresAt time.Time
	createdAt time.Time
}

type ttlCache[T any] struct {
	entries    map[string]cacheEntry[T]
	maxEntries int
}

func newTTLCache[T any](maxEntries int) *ttlCache[T] {
	if maxEntries <= 0 {
		maxEntries = defaultScraperCacheMaxSize
	}
	return &ttlCache[T]{
		entries:    make(map[string]cacheEntry[T]),
		maxEntries: maxEntries,
	}
}

func (c *ttlCache[T]) get(key string, now time.Time) (cacheEntry[T], bool) {
	if c == nil || len(c.entries) == 0 {
		var zero cacheEntry[T]
		return zero, false
	}
	entry, ok := c.entries[key]
	if !ok {
		var zero cacheEntry[T]
		return zero, false
	}
	if !entry.expiresAt.After(now) {
		delete(c.entries, key)
		var zero cacheEntry[T]
		return zero, false
	}
	return entry, true
}

func (c *ttlCache[T]) set(key string, entry cacheEntry[T], now time.Time) {
	if c == nil {
		return
	}
	if c.entries == nil {
		c.entries = make(map[string]cacheEntry[T])
	}
	entry.createdAt = now
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		c.evict(now)
	}
	c.entries[key] = entry
}

func (c *ttlCache[T]) evict(now time.Time) {
	for k, v := range c.entries {
		if !v.expiresAt.After(now) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) < c.maxEntries {
		return
	}
	var victimKey string
	var victimEntry cacheEntry[T]
	first := true
	for k, v := range c.entries {
		if first || v.expiresAt.Before(victimEntry.expiresAt) ||
			(v.expiresAt.Equal(victimEntry.expiresAt) && v.createdAt.Before(victimEntry.createdAt)) {
			victimKey = k
			victimEntry = v
			first = false
		}
	}
	if !first {
		delete(c.entries, victimKey)
	}
}

type flightCall[T any] struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	val     T
	err     error
}

// flightGroup coalesces concurrent calls for the same key while keeping cancellation per waiter.
type flightGroup[T any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[T]
}

func (g *flightGroup[T]) Do(ctx context.Context, key string, fn func(context.Context) (T, error)) (T, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*flightCall[T])
	}
	call, exists := g.calls[key]
	if exists {
		call.waiters++
		g.mu.Unlock()
	} else {
		flightCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		call = &flightCall[T]{
			done:    make(chan struct{}),
			cancel:  cancel,
			waiters: 1,
		}
		g.calls[key] = call
		g.mu.Unlock()

		go func() {
			defer cancel()
			val, err := fn(flightCtx)
			g.mu.Lock()
			if g.calls[key] == call {
				delete(g.calls, key)
			}
			call.val = val
			call.err = err
			close(call.done)
			g.mu.Unlock()
		}()
	}

	select {
	case <-call.done:
		return call.val, call.err
	case <-ctx.Done():
		g.mu.Lock()
		call.waiters--
		shouldCancel := call.waiters == 0 && g.calls[key] == call
		if shouldCancel {
			delete(g.calls, key)
		}
		g.mu.Unlock()
		if shouldCancel {
			call.cancel()
		}
		var zero T
		return zero, ctx.Err()
	}
}

// providerEmptyError marks a definitive "not found / empty search result" response from a provider.
type providerEmptyError struct {
	provider string
	msg      string
}

func (e *providerEmptyError) Error() string {
	return e.msg
}

func newProviderEmptyError(provider, msg string) error {
	return &providerEmptyError{provider: strings.TrimSpace(provider), msg: msg}
}

// isDefinitiveEmptyError reports whether err consists solely of definitive empty-result responses.
// Network errors, HTTP blocks, cooldown skips, and cancellations return false so they are never negative-cached.
func isDefinitiveEmptyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var emptyCount int
	if !collectEmptyErrors(err, &emptyCount) {
		return false
	}
	return emptyCount > 0
}

func collectEmptyErrors(err error, count *int) bool {
	if err == nil {
		return true
	}
	var pe *providerEmptyError
	if errors.As(err, &pe) && isDirectEmptyWrapper(err, pe) {
		*count++
		return true
	}
	if multi, ok := err.(interface{ Unwrap() []error }); ok {
		children := multi.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !collectEmptyErrors(child, count) {
				return false
			}
		}
		return true
	}
	if single, ok := err.(interface{ Unwrap() error }); ok {
		if inner := single.Unwrap(); inner != nil {
			return collectEmptyErrors(inner, count)
		}
	}
	return false
}

func isDirectEmptyWrapper(err error, target *providerEmptyError) bool {
	if err == target {
		return true
	}
	if multi, ok := err.(interface{ Unwrap() []error }); ok {
		children := multi.Unwrap()
		return len(children) == 1 && isDirectEmptyWrapper(children[0], target)
	}
	if single, ok := err.(interface{ Unwrap() error }); ok {
		inner := single.Unwrap()
		return inner != nil && isDirectEmptyWrapper(inner, target)
	}
	return false
}

func normalizeCacheNumber(number string) string {
	return strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(number)), " "))
}

func movieScrapeCacheKey(number string, opts scraper.MovieScrapeOptions) string {
	normNumber := normalizeCacheNumber(number)
	var chain []string
	for _, p := range opts.ProviderChain {
		if name := strings.ToLower(strings.TrimSpace(p)); name != "" {
			chain = append(chain, name)
		}
	}
	switch {
	case opts.Automatic && len(chain) > 0:
		return "movie|auto-chain:" + strings.Join(chain, ",") + "|" + normNumber
	case len(chain) > 0:
		return "movie|chain:" + strings.Join(chain, ",") + "|" + normNumber
	case strings.TrimSpace(opts.Provider) != "":
		return "movie|specified:" + strings.ToLower(strings.TrimSpace(opts.Provider)) + "|" + normNumber
	default:
		return "movie|auto-global|" + normNumber
	}
}

func actorScrapeCacheKey(displayName string) string {
	return "actor|" + strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(displayName)), " "))
}

func cloneMetadataForMovie(md scraper.Metadata, movieID string) scraper.Metadata {
	out := md
	out.MovieID = movieID
	if md.Actors != nil {
		out.Actors = append([]string(nil), md.Actors...)
	}
	if md.Tags != nil {
		out.Tags = append([]string(nil), md.Tags...)
	}
	if md.PreviewImages != nil {
		out.PreviewImages = append([]string(nil), md.PreviewImages...)
	}
	if md.AssetSources != nil {
		out.AssetSources = maps.Clone(md.AssetSources)
	}
	return out
}

func (s *Service) effectiveMoviePositiveCacheTTL() time.Duration {
	if s.moviePositiveCacheTTL > 0 {
		return s.moviePositiveCacheTTL
	}
	return defaultMoviePositiveCacheTTL
}

func (s *Service) effectiveMovieNegativeCacheTTL() time.Duration {
	if s.movieNegativeCacheTTL > 0 {
		return s.movieNegativeCacheTTL
	}
	return defaultMovieNegativeCacheTTL
}

func (s *Service) effectiveActorPositiveCacheTTL() time.Duration {
	if s.actorPositiveCacheTTL > 0 {
		return s.actorPositiveCacheTTL
	}
	return defaultActorPositiveCacheTTL
}

func (s *Service) effectiveActorNegativeCacheTTL() time.Duration {
	if s.actorNegativeCacheTTL > 0 {
		return s.actorNegativeCacheTTL
	}
	return defaultActorNegativeCacheTTL
}

func (s *Service) getMovieCacheEntry(key string) (cacheEntry[scraper.Metadata], bool) {
	now := s.nowTime()
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.movieCache == nil {
		var zero cacheEntry[scraper.Metadata]
		return zero, false
	}
	return s.movieCache.get(key, now)
}

func (s *Service) setMovieCacheEntry(key string, entry cacheEntry[scraper.Metadata]) {
	now := s.nowTime()
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.movieCache == nil {
		s.movieCache = newTTLCache[scraper.Metadata](defaultScraperCacheMaxSize)
	}
	s.movieCache.set(key, entry, now)
}

func (s *Service) getActorCacheEntry(key string) (cacheEntry[scraper.ActorProfile], bool) {
	now := s.nowTime()
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.actorCache == nil {
		var zero cacheEntry[scraper.ActorProfile]
		return zero, false
	}
	return s.actorCache.get(key, now)
}

func (s *Service) setActorCacheEntry(key string, entry cacheEntry[scraper.ActorProfile]) {
	now := s.nowTime()
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.actorCache == nil {
		s.actorCache = newTTLCache[scraper.ActorProfile](defaultScraperCacheMaxSize)
	}
	s.actorCache.set(key, entry, now)
}
