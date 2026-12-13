//go:build no_scraper

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/storage"
)

func TestNoScraperBuild(t *testing.T) {
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(t.TempDir(), "catalog.db")
	cfg.CacheDir = t.TempDir()
	cfg.MetadataMovieProvider = "Preserved"
	cfg.AutoActorProfileScrape = true
	store, err := storage.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	a, err := New(ctx, cfg, zap.NewNop(), store, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	defer cancel()
	if a.scraper != nil || a.wishlistDone != nil || len(a.ListMetadataMovieProviders()) != 0 || a.MetadataMovieProvider() != "Preserved" {
		t.Fatal("disabled build changed settings or started a provider")
	}
	h := a.HTTPHandler()
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		r := httptest.NewRequest(method, "http://127.0.0.1:8081/api/settings", strings.NewReader(`{"metadataMovieProvider":"","autoActorProfileScrape":false}`))
		r.RemoteAddr = "127.0.0.1:3000"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if method == http.MethodGet {
			var result struct{ SpecialistMetadataUnavailable bool }
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.SpecialistMetadataUnavailable {
				t.Fatal("missing build capability", w.Code)
			}
		} else if w.Code != 501 || a.MetadataMovieProvider() != "Preserved" || !a.AutoActorProfileScrape() {
			t.Fatal("disabled provider settings modified", w.Code)
		}
	}
	for _, path := range []string{"library/movies/test/scrape", "library/metadata-scrape", "library/actors/scrape", "library/health/repairs", "providers/ping", "providers/ping-all", "proxy/ping-javbus", "wishlist/items/test/refresh"} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8081/api/"+path, nil)
		r.RemoteAddr = "127.0.0.1:3000"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotImplemented {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}
