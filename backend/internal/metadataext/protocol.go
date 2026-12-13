// Package metadataext defines the versioned, one-request stdio contract for
// a trusted, separately installed metadata provider. It imports no SDK.
package metadataext

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"curated-backend/internal/scraper"
)

const Protocol = "curated-metadata-v1"
const maxRequest = 64 << 10
const maxResponse = 4 << 20

var errProtocol = errors.New("invalid metadata extension response or protocol")

type Provider interface {
	scraper.Service
	scraper.TitleSearcher
	ScrapeWishlist(context.Context, string, string, scraper.MovieScrapeOptions) (scraper.Metadata, error)
	PreferredMovieProviderChain(string) []string
}
type request struct {
	Protocol, Method, ID, Query string
	Options                     scraper.MovieScrapeOptions
	Limit                       int
	Timeout                     time.Duration
}
type response struct {
	Protocol         string
	Failed           bool
	Names, Preferred []string
	Movie            scraper.Metadata
	Actor            scraper.ActorProfile
	Hits             []scraper.TitleHit
	Status           string
	Latency          int64
}

func Serve(in io.Reader, out io.Writer, newProvider func(time.Duration) (Provider, error)) error {
	data, err := io.ReadAll(io.LimitReader(in, maxRequest+1))
	if err != nil {
		return err
	}
	var req request
	if len(data) > maxRequest || json.Unmarshal(data, &req) != nil || req.Protocol != Protocol || req.Timeout <= 0 || req.Timeout > 10*time.Minute {
		return errProtocol
	}
	svc, err := newProvider(req.Timeout)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), req.Timeout)
	defer cancel()
	result := response{Protocol: Protocol}
	switch req.Method {
	case "describe":
		result.Names = svc.ListProviders()
		result.Preferred = svc.PreferredMovieProviderChain("auto-cn-friendly")
	case "movie":
		result.Movie, err = svc.Scrape(ctx, req.ID, req.Query, req.Options)
	case "wishlist":
		result.Movie, err = svc.ScrapeWishlist(ctx, req.ID, req.Query, req.Options)
	case "actor":
		result.Actor, err = svc.ScrapeActor(ctx, req.Query)
	case "titles":
		result.Hits, err = svc.SearchTitles(ctx, req.Query, req.Limit)
	case "health":
		result.Status, result.Latency, err = svc.CheckProviderHealth(ctx, req.Query)
	default:
		return errProtocol
	}
	// Provider errors may contain remote URLs. Never copy them into the host.
	result.Failed = err != nil
	data, err = json.Marshal(result)
	if err != nil || len(data) > maxResponse {
		return errProtocol
	}
	_, err = out.Write(append([]byte{0x1e}, data...))
	return err
}
