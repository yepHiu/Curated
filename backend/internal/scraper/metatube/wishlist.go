package metatube

import (
	"context"
	"curated-backend/internal/library/moviecode"
	"curated-backend/internal/scraper"
	fc2source "curated-backend/internal/scraper/fc2"
	"errors"
	"fmt"
	"sync"

	mtnum "github.com/metatube-community/metatube-sdk-go/common/number"
	"github.com/metatube-community/metatube-sdk-go/model"
)

// exactWishlistResult 只接受同一规范番号，同 provider 多个不同记录视为歧义。
func exactWishlistResult(number string, results []*model.MovieSearchResult) (*model.MovieSearchResult, error) {
	_, key, err := moviecode.WishlistIdentity(number)
	if err != nil {
		return nil, err
	}
	var selected *model.MovieSearchResult
	seen := map[string]string{}
	for _, r := range results {
		if r == nil || !r.IsValid() {
			continue
		}
		_, candidate, e := moviecode.WishlistIdentity(r.Number)
		if e != nil || candidate != key {
			continue
		}
		if id, ok := seen[r.Provider]; ok && id != r.ID {
			return nil, errors.New("WISHLIST_AMBIGUOUS")
		}
		seen[r.Provider] = r.ID
		if selected == nil {
			selected = r
		}
	}
	if selected == nil {
		return nil, errors.New("WISHLIST_NOT_FOUND")
	}
	return selected, nil
}

// ScrapeWishlist 复用普通来源策略与 FC2 多源补全，对愿望身份冲突保留人工复核标识。
func (s *Service) ScrapeWishlist(ctx context.Context, id, number string, opts scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	if mtnum.IsFC2(mtnum.Trim(number)) {
		metadata, err := s.scrapeFC2(ctx, id, number, opts)
		if errors.Is(err, fc2source.ErrIdentity) {
			return scraper.Metadata{}, fmt.Errorf("WISHLIST_IDENTITY_MISMATCH: %w", err)
		}
		return metadata, err
	}
	explicitSingle := len(opts.ProviderChain) == 0 && opts.Provider != ""
	chain := s.resolveProviderChain(opts, mtnum.IsFC2(mtnum.Trim(number)))
	if len(chain) == 0 {
		return s.scrapeWishlistAutoGlobal(ctx, id, number)
	}
	if opts.Automatic {
		chain = s.sortProvidersByHealth(chain)
	}
	var last error
	for _, provider := range chain {
		if err := ctx.Err(); err != nil {
			return scraper.Metadata{}, err
		}
		if !explicitSingle {
			if inCooldown, _ := s.isProviderInCooldown(provider); inCooldown {
				continue
			}
		}
		start := s.nowTime()
		results, err := s.searchMovie(number, provider, false)
		latency := s.nowTime().Sub(start).Milliseconds()
		if err != nil {
			s.recordProviderFailure(provider, latency, err)
			last = err
			continue
		}
		hit, e := exactWishlistResult(number, results)
		if e != nil {
			last = e
			continue
		}
		metadata, e := s.fetchWishlistInfo(ctx, id, number, hit)
		if e == nil {
			s.recordProviderSuccess(provider, s.nowTime().Sub(start).Milliseconds())
			return metadata, nil
		}
		s.recordProviderFailure(provider, s.nowTime().Sub(start).Milliseconds(), e)
		last = e
	}
	if last == nil {
		last = errors.New("WISHLIST_NOT_FOUND")
	}
	return scraper.Metadata{}, fmt.Errorf("wishlist providers: %w", last)
}

func (s *Service) scrapeWishlistAutoGlobal(ctx context.Context, id, number string) (scraper.Metadata, error) {
	candidates, skipped := s.selectAutoGlobalProviders()
	if len(candidates) == 0 {
		if len(skipped) > 0 {
			return scraper.Metadata{}, fmt.Errorf("wishlist providers: %w", errors.Join(skipped...))
		}
		return scraper.Metadata{}, errors.New("WISHLIST_NOT_FOUND")
	}
	raceCtx, cancelRace := context.WithCancel(ctx)
	defer cancelRace()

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
		winner   *scraper.Metadata
		lastErr  error
		wg       sync.WaitGroup
	)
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
				case provider, ok := <-jobs:
					if !ok || raceCtx.Err() != nil {
						return
					}
					start := s.nowTime()
					results, err := s.searchMovie(number, provider, false)
					latency := s.nowTime().Sub(start).Milliseconds()
					if raceCtx.Err() != nil {
						return
					}
					if err != nil {
						s.recordProviderFailure(provider, latency, err)
						mu.Lock()
						lastErr = err
						mu.Unlock()
						continue
					}
					hit, e := exactWishlistResult(number, results)
					if e != nil {
						mu.Lock()
						if lastErr == nil || e.Error() == "WISHLIST_AMBIGUOUS" {
							lastErr = e
						}
						mu.Unlock()
						continue
					}
					metadata, e := s.fetchWishlistInfo(raceCtx, id, number, hit)
					if e != nil {
						if raceCtx.Err() != nil {
							return
						}
						s.recordProviderFailure(provider, s.nowTime().Sub(start).Milliseconds(), e)
						mu.Lock()
						lastErr = e
						mu.Unlock()
						continue
					}
					s.recordProviderSuccess(provider, s.nowTime().Sub(start).Milliseconds())
					mu.Lock()
					if winner == nil {
						copyMD := metadata
						winner = &copyMD
						cancelRace()
					}
					mu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	if winner != nil {
		return *winner, nil
	}
	if err := ctx.Err(); err != nil {
		return scraper.Metadata{}, err
	}
	if lastErr == nil {
		lastErr = errors.New("WISHLIST_NOT_FOUND")
	}
	return scraper.Metadata{}, lastErr
}

// fetchWishlistInfo 标记上下文，详情接口再次检查作品番号，防止搜索命中与详情错位。
func (s *Service) fetchWishlistInfo(ctx context.Context, id, number string, hit *model.MovieSearchResult) (scraper.Metadata, error) {
	return s.fetchMovieInfo(ctx, id, number, hit, true)
}
