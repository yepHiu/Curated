// Package scraper defines metadata types and the Service interface for movie and actor scraping.
package scraper

import "context"

// Metadata holds the scraped movie metadata fields that are merged into the library record.
type Metadata struct {
	MovieID         string
	Number          string
	Title           string
	Summary         string
	Provider        string
	Homepage        string
	Director        string
	Studio          string
	Label           string
	Series          string
	Actors          []string
	Tags            []string
	RuntimeMinutes  int
	Rating          float64
	ReleaseDate     string
	CoverURL        string
	ThumbURL        string
	PreviewVideoURL string
	PreviewImages   []string
	// AssetSources maps each resource URL to its original provider and referer after field enrichment.
	AssetSources map[string]AssetSource
}

// AssetSource preserves the download context of an image supplied by a secondary metadata source.
type AssetSource struct {
	Provider string
	Homepage string
}

// ActorProfile is merged into the library actors row after a successful actor scrape.
type ActorProfile struct {
	DisplayName     string
	AvatarURL       string
	Summary         string
	Homepage        string
	Provider        string
	ProviderActorID string
	Height          int
	Birthday        string
}

// MovieScrapeOptions controls movie metadata scraping. Provider empty means all registered sources (Metatube SearchMovieAll),
// FC2 uses its dedicated exact-number adapters and bounded field enrichment.
type MovieScrapeOptions struct {
	Provider string
	// ProviderChain is an ordered list of providers to try in sequence; takes precedence over Provider when non-empty.
	// When FC2 content is detected, the chain is filtered to FC2-only providers.
	ProviderChain []string
	// Automatic distinguishes a generated normal-movie chain from a user-selected FC2 chain.
	Automatic bool
}

// Service defines the metadata scraping contract for movies and actors.
type Service interface {
	Scrape(ctx context.Context, movieID string, number string, opts MovieScrapeOptions) (Metadata, error)
	ScrapeActor(ctx context.Context, displayName string) (ActorProfile, error)
	// ListProviders returns all registered movie provider names.
	ListProviders() []string
	// CheckProviderHealth pings a single provider and returns its health status.
	CheckProviderHealth(ctx context.Context, name string) (status string, latencyMs int64, err error)
}

// TitleHit is one bounded provider search row. It is not a local library movie.
type TitleHit struct {
	Number   string
	Title    string
	Provider string
	Homepage string
	Score    float64
}

// TitleSearcher looks up related titles on configured scrape providers without starting scrape.movie.
type TitleSearcher interface {
	SearchTitles(ctx context.Context, keyword string, limit int) ([]TitleHit, error)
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
