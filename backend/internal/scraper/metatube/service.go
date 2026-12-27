// Package metatube implements the scraper.Service interface via the metatube-sdk-go engine, with provider health tracking and FC2-specific routing.
package metatube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/metatube-community/metatube-sdk-go/collection/sets"
	"github.com/metatube-community/metatube-sdk-go/collection/slices"
	"github.com/metatube-community/metatube-sdk-go/common/comparer"
	mtnum "github.com/metatube-community/metatube-sdk-go/common/number"
	"github.com/metatube-community/metatube-sdk-go/database"
	"github.com/metatube-community/metatube-sdk-go/engine"
	"github.com/metatube-community/metatube-sdk-go/engine/providerid"
	"github.com/metatube-community/metatube-sdk-go/model"
	"go.uber.org/zap"
	"gorm.io/datatypes"
	gormlog "gorm.io/gorm/logger"

	"curated-backend/internal/library/moviecode"
	"curated-backend/internal/scraper"
	fc2source "curated-backend/internal/scraper/fc2"
)

// fc2MovieProviderNames is the bounded automatic FC2 field-priority order.
var fc2MovieProviderNames = []string{"fc2hub", "FC2", "PPVDataBank", "JavDB"}

// providerHealthProbeKeyword is the search term used to verify a provider responds successfully.
// SSIS is one of the most widely available JAV labels across nearly all adult metadata providers.
const providerHealthProbeKeyword = "SSIS"

// providerHealthMaxLatencyMs: health probe round-trip above this is reported as fail (not merely slow).
const providerHealthMaxLatencyMs int64 = 5000

// isFC2MovieProviderName 判断来源是否支持精确 FC2 查询。
func isFC2MovieProviderName(name string) bool { return fc2source.Supports(strings.TrimSpace(name)) }

// Service wraps the metatube-sdk-go engine for movie and actor scraping, with runtime provider health tracking.
type Service struct {
	logger                *zap.Logger
	engine                *engine.Engine
	healthMu              sync.RWMutex
	health                map[string]ProviderRuntimeHealth
	cacheMu               sync.Mutex
	movieCache            *ttlCache[scraper.Metadata]
	actorCache            *ttlCache[scraper.ActorProfile]
	movieFlight           flightGroup[scraper.Metadata]
	actorFlight           flightGroup[scraper.ActorProfile]
	now                   func() time.Time
	providerNames         func() []string
	providerPriority      func(string) float64
	hasSDKProvider        func(string) bool
	fc2Lookup             func(context.Context, string, string, string) (scraper.Metadata, error)
	fc2Health             func(context.Context, string) error
	movieSearch           func(string, string, bool) ([]*model.MovieSearchResult, error)
	movieInfo             func(providerid.ProviderID, bool) (*model.MovieInfo, error)
	actorSearch           func(string, bool) ([]*model.ActorSearchResult, error)
	actorInfo             func(providerid.ProviderID, bool) (*model.ActorInfo, error)
	autoMaxProviders      int
	autoRaceConcurrency   int
	moviePositiveCacheTTL time.Duration
	movieNegativeCacheTTL time.Duration
	actorPositiveCacheTTL time.Duration
	actorNegativeCacheTTL time.Duration
}

// ProviderRuntimeHealth tracks the outcome of recent provider health probes for cooldown decisions.
type ProviderRuntimeHealth struct {
	LastOKAt            string
	LastFailAt          string
	ConsecutiveFailures int
	AvgLatencyMs        int64
	CooldownUntil       string
	ErrorCategory       string
}

// NewService initializes the metatube engine with an in-memory SQLite database and runs auto-migration.
func NewService(logger *zap.Logger, requestTimeout time.Duration) (*Service, error) {
	if requestTimeout <= 0 {
		requestTimeout = 45 * time.Second
	}

	db, err := database.Open(&database.Config{
		DSN:                  "",
		DisableAutomaticPing: true,
		// SDK defaults print every SQL statement (including bound values) to stdout.
		LogLevel: gormlog.Silent,
	})
	if err != nil {
		return nil, fmt.Errorf("metatube database open: %w", err)
	}

	eng := engine.New(db, engine.WithRequestTimeout(requestTimeout))
	if err := eng.DBAutoMigrate(true); err != nil {
		return nil, fmt.Errorf("metatube schema migrate: %w", err)
	}

	fc2Client := fc2source.NewClient(requestTimeout)
	return &Service{
		logger:      logger,
		engine:      eng,
		health:      make(map[string]ProviderRuntimeHealth),
		fc2Lookup:   fc2Client.Lookup,
		fc2Health:   fc2Client.CheckHealth,
		movieSearch: eng.SearchMovie,
		movieInfo:   eng.GetMovieInfoByProviderID,
		actorSearch: eng.SearchActorAll,
		actorInfo:   eng.GetActorInfoByProviderID,
	}, nil
}

