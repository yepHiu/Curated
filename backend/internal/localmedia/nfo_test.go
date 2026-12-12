package localmedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func TestLocalSourceGrants(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(nil, store)
	const nfo = `<movie><title>Winter</title><year>1998</year><uniqueid type="imdb">tt0123</uniqueid><thumb>https://invalid.example/</thumb></movie>`
	for _, name := range []string{"A", "B"} {
		root := t.TempDir()
		for file, data := range map[string]string{"Trip (2020).mp4": "clip", "Trip (2020).nfo": nfo} {
			if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Save(ctx, "", contracts.LocalLibraryInput{Name: name, Profile: "title-year", Roots: []string{root}, ReadNFO: name == "A"}); err != nil {
			t.Fatal(err)
		}
	}
	libs, err := store.LocalLibraries(ctx)
	if err != nil || len(libs) != 2 {
		t.Fatal(libs, err)
	}
	a, b := libs[0], libs[1]
	one := func(lib contracts.LocalLibrary, q string) contracts.LocalMovie {
		t.Helper()
		items, n, err := store.LocalMovies(ctx, lib.ID, q, 5, 0)
		if err != nil || n != 1 {
			t.Fatal(items, n, err)
		}
		return items[0]
	}
	for _, lib := range libs {
		if err := s.scan(lib); err != nil {
			t.Fatal(err)
		}
	}
	x := one(a, "tt0123")
	if !x.HasNFO || x.Title != "Winter" || x.Year != 1998 || x.ExternalID != "imdb:tt0123" {
		t.Fatal(x)
	}
	if y := one(b, "Trip"); y.HasNFO || y.ExternalID != "" || y.Year != 2020 {
		t.Fatal(y)
	}
	title := "Personal"
	if _, err = store.EditLocalMovie(ctx, a.ID, x.ID, contracts.LocalMoviePatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if err = s.scan(a); err != nil {
		t.Fatal(err)
	}
	if item := one(a, "Personal"); item.Year != 1998 {
		t.Fatal(item)
	}
	root := a.Roots[0]
	if err = os.Rename(root, root+"-offline"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(root+"-offline", root)
	input := a.LocalLibraryInput
	input.ReadNFO = false
	if _, err = s.Save(ctx, a.ID, input); err != nil {
		t.Fatal(err)
	}
	if err = s.scan(a); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
	if item := one(a, "Personal"); item.ID != x.ID || item.HasNFO || item.Year != 2020 || item.ExternalID != "" {
		t.Fatal(item)
	}
	if _, n, err := store.LocalMovies(ctx, a.ID, "tt0123", 1, 0); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestInvalidNFOIgnored(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, data := range []string{`<movie><title>Truncated`, `<tvshow><title>Series</title></tvshow>`, `<movie><title>Too large</title>` + strings.Repeat(" ", 1<<20) + `</movie>`} {
		if err := root.WriteFile("film.nfo", []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := readNFO(root, "film.mp4"); got != (storage.LocalNFO{}) {
			t.Fatal(got)
		}
	}
	if err := root.WriteFile("other.nfo", []byte(`<movie><title>Other</title></movie>`), 0600); err != nil {
		t.Fatal(err)
	}
	if os.Symlink("other.nfo", filepath.Join(dir, "link.nfo")) == nil && readNFO(root, "link.mp4").Title != "" {
		t.Fatal("followed a link")
	}
}
