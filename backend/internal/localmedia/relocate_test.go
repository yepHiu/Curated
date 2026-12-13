package localmedia

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func TestLocalRelocateRoots(t *testing.T) {
	ctx, s, lib := localFixture(t, t.TempDir(), t.TempDir(), t.TempDir())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b, keep := lib.Roots[0], lib.Roots[1], lib.Roots[2]
	dir, err := os.MkdirTemp(os.Getenv("CURATED_TEST_RELINK_VOLUME"), "curated-move-*")
	must(err)
	defer os.RemoveAll(dir)
	dir, err = filepath.EvalSymlinks(dir)
	must(err)
	x, y := filepath.Join(dir, "one"), filepath.Join(dir, "two")
	must(os.Mkdir(x, 0700))
	must(os.Mkdir(y, 0700))
	put := func(path, name string) { must(os.WriteFile(filepath.Join(path, name+".mp4"), []byte(name), 0600)) }
	put(a, "Trip")
	put(a, "Other")
	put(b, "Second")
	put(keep, "Stay")
	must(s.scan(lib))
	items, _, err := s.store.LocalMovies(ctx, lib.ID, "Trip", 1, 0)
	must(err)
	movie := items[0].ID
	pos := float64(42)
	title := "Family"
	_, err = s.store.EditLocalMovie(ctx, lib.ID, movie, contracts.LocalMoviePatch{Position: &pos, Title: &title})
	must(err)
	req := contracts.LocalRelocateRequest{Roots: map[string]string{a: x, b: y}}
	reject := func() {
		t.Helper()
		if _, err := s.Relocate(ctx, lib.ID, req); err == nil {
			t.Fatal("accepted invalid relocation")
		}
		libs, err := s.store.LocalLibraries(ctx)
		must(err)
		if !slices.Equal(libs[0].Roots, lib.Roots) || libs[0].Revision != lib.Revision {
			t.Fatal(libs)
		}
	}
	reject()
	for _, root := range []string{a, b} {
		must(os.Rename(root, root+".offline"))
		defer os.Rename(root+".offline", root)
	}
	put(x, "Trip")
	put(x, "Other")
	reject()
	second := filepath.Join(y, "Second.mp4")
	must(os.WriteFile(second, []byte("short"), 0600))
	reject()
	put(y, "Second")
	req.Roots[b] = keep
	reject()
	req.Roots[b] = x
	reject()
	req.Roots[b] = y
	preview, err := s.Relocate(ctx, lib.ID, req)
	must(err)
	if preview.Total != 3 || preview.Confirmation == "" {
		t.Fatal(preview)
	}
	// Force a failure after the transaction has rewritten both root paths.
	snapshot, err := s.store.PreviewLocalRoots(ctx, lib.ID, req.Roots)
	must(err)
	if err = s.store.RelocateLocalRoots(ctx, lib.ID, req.Roots, snapshot, nil); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
	after, err := s.store.PreviewLocalRoots(ctx, lib.ID, req.Roots)
	must(err)
	if after.Revision != snapshot.Revision || !slices.Equal(after.Files, snapshot.Files) {
		t.Fatal("partial commit", after)
	}
	req.Confirmation = preview.Confirmation
	must(os.Rename(second, second+".old"))
	put(y, "Second")
	reject()
	must(os.Remove(second))
	if err = os.Symlink(second+".old", second); err == nil {
		reject()
		must(os.Remove(second))
	}
	must(os.Rename(second+".old", second))
	must(os.Rename(a+".offline", a))
	reject()
	must(os.Rename(a, a+".offline"))
	_, err = s.Relocate(ctx, lib.ID, req)
	must(err)
	if err = s.scan(lib); !errors.Is(err, storage.ErrLibraryConflict) {
		t.Fatal(err)
	}
	libs, err := s.store.LocalLibraries(ctx)
	must(err)
	want := []string{x, y, keep}
	slices.Sort(want)
	if !slices.Equal(libs[0].Roots, want) || !libs[0].ReadNFO || !libs[0].ReadSidecars || libs[0].Total != 4 {
		t.Fatal(libs)
	}
	must(s.scan(libs[0]))
	m, err := s.store.LocalMovie(ctx, lib.ID, movie)
	must(err)
	if m.Position != pos || m.Title != title {
		t.Fatal(m)
	}
	f, err := s.Open(ctx, lib.ID, movie)
	must(err)
	f.Close()
	if _, err = s.Relocate(ctx, lib.ID, req); err == nil {
		t.Fatal("replayed relocation")
	}
}