// Engine returns the underlying metatube engine for direct access (e.g. asset downloading).
func (s *Service) Engine() *engine.Engine {
	return s.engine
}

// ListMovieProviderNames 合并 SDK 来源与独立 FC2 适配器名称，供设置单独选择。
func (s *Service) ListMovieProviderNames() []string {
	m := s.engine.GetMovieProviders()
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	for _, name := range fc2MovieProviderNames {
		if _, exists := m[name]; !exists {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ProviderRuntimeHealth returns the cached health snapshot for a named provider.
func (s *Service) ProviderRuntimeHealth(name string) ProviderRuntimeHealth {
	s.healthMu.RLock()
	defer s.healthMu.RUnlock()
	return s.health[strings.TrimSpace(name)]
}

// PreferredMovieProviderChain returns an ordered provider list for the given strategy (e.g. "auto-cn-friendly").
func (s *Service) PreferredMovieProviderChain(strategy string) []string {
	all := s.ListMovieProviderNames()
	if len(all) == 0 {
		return nil
	}
	index := make(map[string]string, len(all))
	for _, name := range all {
		index[strings.ToLower(strings.TrimSpace(name))] = name
	}
	var preferred []string
	switch strings.TrimSpace(strings.ToLower(strategy)) {
	case "auto-cn-friendly":
		for _, candidate := range []string{"JavBus", "JavDB", "DMM", "Fanza", "MGStage", "Prestige", "FC2", "fc2hub"} {
			if resolved, ok := index[strings.ToLower(candidate)]; ok {
				// 普通影片只加入 SDK 已注册来源；FC2 自动模式另用完整专用链。
				if _, err := s.engine.GetMovieProviderByName(resolved); err == nil {
					preferred = append(preferred, resolved)
				}
			}
		}
	default:
		return nil
	}
	if len(preferred) == 0 {
		return nil
	}
	return preferred
}

// exactMovieSearchResult prevents a blocked or fuzzy provider response from
// applying another title's metadata to the requested catalog number.
func exactMovieSearchResult(number string, results []*model.MovieSearchResult) *model.MovieSearchResult {
	for _, result := range results {
		if result == nil || !result.IsValid() {
			continue
		}
		if movieNumbersMatch(number, result.Number) {
			return result
		}
	}
	return nil
}

func movieNumbersMatch(wanted, candidate string) bool {
	wantedNorm := normalizeAlnumNumber(wanted)
	candidateNorm := normalizeAlnumNumber(candidate)
	return wantedNorm != "" && candidateNorm != "" &&
		(wantedNorm == candidateNorm || comparer.Compare(strings.TrimSpace(wanted), strings.TrimSpace(candidate)) >= 0.99)
}

// rankMovieSearchResults dedupes and sorts like engine.SearchMovieAll post-processing.
func (s *Service) rankMovieSearchResults(keyword string, results []*model.MovieSearchResult) []*model.MovieSearchResult {
	msr := sets.NewOrderedSetWithHash(func(v *model.MovieSearchResult) string { // 仅对已验证结果生成去重键。
		return v.Provider + v.ID
	})
	for _, result := range results {
		if result != nil && result.IsValid() {
			msr.Add(result)
		}
	}
	out := msr.AsSlice()
	ps := new(slices.WeightedSlice[*model.MovieSearchResult, float64])
	for _, result := range out {
		if result == nil || !result.IsValid() {
			continue
		}
		if mtnum.IsFC2(keyword) && isFC2MovieProviderName(result.Provider) {
			for index, name := range fc2MovieProviderNames {
				if result.Provider == name {
					ps.Append(result, float64(1000-index))
					break
				}
			}
			continue
		}
		if _, err := s.engine.GetMovieProviderByName(result.Provider); err != nil {
			continue
		}
		priority := comparer.Compare(keyword, result.Number) * s.engine.MustGetMovieProviderByName(result.Provider).Priority()
		ps.Append(result, priority)
	}
	return ps.SortFunc(sort.Stable).Slice()
}

// Scrape fetches movie metadata via a provider chain, single provider, or bounded auto-global race depending on options and FC2 detection.
func (s *Service) Scrape(ctx context.Context, movieID string, number string, opts scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	select {
	case <-ctx.Done():
		return scraper.Metadata{}, ctx.Err()
	default:
	}

	explicitSingle := len(opts.ProviderChain) == 0 && strings.TrimSpace(opts.Provider) != ""
	cacheKey := movieScrapeCacheKey(number, opts)
	if entry, ok := s.getMovieCacheEntry(cacheKey); ok {
		if !entry.negative {
			return cloneMetadataForMovie(entry.val, movieID), nil
		}
		if !explicitSingle {
			return scraper.Metadata{}, entry.err
		}
	}

	result, err := s.movieFlight.Do(ctx, cacheKey, func(flightCtx context.Context) (scraper.Metadata, error) {
		if entry, ok := s.getMovieCacheEntry(cacheKey); ok {
			if !entry.negative {
				return cloneMetadataForMovie(entry.val, movieID), nil
			}
			if !explicitSingle {
				return scraper.Metadata{}, entry.err
			}
		}
		md, scrapeErr := s.scrapeUncached(flightCtx, movieID, number, opts, explicitSingle)
		now := s.nowTime()
		if scrapeErr == nil {
			s.setMovieCacheEntry(cacheKey, cacheEntry[scraper.Metadata]{
				val:       cloneMetadataForMovie(md, ""),
				expiresAt: now.Add(s.effectiveMoviePositiveCacheTTL()),
			})
			return md, nil
		}
		if isDefinitiveEmptyError(scrapeErr) {
			s.setMovieCacheEntry(cacheKey, cacheEntry[scraper.Metadata]{
				err:       scrapeErr,
				negative:  true,
				expiresAt: now.Add(s.effectiveMovieNegativeCacheTTL()),
			})
		}
		return scraper.Metadata{}, scrapeErr
	})
	if err != nil {
		return scraper.Metadata{}, err
	}
	return cloneMetadataForMovie(result, movieID), nil
}

func (s *Service) scrapeUncached(ctx context.Context, movieID string, number string, opts scraper.MovieScrapeOptions, explicitSingle bool) (scraper.Metadata, error) {
	isFC2 := mtnum.IsFC2(mtnum.Trim(number))
	if isFC2 {
		return s.scrapeFC2(ctx, movieID, number, opts)
	}

	// Determine provider chain to use
	chain := s.resolveProviderChain(opts, isFC2)
	hasChain := len(chain) > 0
	if hasChain && opts.Automatic {
		chain = s.sortProvidersByHealth(chain)
	}

	// Log scraping strategy
	if hasChain {
		s.logInfo("scraping metadata with provider chain",
			zap.String("number", number),
			zap.String("movieId", movieID),
			zap.Strings("chain", chain),
			zap.Bool("fc2", isFC2),
		)
	} else {
		s.logInfo("scraping metadata", zap.String("number", number), zap.String("movieId", movieID), zap.String("metadataProvider", "auto"))
	}

	// Try providers in sequence if chain is specified
	if hasChain {
		return s.scrapeWithChain(ctx, movieID, number, chain, !explicitSingle)
	}

	// Fall back to bounded auto-global race or single provider
	return s.scrapeSingleOrAuto(ctx, movieID, number, opts.Provider, isFC2)
}

// resolveProviderChain determines the effective provider chain from options and FC2 status.
func (s *Service) resolveProviderChain(opts scraper.MovieScrapeOptions, isFC2 bool) []string {
	// Clean and filter chain
	var chain []string
	for _, p := range opts.ProviderChain {
		if name := strings.TrimSpace(p); name != "" {
			chain = append(chain, name)
		}
	}

	if len(chain) == 0 {
		// Fall back to single provider if specified
		if single := strings.TrimSpace(opts.Provider); single != "" {
			chain = []string{single}
		}
	}

	// For FC2 content, filter to FC2-only providers
	if isFC2 && len(chain) > 0 {
		var fc2Chain []string
		for _, name := range chain {
			if isFC2MovieProviderName(name) {
				fc2Chain = append(fc2Chain, name)
			}
		}
		if len(fc2Chain) == 0 {
			// Chain has no FC2 providers, ignore chain and use default FC2 providers
			return nil
		}
		return fc2Chain
	}

	return chain
}

// scrapeWithChain tries each provider in the chain sequentially until one succeeds.
func (s *Service) scrapeWithChain(ctx context.Context, movieID, number string, chain []string, allowCooldownSkip bool) (scraper.Metadata, error) {
	var failures []error
	for i, providerName := range chain {
		select {
		case <-ctx.Done():
			return scraper.Metadata{}, ctx.Err()
		default:
		}

		if !s.hasRegisteredSDKProvider(providerName) {
			if isFC2MovieProviderName(providerName) {
				failures = append(failures, fmt.Errorf("provider %q currently supports FC2 metadata only", providerName))
			} else {
				failures = append(failures, fmt.Errorf("unknown provider %q", providerName))
			}
			s.logWarn("skipping unknown provider in chain",
				zap.String("provider", providerName),
				zap.Int("index", i),
			)
			continue
		}

		if allowCooldownSkip {
			if inCooldown, until := s.isProviderInCooldown(providerName); inCooldown {
				failures = append(failures, fmt.Errorf("%s skipped: provider cooldown until %s", providerName, until.Format(time.RFC3339)))
				s.logInfo("skipping cooled-down provider in chain",
					zap.String("number", number),
					zap.String("provider", providerName),
					zap.String("cooldownUntil", until.Format(time.RFC3339)),
				)
				continue
			}
		}

		s.logInfo("trying provider in chain",
			zap.String("number", number),
			zap.String("provider", providerName),
			zap.Int("index", i),
			zap.Int("total", len(chain)),
		)

		start := s.nowTime()
		results, err := s.searchMovie(number, providerName, false)
		latency := s.nowTime().Sub(start).Milliseconds()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s search failed: %w", providerName, err))
			s.recordProviderFailure(providerName, latency, err)
			s.logWarn("search failed in chain",
				zap.String("number", number),
				zap.String("provider", providerName),
				zap.Error(err),
			)
			continue
		}

		first := exactMovieSearchResult(number, results)
		if first == nil {
			emptyErr := newProviderEmptyError(providerName, fmt.Sprintf("no results from %s for %s (exact match required)", providerName, number))
			failures = append(failures, emptyErr)
			s.recordProviderFailure(providerName, latency, emptyErr)
			s.logWarn("no results from provider in chain",
				zap.String("number", number),
				zap.String("provider", providerName),
			)
			continue
		}
		// Found a valid result
		s.logInfo("search result selected from chain",
			zap.String("number", number),
			zap.String("provider", first.Provider),
			zap.String("providerMovieId", first.ID),
			zap.String("title", first.Title),
			zap.Int("tried", i+1),
		)

		metadata, err := s.fetchMovieInfo(ctx, movieID, number, first)
		latency = s.nowTime().Sub(start).Milliseconds()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s detail failed: %w", providerName, err))
			s.recordProviderFailure(providerName, latency, err)
			s.logWarn("detail failed in provider chain", zap.String("number", number), zap.String("provider", providerName), zap.Error(err))
			continue
		}
		s.recordProviderSuccess(providerName, latency)
		return metadata, nil
	}

	// All providers in chain failed
	return scraper.Metadata{}, fmt.Errorf("all providers in chain failed for %s: %w", number, errors.Join(failures...))
}

// scrapeSingleOrAuto handles single provider or bounded automatic racing.
func (s *Service) scrapeSingleOrAuto(ctx context.Context, movieID, number, prefer string, isFC2 bool) (scraper.Metadata, error) {
	if prefer == "" && !isFC2 {
		return s.scrapeAutoGlobal(ctx, movieID, number)
	}

	var (
		results []*model.MovieSearchResult
		err     error
	)
	if prefer != "" {
		if !s.hasRegisteredSDKProvider(prefer) {
			return scraper.Metadata{}, fmt.Errorf("unknown movie metadata provider %q", prefer)
		}
		start := s.nowTime()
		results, err = s.searchMovie(number, prefer, false)
		latency := s.nowTime().Sub(start).Milliseconds()
		if err != nil {
			s.recordProviderFailure(prefer, latency, err)
			return scraper.Metadata{}, fmt.Errorf("search failed for %s on provider %q: %w", number, prefer, err)
		}
	} else {
		results, err = s.searchMovieFC2Providers(ctx, number)
		if err != nil {
			return scraper.Metadata{}, fmt.Errorf("search failed for %s: %w", number, err)
		}
	}

	first := exactMovieSearchResult(number, results)
	if first == nil {
		if prefer != "" {
			return scraper.Metadata{}, newProviderEmptyError(prefer, fmt.Sprintf("no results found for %s on metadata provider %q (exact match required; try automatic provider selection in settings)", number, prefer))
		}
		return scraper.Metadata{}, newProviderEmptyError("", fmt.Sprintf("no results found for %s (exact match required)", number))
	}
	s.logInfo("search result selected",
		zap.String("number", number),
		zap.String("provider", first.Provider),
		zap.String("providerMovieId", first.ID),
		zap.String("title", first.Title),
		zap.Int("totalResults", len(results)),
	)

	var detailErrors []error
	for _, result := range results {
		if result == nil || !result.IsValid() {
			continue
		}
		start := s.nowTime()
		metadata, detailErr := s.fetchMovieInfo(ctx, movieID, number, result)
		if detailErr == nil {
			s.recordProviderSuccess(result.Provider, s.nowTime().Sub(start).Milliseconds())
			return metadata, nil
		}
		s.recordProviderFailure(result.Provider, s.nowTime().Sub(start).Milliseconds(), detailErr)
		detailErrors = append(detailErrors, fmt.Errorf("%s detail failed: %w", result.Provider, detailErr))
		if err := ctx.Err(); err != nil {
			return scraper.Metadata{}, err
		}
	}
	return scraper.Metadata{}, errors.Join(detailErrors...)
}

// effectivePosterURLs merges Metatube's detail and search-result poster fields.
// Some providers replace a missing detail thumb with the wide cover even though
// the search result still contains the distinct portrait card poster.
func effectivePosterURLs(info *model.MovieInfo, result *model.MovieSearchResult) (coverURL, thumbURL string) {
	if info == nil {
		return "", ""
	}
	firstNonEmpty := func(values ...string) string {
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" {
				return value
			}
		}
		return ""
	}

	searchCover, searchThumb := "", ""
	if result != nil {
		searchCover = result.CoverURL
		searchThumb = result.ThumbURL
	}
	cover := firstNonEmpty(info.CoverURL, info.BigCoverURL, searchCover)

	thumbCandidates := []string{info.ThumbURL, info.BigThumbURL, searchThumb}
	thumb := ""
	for _, candidate := range thumbCandidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if thumb == "" {
			thumb = candidate
		}
		if cover == "" || candidate != cover {
			thumb = candidate
			break
		}
	}

	switch {
	case thumb == "" && cover != "":
		thumb = cover
	case cover == "" && thumb != "":
		cover = thumb
	}
	return cover, thumb
}

