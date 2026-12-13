package metadataext

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/scraper"
)

type fixture struct{}

func (fixture) ListProviders() []string                              { return []string{"sample"} }
func (fixture) PreferredMovieProviderChain(strategy string) []string { return []string{strategy} }
func (fixture) Scrape(_ context.Context, id, num string, opt scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	return scraper.Metadata{MovieID: id, Number: num, Provider: opt.Provider}, nil
}
func (fixture) ScrapeWishlist(_ context.Context, id, num string, _ scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	return scraper.Metadata{Title: "wish", MovieID: id, Number: num}, nil
}
func (fixture) ScrapeActor(_ context.Context, name string) (scraper.ActorProfile, error) {
	return scraper.ActorProfile{DisplayName: name}, nil
}
func (fixture) SearchTitles(_ context.Context, q string, limit int) ([]scraper.TitleHit, error) {
	return []scraper.TitleHit{{Title: q, Score: float64(limit)}}, nil
}
func (fixture) CheckProviderHealth(_ context.Context, name string) (string, int64, error) {
	if name == "offline" {
		return "failed", 2, errors.New("private message")
	}
	return "ok", 1, nil
}
func newFixture(time.Duration) (Provider, error) { return fixture{}, nil }
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == Protocol {
		if os.Getenv("CURATED_METADATA_TEST_PRIVATE") != "" {
			os.Exit(3)
		}
		fmt.Println("SDK startup")
		if err := Serve(os.Stdin, os.Stdout, newFixture); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestExtension(t *testing.T) {
	t.Setenv("CURATED_METADATA_TEST_PRIVATE", "host only")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(exe))
	if err = os.WriteFile(path, data, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = New(path, strings.Repeat("0", 64), time.Second); !errors.Is(err, errIntegrity) {
		t.Fatal(err)
	}
	c, err := New(path, fmt.Sprintf("%x", sha256.Sum256(data)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.ListProviders(), []string{"sample"}) || len(c.PreferredMovieProviderChain("auto-cn-friendly")) != 1 {
		t.Fatal("describe")
	}
	ctx := context.Background()
	opts := scraper.MovieScrapeOptions{Provider: "sample"}
	if r, err := c.Scrape(ctx, "id", "TEST", opts); err != nil || r.MovieID != "id" || r.Number != "TEST" || r.Provider != "sample" {
		t.Fatal(r, err)
	}
	if r, err := c.ScrapeWishlist(ctx, "id", "TEST", opts); err != nil || r.Title != "wish" {
		t.Fatal(r, err)
	}
	if r, err := c.ScrapeActor(ctx, "A"); err != nil || r.DisplayName != "A" {
		t.Fatal(r, err)
	}
	if r, err := c.SearchTitles(ctx, "Trip", 5); err != nil || len(r) != 1 || r[0].Title != "Trip" || r[0].Score != 5 {
		t.Fatal(r, err)
	}
	if status, latency, err := c.CheckProviderHealth(ctx, "offline"); err == nil || strings.Contains(err.Error(), "private") || latency != 2 || status != "failed" {
		t.Fatal(status, latency, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = c.SearchTitles(cancelled, "", 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = c.ScrapeActor(ctx, "B"); !errors.Is(err, errIntegrity) {
		t.Fatal(err)
	}
}
func TestRejectInvalidRequest(t *testing.T) {
	for _, input := range []string{`{"Protocol":"v2","Method":"describe","Timeout":1}`, `{"Protocol":"curated-metadata-v1","Method":"unknown","Timeout":1}`, strings.Repeat("x", maxRequest+1)} {
		if err := Serve(strings.NewReader(input), &bytes.Buffer{}, newFixture); !errors.Is(err, errProtocol) {
			t.Fatal(err)
		}
	}
}
