package scraper

import "context"

// ExternalMovieID identifies a movie within a catalog, e.g. {"imdb", "tt1160419"}.
// The namespace names the ID system and can differ from the provider returning it.
type ExternalMovieID struct {
	Namespace string
	Value     string
}

// MovieSearchQuery carries library identification hints and the preferred response language.
// When ExternalIDs are supplied, return only exact ID matches. The caller may issue
// a separate title search for manual selection. Year zero means unknown.
type MovieSearchQuery struct {
	Title         string
	OriginalTitle string
	Year          int
	Language      string
	ExternalIDs   []ExternalMovieID
}

// MovieCandidate.ID can be passed back to the same catalog to fetch details.
type MovieCandidate struct {
	ID            ExternalMovieID
	Title         string
	OriginalTitle string
	Year          int
}

// MovieCatalogEntry is a single provider's result. Metadata holds the existing
// descriptive fields and image URLs. ExternalIDs carries known cross-catalog IDs.
// The caller owns the local movie ID and decides which fields to persist.
type MovieCatalogEntry struct {
	Metadata      Metadata
	OriginalTitle string
	ExternalIDs   []ExternalMovieID
}

// MovieCatalog supplies ordinary movie metadata. Name is a stable provider key.
// Search returns an empty slice on no match and an error on provider failure.
// Details reads the selected candidate in the requested language (empty for default).
type MovieCatalog interface {
	Name() string
	Search(ctx context.Context, query MovieSearchQuery) ([]MovieCandidate, error)
	Details(ctx context.Context, id ExternalMovieID, language string) (MovieCatalogEntry, error)
}

// MovieRating preserves the original scale and publisher (e.g. IMDb via OMDb).
// A nil vote count means the provider did not report it.
type MovieRating struct {
	Publisher string
	Value     float64
	Scale     float64
	Votes     *int64
}

// MovieRatingSource optionally enriches a confirmed movie using an exact ID.
// An empty result means no ratings are available for that ID.
type MovieRatingSource interface {
	Name() string
	Ratings(ctx context.Context, id ExternalMovieID) ([]MovieRating, error)
}