// fetchMovieInfo fetches detailed movie info from a search result.
func (s *Service) fetchMovieInfo(ctx context.Context, movieID, number string, result *model.MovieSearchResult, exact ...bool) (scraper.Metadata, error) {
	if result == nil || !result.IsValid() {
		return scraper.Metadata{}, fmt.Errorf("invalid search result for %s", number)
	}
	pid, err := providerid.New(result.Provider, result.ID)
	if err != nil {
		return scraper.Metadata{}, fmt.Errorf("invalid provider result for %s: provider=%s id=%s: %w", number, result.Provider, result.ID, err)
	}

	select {
	case <-ctx.Done():
		return scraper.Metadata{}, ctx.Err()
	default:
	}

	info, err := s.movieInfo(pid, true)
	if err != nil {
		return scraper.Metadata{}, fmt.Errorf("get movie info failed for %s (provider=%s): %w", number, result.Provider, err)
	}
	if info == nil || strings.TrimSpace(info.Title) == "" {
		return scraper.Metadata{}, fmt.Errorf("invalid movie detail for %s (provider=%s): missing title", number, result.Provider)
	}

	if len(exact) > 0 && exact[0] {
		_, wanted, e1 := moviecode.WishlistIdentity(number)
		_, actual, e2 := moviecode.WishlistIdentity(info.Number)
		if e1 != nil || e2 != nil || wanted != actual {
			return scraper.Metadata{}, fmt.Errorf("WISHLIST_IDENTITY_MISMATCH")
		}
	}
	coverURL, thumbURL := effectivePosterURLs(info, result)
	s.logger.Info("metadata fetched",
		zap.String("number", number),
		zap.String("title", info.Title),
		zap.String("maker", info.Maker),
		zap.Int("actors", len(info.Actors)),
		zap.Int("genres", len(info.Genres)),
		zap.Int("previewImages", len(info.PreviewImages)),
		zap.String("coverURL", coverURL),
		zap.String("thumbURL", thumbURL),
	)

	return scraper.Metadata{
		MovieID:         movieID,
		Number:          number,
		Title:           info.Title,
		Summary:         info.Summary,
		Provider:        info.Provider,
		Homepage:        info.Homepage,
		Director:        info.Director,
		Studio:          info.Maker,
		Label:           info.Label,
		Series:          info.Series,
		Actors:          cleanStrings(info.Actors),
		Tags:            cleanStrings(info.Genres),
		RuntimeMinutes:  info.Runtime,
		Rating:          info.Score,
		ReleaseDate:     formatReleaseDate(info.ReleaseDate),
		CoverURL:        coverURL,
		ThumbURL:        thumbURL,
		PreviewVideoURL: info.PreviewVideoURL,
		PreviewImages:   cleanStrings(info.PreviewImages),
	}, nil
}

