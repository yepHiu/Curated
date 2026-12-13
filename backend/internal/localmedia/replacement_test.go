package localmedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func localFixture(t *testing.T, roots ...string) (context.Context, *Service, contracts.LocalLibrary) {
	t.Helper()
	ctx := context.Background()
	db, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(nil, db)
	_, err = s.Save(ctx, "", contracts.LocalLibraryInput{Name: "Test", Roots: roots, Profile: "filename", ReadNFO: true, ReadSidecars: true})
	if err != nil {
		t.Fatal(err)
	}
	libs, err := db.LocalLibraries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, s, libs[0]
}
func TestLocalReplacement(t *testing.T) {
	ctx, s, lib := localFixture(t, t.TempDir())
	root := lib.Roots[0]
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(name, data string) { must(os.WriteFile(filepath.Join(root, name), []byte(data), 0600)) }
	put("Trip.mp4", "first")
	put("Trip.srt", "1\n00:00:01,000 --> 00:00:02,000\nTest")
	must(s.scan(lib))
	movies, _, err := s.store.LocalMovies(ctx, lib.ID, "", 5, 0)
	must(err)
	id := movies[0].ID
	position := float64(12)
	_, err = s.store.EditLocalMovie(ctx, lib.ID, id, contracts.LocalMoviePatch{Position: &position})
	must(err)
	_, _, err = s.Sidecar(ctx, lib.ID, id, true)
	must(err)
	orig := filepath.Join(root, "Trip.mp4")
	must(os.Rename(orig, orig+".old"))
	put("Trip.mp4", "other")
	put("New.mp4", "new")
	check := func() {
		if f, err := s.Open(ctx, lib.ID, id); err == nil {
			f.Close()
			t.Fatal("replacement streamed")
		}
		if _, _, err := s.Sidecar(ctx, lib.ID, id, true); err == nil {
			t.Fatal("replacement sidecar")
		}
	}
	check()
	if err = s.scan(lib); !errors.Is(err, errPartialScan) {
		t.Fatal(err)
	}
	check()
	m, err := s.store.LocalMovie(ctx, lib.ID, id)
	must(err)
	if m.Position != position {
		t.Fatal(m)
	}
	_, n, err := s.store.LocalMovies(ctx, lib.ID, "", 5, 0)
	must(err)
	if n != 2 {
		t.Fatal(n)
	}
	must(os.Rename(orig+".old", filepath.Join(root, "Recovered.mp4")))
	must(s.scan(lib))
	f, err := s.Open(ctx, lib.ID, id)
	must(err)
	defer f.Close()
	if filepath.Base(f.Name()) != "Recovered.mp4" {
		t.Fatal(f.Name())
	}
	movies, n, err = s.store.LocalMovies(ctx, lib.ID, "Trip", 5, 0)
	must(err)
	if n != 1 || movies[0].Position != 0 || movies[0].ID == id {
		t.Fatal(movies)
	}
}
