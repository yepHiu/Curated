package localmedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func TestLocalManualLookup(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "catalog.db"))
	must(err)
	defer db.Close()
	must(db.Migrate(ctx))
	s := New(nil, db)
	root := t.TempDir()
	must(os.WriteFile(filepath.Join(root, "Private.mp4"), []byte("clip"), 0600))
	input := contracts.LocalLibraryInput{Name: "Home", Roots: []string{root}, Profile: "filename"}
	id, err := s.Save(ctx, "", input)
	must(err)
	scan := func() { libs, err := db.LocalLibraries(ctx); must(err); must(s.scan(libs[0])) }
	calls := 0
	s.fetchWikidata = func(_ context.Context, entity string, langs []string) (string, string, error) {
		calls++
		if entity != "Q42" || langs[0] != "ja" {
			t.Fatal(entity, langs)
		}
		return "Fetched", "Information", nil
	}
	scan()
	items, n, err := db.LocalMovies(ctx, id, "", 5, 0)
	must(err)
	if n != 1 {
		t.Fatal(n)
	}
	movie := items[0].ID
	get := func() contracts.LocalMovie { m, err := db.LocalMovie(ctx, id, movie); must(err); return m }
	req := &contracts.LocalWikidataRequest{EntityID: "Q42", Language: "ja"}
	lookup := func() error { return s.Wikidata(ctx, id, movie, req) }
	if err := lookup(); !errors.Is(err, ErrLookupDisabled) {
		t.Fatal(err)
	}
	input.AllowWikidata = true
	_, err = s.Save(ctx, id, input)
	must(err)
	scan()
	if calls != 0 {
		t.Fatal("unexpected automatic lookup")
	}
	if err := s.Wikidata(ctx, id, movie, &contracts.LocalWikidataRequest{EntityID: "Q42&ids=Q43", Language: "en"}); !errors.Is(err, storage.ErrLibraryInvalid) {
		t.Fatal(err)
	}
	must(lookup())
	if m := get(); m.Title != "Fetched" || m.WikidataDescription != "Information" || m.WikidataID != "Q42" {
		t.Fatal(m)
	}
	must(s.Wikidata(ctx, id, movie, nil))
	if get().Title != "Private" {
		t.Fatal(get())
	}
	must(lookup())
	must(os.WriteFile(filepath.Join(root, "Private.nfo"), []byte(`<movie><title>Offline</title></movie>`), 0600))
	input.ReadNFO = true
	_, err = s.Save(ctx, id, input)
	must(err)
	scan()
	if get().Title != "Offline" {
		t.Fatal(get())
	}
	title := "Manual"
	_, err = db.EditLocalMovie(ctx, id, movie, contracts.LocalMoviePatch{Title: &title})
	must(err)
	if _, n, err := db.LocalMovies(ctx, id, "Q42", 5, 0); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	s.fetchWikidata = func(ctx context.Context, _ string, _ []string) (string, string, error) {
		close(started)
		<-ctx.Done()
		return "Stale", "", nil
	}
	go func() { done <- lookup() }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("did not start")
	}
	if err := lookup(); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
	must(os.Rename(root, root+".offline"))
	defer os.Rename(root+".offline", root)
	libs, err := db.LocalLibraries(ctx)
	must(err)
	input.Roots = libs[0].Roots
	input.AllowWikidata = false
	_, err = s.Save(ctx, id, input)
	must(err)
	select {
	case err := <-done:
		if !errors.Is(err, storage.ErrLibraryConflict) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("lookup not canceled")
	}
	if m := get(); m.Title != "Manual" || m.WikidataID != "" || m.AllowWikidata || !m.HasNFO {
		t.Fatal(m)
	}
	if _, n, err := db.LocalMovies(ctx, id, "Q42", 5, 0); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := db.SaveLocalWikidata(ctx, id, movie, libs[0].Revision, "Q42", "Late", ""); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
}
func TestWikidataResponse(t *testing.T) {
	data := []byte(`{"entities":{"Q42":{"id":"Q42","type":"item","labels":{"mul":{"value":"Fallback"},"ja":{"value":"Title"}},"descriptions":{"en":{"value":"Text"}}}}}`)
	langs := []string{"ja", "mul", "en"}
	title, desc, err := parseWikidata(data, "Q42", langs)
	if err != nil || title != "Title" || desc != "Text" {
		t.Fatal(title, desc, err)
	}
	if _, _, err := parseWikidata(data, "Q1", langs); !errors.Is(err, ErrLookupFailed) {
		t.Fatal(err)
	}
}