// ScrapeActor fetches actor profile metadata, trying multiple search keyword variations to improve match rates.
func (s *Service) ScrapeActor(ctx context.Context, displayName string) (scraper.ActorProfile, error) {
	out := scraper.ActorProfile{DisplayName: strings.TrimSpace(displayName)}
	if out.DisplayName == "" {
		return out, fmt.Errorf("empty actor name")
	}

	select {
	case <-ctx.Done():
		return out, ctx.Err()
	default:
	}

	cacheKey := actorScrapeCacheKey(out.DisplayName)
	if entry, ok := s.getActorCacheEntry(cacheKey); ok {
		if !entry.negative {
			prof := entry.val
			prof.DisplayName = out.DisplayName
			return prof, nil
		}
		return out, entry.err
	}

	prof, err := s.actorFlight.Do(ctx, cacheKey, func(flightCtx context.Context) (scraper.ActorProfile, error) {
		if entry, ok := s.getActorCacheEntry(cacheKey); ok {
			if !entry.negative {
				return entry.val, nil
			}
			return scraper.ActorProfile{}, entry.err
		}
		fetched, scrapeErr := s.scrapeActorUncached(flightCtx, out.DisplayName)
		now := s.nowTime()
		if scrapeErr == nil {
			s.setActorCacheEntry(cacheKey, cacheEntry[scraper.ActorProfile]{
				val:       fetched,
				expiresAt: now.Add(s.effectiveActorPositiveCacheTTL()),
			})
			return fetched, nil
		}
		if isDefinitiveEmptyError(scrapeErr) {
			s.setActorCacheEntry(cacheKey, cacheEntry[scraper.ActorProfile]{
				err:       scrapeErr,
				negative:  true,
				expiresAt: now.Add(s.effectiveActorNegativeCacheTTL()),
			})
		}
		return scraper.ActorProfile{}, scrapeErr
	})
	if err != nil {
		return out, err
	}
	prof.DisplayName = out.DisplayName
	return prof, nil
}

