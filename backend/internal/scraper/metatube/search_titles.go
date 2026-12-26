package metatube

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	mtnum "github.com/metatube-community/metatube-sdk-go/common/number"
	"github.com/metatube-community/metatube-sdk-go/model"

	"curated-backend/internal/scraper"
)

// SearchTitles returns a bounded Metatube movie search without fetching full info or enqueueing scrape.movie.
func (s *Service) SearchTitles(ctx context.Context, keyword string, limit int) ([]scraper.TitleHit, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("empty search keyword")
	}
	if limit <= 0 {
		limit = 15
	}
	if limit > 25 {
		limit = 25
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	if s == nil || s.engine == nil {
		return nil, fmt.Errorf("metadata search is unavailable")
	}

	var (
		results []*model.MovieSearchResult
		err     error
	)
	if mtnum.IsFC2(mtnum.Trim(keyword)) {
		results, err = s.searchMovieFC2Providers(ctx, keyword)
	} else {
		results, err = s.searchTitlesBounded(ctx, keyword)
	}
	if err != nil {
		return nil, err
	}
	ranked := s.rankMovieSearchResults(mtnum.Trim(keyword), results)
	out := make([]scraper.TitleHit, 0, limit)
	seen := map[string]struct{}{}
	for _, result := range ranked {
		if result == nil || !result.IsValid() {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(result.Provider) + "|" + strings.TrimSpace(result.Number))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, scraper.TitleHit{
			Number:   strings.TrimSpace(result.Number),
			Title:    strings.TrimSpace(result.Title),
			Provider: strings.TrimSpace(result.Provider),
			Homepage: strings.TrimSpace(result.Homepage),
			Score:    result.Score,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *Service) searchTitlesBounded(ctx context.Context, keyword string) ([]*model.MovieSearchResult, error) {
	candidates, skipped := s.selectAutoGlobalProviders()
	if len(candidates) == 0 {
		if len(skipped) > 0 {
			return nil, fmt.Errorf("all providers in cooldown: %w", errors.Join(skipped...))
		}
		return nil, nil
	}
	jobs := make(chan string, len(candidates))
	for _, provider := range candidates {
		jobs <- provider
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
		mu       sync.Mutex
		combined []*model.MovieSearchResult
		errs     []error
		wg       sync.WaitGroup
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				select {
				case <-ctx.Done():
					return
				case provider, ok := <-jobs:
					if !ok {
						return
					}
					start := s.nowTime()
					rs, err := s.searchMovie(keyword, provider, false)
					latency := s.nowTime().Sub(start).Milliseconds()
					if err != nil {
						s.recordProviderFailure(provider, latency, err)
						mu.Lock()
						errs = append(errs, err)
						mu.Unlock()
						continue
					}
					if len(rs) > 0 {
						s.recordProviderSuccess(provider, latency)
					}
					mu.Lock()
					combined = append(combined, rs...)
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	if len(combined) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return combined, nil
}
