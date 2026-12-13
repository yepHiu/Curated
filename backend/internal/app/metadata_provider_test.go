//go:build !no_scraper && !external_metadata

package app

import (
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestDefaultMovieProviderStrategies(t *testing.T) {
	integrationMetatubeMu.Lock()
	defer integrationMetatubeMu.Unlock()
	provider, err := newMetadataProvider(zap.NewNop(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{scraper: provider, metadataMovieProviderChain: []string{"A", "B"}}
	a.cfg.MetadataMovieProvider = "C"
	if names := a.ListMetadataMovieProviders(); len(names) == 0 || !slices.Contains(names, "fc2hub") {
		t.Fatal(names)
	}
	for _, test := range []struct {
		strategy, provider string
		chain              []string
		auto               bool
	}{
		{"auto-global", "", nil, false},
		{"custom-chain", "", []string{"A", "B"}, false},
		{"specified", "C", nil, false},
		{"auto-cn-friendly", "", nil, true},
	} {
		a.cfg.MetadataMovieStrategy = test.strategy
		opts := a.movieScrapeOptionsForRun()
		if opts.Automatic != test.auto || opts.Provider != test.provider || test.auto && len(opts.ProviderChain) == 0 || !test.auto && !slices.Equal(opts.ProviderChain, test.chain) {
			t.Fatal(test.strategy, opts)
		}
	}
}