func (s *Service) scrapeActorUncached(ctx context.Context, displayName string) (scraper.ActorProfile, error) {
	out := scraper.ActorProfile{DisplayName: strings.TrimSpace(displayName)}
	searchFn := s.actorSearch
	if searchFn == nil && s.engine != nil {
		searchFn = s.engine.SearchActorAll
	}
	infoFn := s.actorInfo
	if infoFn == nil && s.engine != nil {
		infoFn = s.engine.GetActorInfoByProviderID
	}
	if searchFn == nil || infoFn == nil {
		return out, fmt.Errorf("actor metadata engine unavailable")
	}

	var (
		results []*model.ActorSearchResult
		lastErr error
	)
	for _, kw := range actorSearchKeywords(out.DisplayName) {
		rs, err := searchFn(kw, true)
		if err != nil {
			lastErr = err
			s.logInfo("actor search keyword skipped",
				zap.String("displayName", out.DisplayName),
				zap.String("keyword", kw),
				zap.Error(err),
			)
			continue
		}
		if len(rs) > 0 {
			results = rs
			s.logInfo("actor search hit",
				zap.String("displayName", out.DisplayName),
				zap.String("keyword", kw),
				zap.Int("results", len(rs)),
			)
			break
		}
	}
	if len(results) == 0 {
		if lastErr != nil {
			return out, fmt.Errorf("actor search failed for %q: %w", out.DisplayName, lastErr)
		}
		return out, newProviderEmptyError("", fmt.Sprintf("no actor search results for %q", out.DisplayName))
	}

	best := pickBestActorSearchResult(results, out.DisplayName)
	if best == nil {
		return out, newProviderEmptyError("", fmt.Sprintf("no valid actor search results for %q", out.DisplayName))
	}
	pid, err := providerid.New(best.Provider, best.ID)
	if err != nil {
		return out, fmt.Errorf("invalid actor provider result for %q: provider=%s id=%s: %w", out.DisplayName, best.Provider, best.ID, err)
	}

	select {
	case <-ctx.Done():
		return out, ctx.Err()
	default:
	}

	// lazy=false avoids treating cached stale actor_metadata as valid results, preventing missed live fetches and Gfriends avatar injection.
	info, err := infoFn(pid, false)
	if err != nil {
		return out, fmt.Errorf("get actor info failed for %q (provider=%s): %w", out.DisplayName, best.Provider, err)
	}

	s.logInfo("actor metadata fetched",
		zap.String("displayName", out.DisplayName),
		zap.String("provider", info.Provider),
		zap.String("providerActorId", info.ID),
		zap.Int("images", len(info.Images)),
	)

	var avatar string
	for _, u := range info.Images {
		u = strings.TrimSpace(u)
		if u != "" {
			avatar = u
			break
		}
	}

	return scraper.ActorProfile{
		DisplayName:     out.DisplayName,
		AvatarURL:       avatar,
		Summary:         strings.TrimSpace(info.Summary),
		Homepage:        strings.TrimSpace(info.Homepage),
		Provider:        strings.TrimSpace(info.Provider),
		ProviderActorID: strings.TrimSpace(info.ID),
		Height:          info.Height,
		Birthday:        actorBirthdayString(info.Birthday),
	}, nil
}

