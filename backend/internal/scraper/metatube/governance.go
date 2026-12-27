package metatube

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/metatube-community/metatube-sdk-go/common/comparer"
	"github.com/metatube-community/metatube-sdk-go/model"
	"go.uber.org/zap"

	"curated-backend/internal/scraper"
)

const (
	defaultAutoGlobalMaxProviders = 6
	defaultAutoGlobalConcurrency  = 3
	providerCooldownDuration      = 10 * time.Minute
)

// defaultAutoGlobalPreferredOrder lists high-coverage providers tried before tail providers.
var defaultAutoGlobalPreferredOrder = []string{
	"JavBus", "DMM", "Fanza", "JavDB", "MGStage", "JAV321",
	"AVBASE", "Prestige", "SOD", "JavTrailers", "Gcolle",
	"Heyzo", "Caribbeancom", "TokyoHot", "1Pondo",
}

func (s *Service) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) logWarn(msg string, fields ...zap.Field) {
	if s != nil && s.logger != nil {
		s.logger.Warn(msg, fields...)
	}
}

func (s *Service) logInfo(msg string, fields ...zap.Field) {
	if s != nil && s.logger != nil {
		s.logger.Info(msg, fields...)
	}
}

func (s *Service) effectiveAutoMaxProviders() int {
	if s != nil && s.autoMaxProviders > 0 {
		return s.autoMaxProviders
	}
	return defaultAutoGlobalMaxProviders
}

func (s *Service) effectiveAutoRaceConcurrency() int {
	if s != nil && s.autoRaceConcurrency > 0 {
		return s.autoRaceConcurrency
	}
	return defaultAutoGlobalConcurrency
}

func (s *Service) hasRegisteredSDKProvider(name string) bool {
	if s.hasSDKProvider != nil {
		return s.hasSDKProvider(name)
	}
	if s.engine == nil {
		return false
	}
	_, err := s.engine.GetMovieProviderByName(name)
	return err == nil
}

