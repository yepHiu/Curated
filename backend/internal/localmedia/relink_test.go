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

func TestRelinkOfflineRoot(t *testing.T) {
	ctx := context.Background()
	db, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Migrate(ctx))
	s := New(nil, db)
	old, err := filepath.EvalSymlinks(t.TempDir())
	must(err)
	target := t.TempDir()
	if volume := os.Getenv("CURATED_TEST_RELINK_VOLUME"); volume != "" {
		target, err = os.MkdirTemp(volume, "curated-relink-*")
		must(err)
		defer os.RemoveAll(target)
	}
	newRoot, err := filepath.EvalSymlinks(target)
	must(err)
	original := filepath.Join(old, "Trip.mp4")
	copyPath := filepath.Join(newRoot, "Moved.mp4")
	must(os.WriteFile(original, []byte("video"), 0600))
	input := contracts.LocalLibraryInput{Name: "Test", Roots: []string{old}, Profile: "filename", ReadNFO: true}
	id, err := s.Save(ctx, "", input)
	must(err)
	lib := func() contracts.LocalLibrary { libs, e := db.LocalLibraries(ctx); must(e); return libs[0] }
	must(s.scan(lib()))
	items, _, err := db.LocalMovies(ctx, id, "", 1, 0)
	must(err)
	m := items[0]
	pos := float64(12)
	favorite := true
	_, err = db.EditLocalMovie(ctx, id, m.ID, contracts.LocalMoviePatch{Position: &pos, Favorite: &favorite})
	must(err)
	must(os.Rename(old, old+".offline"))
	defer os.Rename(old+".offline", old)
	input.Roots = []string{old, newRoot}
	_, err = s.Save(ctx, id, input)
	must(err)
	partial := func() {
		t.Helper()
		if err := s.scan(lib()); !errors.Is(err, errPartialScan) {
			t.Fatal(err)
		}
	}
	req := contracts.LocalRelinkRequest{Path: copyPath}
	conflict := func() {
		t.Helper()
		if _, err := s.Relink(ctx, id, m.ID, req); !errors.Is(err, storage.ErrLibraryConflict) {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(copyPath, []byte("wrong size"), 0600))
	partial()
	conflict()
	must(os.WriteFile(copyPath, []byte("video"), 0600))
	must(os.WriteFile(filepath.Join(newRoot, "Moved.nfo"), []byte(`<movie><title>New title</title></movie>`), 0600))
	partial()
	preview, err := s.Relink(ctx, id, m.ID, req)
	must(err)
	req.Confirmation = preview.Confirmation
	if preview.From != original || preview.To != copyPath || preview.Confirmation == "" {
		t.Fatal(preview)
	}
	must(os.Rename(old+".offline", old))
	conflict()
	must(os.Rename(old, old+".offline"))
	must(os.Rename(copyPath, copyPath+".tmp"))
	must(os.WriteFile(copyPath, []byte("video"), 0600))
	conflict()
	partial()
	conflict()
	req.Confirmation = ""
	preview, err = s.Relink(ctx, id, m.ID, req)
	must(err)
	req.Confirmation = preview.Confirmation
	targets, n, err := db.LocalMovies(ctx, id, "New title", 1, 0)
	must(err)
	if n != 1 {
		t.Fatal(n)
	}
	_, err = db.EditLocalMovie(ctx, id, targets[0].ID, contracts.LocalMoviePatch{Favorite: &favorite})
	must(err)
	conflict()
	favorite = false
	_, err = db.EditLocalMovie(ctx, id, targets[0].ID, contracts.LocalMoviePatch{Favorite: &favorite})
	must(err)
	stale := lib()
	_, err = s.Relink(ctx, id, m.ID, req)
	must(err)
	conflict()
	if err := db.IndexLocalMovies(ctx, stale, nil); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
	check := func(title string) {
		t.Helper()
		movies, n, e := db.LocalMovies(ctx, id, "", 2, 0)
		must(e)
		if n != 1 || movies[0].ID != m.ID || movies[0].Position != pos || !movies[0].Favorite || movies[0].Title != title {
			t.Fatal(movies)
		}
	}
	check("New title")
	must(os.Remove(copyPath))
	must(os.Rename(old+".offline", old))
	must(s.scan(lib()))
	req = contracts.LocalRelinkRequest{Path: original}
	preview, err = s.Relink(ctx, id, m.ID, req)
	must(err)
	req.Confirmation = preview.Confirmation
	_, err = s.Relink(ctx, id, m.ID, req)
	must(err)
	check("Trip")
}