// actorSearchKeywords generates variant spellings of the name to improve match rates against scraped metadata (handles space, full-width space, etc.).
func actorSearchKeywords(displayName string) []string {
	s := strings.TrimSpace(displayName)
	if s == "" {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	add(s)
	norm := strings.Join(strings.Fields(s), " ")
	add(norm)
	noSpace := strings.ReplaceAll(s, " ", "")
	noSpace = strings.ReplaceAll(noSpace, "\u3000", "")
	add(noSpace)
	return out
}

func pickBestActorSearchResult(results []*model.ActorSearchResult, displayName string) *model.ActorSearchResult {
	var best *model.ActorSearchResult
	bestScore := -1.0
	for _, r := range results {
		if r == nil || !r.IsValid() {
			continue
		}
		sc := comparer.Compare(strings.TrimSpace(r.Name), displayName)
		if best == nil || sc > bestScore {
			best = r
			bestScore = sc
		}
	}
	return best
}

func actorBirthdayString(d datatypes.Date) string {
	t := time.Time(d)
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

// formatReleaseDate normalizes a Metatube datatypes.Date (backed by time.Time) into a UTC calendar day YYYY-MM-DD.
// Using fmt.Sprint would produce strings like "2006-01-02 00:00:00 +0000 UTC", which get misinterpreted as "wrong date" in storage and UI.
func formatReleaseDate(value any) string {
	switch v := value.(type) {
	case datatypes.Date:
		return releaseDateFromTime(time.Time(v))
	case time.Time:
		return releaseDateFromTime(v)
	default:
		s := strings.TrimSpace(fmt.Sprint(value))
		if s == "" || strings.HasPrefix(s, "0001-01-01") {
			return ""
		}
		// Handle legacy or edge-case values that already have a "YYYY-MM-DD ..." prefix
		if i := strings.IndexByte(s, ' '); i == 10 {
			head := s[:i]
			if _, err := time.Parse("2006-01-02", head); err == nil {
				return head
			}
		}
		if len(s) == 10 {
			if _, err := time.Parse("2006-01-02", s); err == nil {
				return s
			}
		}
		return s
	}
}

func releaseDateFromTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func cleanStrings(values []string) []string {
	cleaned := make([]string, 0, len(values))
	seen := make(map[string]struct{})

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		cleaned = append(cleaned, value)
	}

	return cleaned
}

// ListProviders returns sorted Metatube movie provider names.
func (s *Service) ListProviders() []string {
	return s.ListMovieProviderNames()
}

// isTransientHealthProbeErr matches errors that often succeed on retry (e.g. AVBASE GetBuildID GET https://www.avbase.net/).
func isTransientHealthProbeErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "timeout") && strings.Contains(msg, "client")
}