func (s *Service) listSDKMovieProviderNames() []string {
	if s.providerNames != nil {
		raw := s.providerNames()
		out := append([]string(nil), raw...)
		sort.Strings(out)
		return out
	}
	if s.engine == nil {
		return nil
	}
	m := s.engine.GetMovieProviders()
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (s *Service) movieProviderPriority(name string) float64 {
	if s.providerPriority != nil {
		return s.providerPriority(name)
	}
	if s.engine == nil {
		return 0
	}
	p, err := s.engine.GetMovieProviderByName(name)
	if err != nil || p == nil {
		return 0
	}
	return p.Priority()
}

func (s *Service) searchMovie(number, provider string, fallback bool) ([]*model.MovieSearchResult, error) {
	if s.movieSearch != nil {
		return s.movieSearch(number, provider, fallback)
	}
	if s.engine == nil {
		return nil, fmt.Errorf("metadata engine unavailable")
	}
	return s.engine.SearchMovie(number, provider, fallback)
}

func (s *Service) isProviderInCooldown(name string) (bool, time.Time) {
	snap := s.ProviderRuntimeHealth(name)
	if snap.CooldownUntil == "" {
		return false, time.Time{}
	}
	until, err := time.Parse(time.RFC3339, snap.CooldownUntil)
	if err != nil {
		return false, time.Time{}
	}
	if s.nowTime().Before(until) {
		return true, until
	}
	return false, until
}

// sortProvidersByHealth orders non-cooled providers ahead of cooled ones, preferring fewer failures,
// proven healthy responses, and lower average latency while preserving relative order on ties.
func (s *Service) sortProvidersByHealth(providers []string) []string {
	if len(providers) <= 1 {
		return append([]string(nil), providers...)
	}
	type rankedProvider struct {
		name         string
		index        int
		cooldown     bool
		failures     int
		provenOK     bool
		avgLatencyMs int64
	}
	ranked := make([]rankedProvider, len(providers))
	for i, name := range providers {
		snap := s.ProviderRuntimeHealth(name)
		inCooldown, _ := s.isProviderInCooldown(name)
		latency := snap.AvgLatencyMs
		if latency <= 0 {
			latency = math.MaxInt64
		}
		ranked[i] = rankedProvider{
			name:         name,
			index:        i,
			cooldown:     inCooldown,
			failures:     snap.ConsecutiveFailures,
			provenOK:     snap.LastOKAt != "",
			avgLatencyMs: latency,
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.cooldown != b.cooldown {
			return !a.cooldown
		}
		if a.failures != b.failures {
			return a.failures < b.failures
		}
		if a.provenOK != b.provenOK {
			return a.provenOK
		}
		if a.provenOK && a.avgLatencyMs != b.avgLatencyMs {
			return a.avgLatencyMs < b.avgLatencyMs
		}
		return a.index < b.index
	})
	out := make([]string, len(ranked))
	for i, r := range ranked {
		out[i] = r.name
	}
	return out
}

// selectAutoGlobalProviders chooses a bounded, health-ordered subset of registered SDK providers
// instead of fanning out to all ~35 providers via SearchMovieAll.
func (s *Service) selectAutoGlobalProviders() (candidates []string, skippedCooldown []error) {
	all := s.listSDKMovieProviderNames()
	if len(all) == 0 {
		return nil, nil
	}
	prefRank := make(map[string]int, len(defaultAutoGlobalPreferredOrder))
	for idx, name := range defaultAutoGlobalPreferredOrder {
		prefRank[strings.ToLower(name)] = idx
	}
	eligible := make([]string, 0, len(all))
	for _, name := range all {
		if inCooldown, until := s.isProviderInCooldown(name); inCooldown {
			skippedCooldown = append(skippedCooldown, fmt.Errorf("%s skipped: provider cooldown until %s", name, until.Format(time.RFC3339)))
			continue
		}
		eligible = append(eligible, name)
	}
	if len(eligible) == 0 {
		return nil, skippedCooldown
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		ri, oki := prefRank[strings.ToLower(eligible[i])]
		rj, okj := prefRank[strings.ToLower(eligible[j])]
		if oki != okj {
			return oki
		}
		if oki && ri != rj {
			return ri < rj
		}
		pi := s.movieProviderPriority(eligible[i])
		pj := s.movieProviderPriority(eligible[j])
		if pi != pj {
			return pi > pj
		}
		return eligible[i] < eligible[j]
	})
	eligible = s.sortProvidersByHealth(eligible)

	limit := s.effectiveAutoMaxProviders()
	if limit > 0 && len(eligible) > limit {
		eligible = eligible[:limit]
	}
	return eligible, skippedCooldown
}

