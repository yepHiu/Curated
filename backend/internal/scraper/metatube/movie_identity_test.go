package metatube

import (
	"context"
	"testing"

	"curated-backend/internal/scraper"
	"github.com/metatube-community/metatube-sdk-go/engine/providerid"
	"github.com/metatube-community/metatube-sdk-go/model"
)

func TestExactMovieSearchResultSkipsFuzzyFirstHit(t *testing.T) {
	want := &model.MovieSearchResult{ID: "exact", Provider: "JavDB", Number: "SNOS-332", Title: "Exact", Homepage: "https://example/movie"}
	got := exactMovieSearchResult("SNOS 332", []*model.MovieSearchResult{
		{ID: "wrong", Provider: "JavDB", Number: "SNOS-333", Title: "Wrong", Homepage: "https://example/wrong"},
		want,
	})
	if got != want {
		t.Fatalf("selected=%+v, want exact result %+v", got, want)
	}
}

func TestExactMovieSearchResultRejectsWrongNumber(t *testing.T) {
	if got := exactMovieSearchResult("STARS-742", []*model.MovieSearchResult{
		{ID: "wrong", Provider: "JavBus", Number: "STARS-741", Title: "Wrong", Homepage: "https://example/wrong"},
	}); got != nil {
		t.Fatalf("selected mismatched result %+v", got)
	}
}

func TestScrapeRejectsMismatchedProviderResult(t *testing.T) {
	service := newTestGovernanceService(newFakeClock(), []string{"JavBus"})
	service.movieSearch = func(string, string, bool) ([]*model.MovieSearchResult, error) {
		return []*model.MovieSearchResult{{
			ID: "wrong", Provider: "JavBus", Number: "STARS-741", Title: "Wrong", Homepage: "https://example/wrong",
		}}, nil
	}
	called := false
	service.movieInfo = func(providerid.ProviderID, bool) (*model.MovieInfo, error) {
		called = true
		return nil, nil
	}

	_, err := service.Scrape(context.Background(), "movie-742", "STARS-742", scraper.MovieScrapeOptions{Provider: "JavBus"})
	if err == nil || called {
		t.Fatalf("mismatched result was accepted: err=%v detailCalled=%t", err, called)
	}
}