// CheckProviderHealth pings a single provider and returns its health status.
// It performs a lightweight search to verify the provider is responsive.
func (s *Service) CheckProviderHealth(ctx context.Context, name string) (status string, latencyMs int64, err error) {
	start := time.Now()
	if isFC2MovieProviderName(name) {
		err := s.fc2Health(ctx, name)
		latency := time.Since(start).Milliseconds()
		if err != nil {
			s.recordProviderFailure(name, latency, err)
			return "fail", latency, err
		}
		s.recordProviderSuccess(name, latency)
		return "ok", latency, nil
	}

	_, err = s.engine.GetMovieProviderByName(name)
	if err != nil {
		return "fail", time.Since(start).Milliseconds(), fmt.Errorf("provider not found: %w", err)
	}

	// Use a lightweight search to check provider health.
	// Search for a known popular ID that should exist on most providers.
	testKeyword := providerHealthProbeKeyword

	const maxAttempts = 3
	var results []*model.MovieSearchResult
	var searchErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "fail", time.Since(start).Milliseconds(), ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
		results, searchErr = s.engine.SearchMovie(testKeyword, name, false)
		if searchErr == nil {
			break
		}
		if !isTransientHealthProbeErr(searchErr) || attempt == maxAttempts-1 {
			break
		}
	}
	latency := time.Since(start).Milliseconds()

	if searchErr != nil {
		s.recordProviderFailure(name, latency, searchErr)
		return "fail", latency, searchErr
	}

	if latency > providerHealthMaxLatencyMs {
		err = fmt.Errorf("latency %dms exceeds %dms threshold", latency, providerHealthMaxLatencyMs)
		s.recordProviderFailure(name, latency, err)
		return "fail", latency, err
	}

	// If we got any valid results, consider the provider healthy
	if len(results) > 0 {
		s.recordProviderSuccess(name, latency)
		return "ok", latency, nil
	}

	// No results but no error - provider is responsive but maybe the test keyword returned nothing
	s.recordProviderSuccess(name, latency)
	return "ok", latency, nil
}