func normalizeAlnumNumber(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// isHighQualityMovieMetadata determines whether an auto-global race hit is complete enough
// to stop racing remaining providers immediately.
func isHighQualityMovieMetadata(wantedNumber string, resultNumber string, md scraper.Metadata) bool {
	if strings.TrimSpace(md.Title) == "" {
		return false
	}
	wantedNorm := normalizeAlnumNumber(wantedNumber)
	candidateNorm := normalizeAlnumNumber(resultNumber)
	exact := (wantedNorm != "" && wantedNorm == candidateNorm) ||
		comparer.Compare(strings.TrimSpace(wantedNumber), strings.TrimSpace(resultNumber)) >= 0.99
	if !exact {
		return false
	}
	hasPoster := strings.TrimSpace(md.CoverURL) != "" || strings.TrimSpace(md.ThumbURL) != ""
	hasCoreField := strings.TrimSpace(md.Studio) != "" ||
		len(md.Actors) > 0 ||
		strings.TrimSpace(md.ReleaseDate) != "" ||
		strings.TrimSpace(md.Summary) != "" ||
		md.RuntimeMinutes > 0
	return hasPoster && hasCoreField
}

// scrapeAutoGlobal races a bounded set of healthy providers with capped concurrency and stops
// as soon as a high-quality exact match is fetched.
func (s *Service) scrapeAutoGlobal(ctx context.Context, movieID, number string) (scraper.Metadata, error) {
	candidates, skippedCooldown := s.selectAutoGlobalProviders()
	if len(candidates) == 0 {
		if len(skippedCooldown) > 0 {
			return scraper.Metadata{}, fmt.Errorf("all auto-global providers in cooldown for %s: %w", number, errors.Join(skippedCooldown...))
		}
		return scraper.Metadata{}, newProviderEmptyError("", fmt.Sprintf("no results found for %s", number))
	}

	s.logInfo("scraping metadata with bounded auto-global race",
		zap.String("number", number),
		zap.String("movieId", movieID),
		zap.Strings("candidates", candidates),
		zap.Int("concurrency", s.effectiveAutoRaceConcurrency()),
	)

	raceCtx, cancelRace := context.WithCancel(ctx)
	defer cancelRace()

	jobs := make(chan string, len(candidates))
	for _, providerName := range candidates {
		jobs <- providerName
	}
	close(jobs)

	workers := s.effectiveAutoRaceConcurrency()
	if workers > len(candidates) {
		workers = len(candidates)
	}
	if workers < 1 {
		workers = 1
	}

	var (
		mu           sync.Mutex
		winner       *scraper.Metadata
		bestFallback *scraper.Metadata
		failures     = append([]error(nil), skippedCooldown...)
		wg           sync.WaitGroup
	)

	recordFailure := func(err error) {
		mu.Lock()
		failures = append(failures, err)
		mu.Unlock()
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if raceCtx.Err() != nil {
					return
				}
				select {
				case <-raceCtx.Done():
					return
				case providerName, ok := <-jobs:
					if !ok {
						return
					}
					if raceCtx.Err() != nil {
						return
					}
					start := s.nowTime()
					results, err := s.searchMovie(number, providerName, false)
					latency := s.nowTime().Sub(start).Milliseconds()
					if raceCtx.Err() != nil {
						return
					}
					if err != nil {
						s.recordProviderFailure(providerName, latency, err)
						recordFailure(fmt.Errorf("%s search failed: %w", providerName, err))
						s.logWarn("search failed in auto-global race",
							zap.String("number", number),
							zap.String("provider", providerName),
							zap.Error(err),
						)
						continue
					}
					first := exactMovieSearchResult(number, results)
					if first == nil {
						emptyErr := newProviderEmptyError(providerName, fmt.Sprintf("no results from %s for %s (exact match required)", providerName, number))
						s.recordProviderFailure(providerName, latency, emptyErr)
						recordFailure(emptyErr)
						continue
					}
					metadata, detailErr := s.fetchMovieInfo(raceCtx, movieID, number, first)
					latency = s.nowTime().Sub(start).Milliseconds()
					if detailErr != nil {
						if raceCtx.Err() != nil {
							return
						}
						s.recordProviderFailure(providerName, latency, detailErr)
						recordFailure(fmt.Errorf("%s detail failed: %w", providerName, detailErr))
						s.logWarn("detail failed in auto-global race",
							zap.String("number", number),
							zap.String("provider", providerName),
							zap.Error(detailErr),
						)
						continue
					}
					s.recordProviderSuccess(providerName, latency)
					highQuality := isHighQualityMovieMetadata(number, first.Number, metadata)
					mu.Lock()
					if highQuality {
						if winner == nil {
							copyMD := metadata
							winner = &copyMD
							cancelRace()
						}
					} else if bestFallback == nil {
						copyMD := metadata
						bestFallback = &copyMD
					}
					mu.Unlock()
					if highQuality {
						return
					}
				}
			}
		}()
	}

	wg.Wait()
	if ctx.Err() != nil && winner == nil && bestFallback == nil {
		return scraper.Metadata{}, ctx.Err()
	}
	if winner != nil {
		return *winner, nil
	}
	if bestFallback != nil {
		return *bestFallback, nil
	}
	return scraper.Metadata{}, fmt.Errorf("bounded auto-global failed for %s: %w", number, errors.Join(failures...))
}