func (s *Service) recordProviderSuccess(name string, latencyMs int64) {
	now := s.nowTime().UTC().Format(time.RFC3339)
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	if s.health == nil {
		s.health = make(map[string]ProviderRuntimeHealth)
	}
	cur := s.health[name]
	cur.LastOKAt = now
	cur.ErrorCategory = ""
	cur.CooldownUntil = ""
	cur.ConsecutiveFailures = 0
	if cur.AvgLatencyMs <= 0 {
		cur.AvgLatencyMs = latencyMs
	} else {
		cur.AvgLatencyMs = (cur.AvgLatencyMs*3 + latencyMs) / 4
	}
	s.health[name] = cur
}

func (s *Service) recordProviderFailure(name string, latencyMs int64, err error) {
	nowTime := s.nowTime().UTC()
	now := nowTime.Format(time.RFC3339)
	category := classifyProviderError(err)
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	if s.health == nil {
		s.health = make(map[string]ProviderRuntimeHealth)
	}
	cur := s.health[name]
	cur.LastFailAt = now
	cur.ErrorCategory = category
	if cur.AvgLatencyMs <= 0 {
		cur.AvgLatencyMs = latencyMs
	} else {
		cur.AvgLatencyMs = (cur.AvgLatencyMs*3 + latencyMs) / 4
	}
	// Empty search responses mean the provider answered normally; do not trip cooldown for obscure codes.
	if category != "provider_empty_result" {
		cur.ConsecutiveFailures++
		if cur.ConsecutiveFailures >= 3 {
			cur.CooldownUntil = nowTime.Add(providerCooldownDuration).Format(time.RFC3339)
		}
	}
	s.health[name] = cur
}

// classifyProviderError 优先保留访问阻断与网络错误，避免多源错误中的空结果掩盖它们。
func classifyProviderError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "forbidden"), strings.Contains(msg, "hotlink"):
		return "hotlink_denied"
	case strings.Contains(msg, "timeout"):
		return "connect_timeout"
	case strings.Contains(msg, "tls"):
		return "tls_failure"
	case strings.Contains(msg, "region"), strings.Contains(msg, "geo"), strings.Contains(msg, "restricted"):
		return "region_restricted"
	case strings.Contains(msg, "lookup "), strings.Contains(msg, "no such host"):
		return "dns_failure"
	case strings.Contains(msg, "no results"):
		return "provider_empty_result"
	default:
		return "provider_invalid_content"
	}
}
