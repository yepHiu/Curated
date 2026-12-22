package storage

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"curated-backend/internal/contracts"
)

func TestLibraryViewUpgradeAndReuse(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0079")
	root := func() string {
		t.Helper()
		path, err := canonicalRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	a, b := root(), root()
	owner, err := s.SaveLocalLibrary(ctx, "", contracts.LocalLibraryInput{Name: "Local", Profile: "filename", Roots: []string{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddLibraryPath(ctx, t.TempDir(), "Movie"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddPhotoLibraryPath(ctx, t.TempDir(), "Photo"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddComicLibraryPath(ctx, t.TempDir(), "Comic"); err != nil {
		t.Fatal(err)
	}
	read := func() contracts.LibraryViewCatalog {
		t.Helper()
		c, err := s.LibraryViews(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	initial := read()
	if len(initial.Paths) != 5 || len(initial.Items) != 0 {
		t.Fatal(initial)
	}
	var sources []string
	for _, p := range initial.Paths {
		if p.Path != b {
			sources = append(sources, p.Key)
		}
	}
	slices.Sort(sources)
	save := func(id, name string, keys []string) (string, error) {
		return s.SaveLibraryView(ctx, id, contracts.LibraryViewInput{Name: name, Sources: keys})
	}
	first, err := save("", "One", sources)
	if err != nil {
		t.Fatal(err)
	}
	second, err := save("", "Two", sources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = save("", "one", sources); !errors.Is(err, ErrLibraryConflict) {
		t.Fatal(err)
	}
	for _, keys := range [][]string{nil, {sources[0], sources[0]}, {sources[1], "local:missing"}} {
		if _, err = save(first, "Bad", keys); !errors.Is(err, ErrLibraryInvalid) {
			t.Fatal(err)
		}
	}
	if err = os.Remove(a); err != nil {
		t.Fatal(err)
	}
	to := root()
	moves := map[string]string{a: to}
	snap, err := s.PreviewLocalRoots(ctx, owner, moves)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RelocateLocalRoots(ctx, owner, moves, snap, nil); err != nil {
		t.Fatal(err)
	}
	c := read()
	if len(c.Items) != 2 || c.Items[0].Name != "One" || !slices.Equal(c.Items[0].Sources, sources) || !slices.Equal(c.Items[1].Sources, sources) {
		t.Fatal(c)
	}
	if !slices.ContainsFunc(c.Paths, func(p contracts.LibraryViewSource) bool { return p.Path == to && slices.Contains(sources, p.Key) }) {
		t.Fatal(c.Paths)
	}
	if _, err = save(first, "New", sources[:1]); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteLibraryView(ctx, first); err != nil {
		t.Fatal(err)
	}
	c = read()
	if len(c.Paths) != 5 || len(c.Items) != 1 || c.Items[0].ID != second || !slices.Equal(c.Items[0].Sources, sources) {
		t.Fatal(c)
	}
	if err = s.DeleteLocalLibrary(ctx, owner); err != nil {
		t.Fatal(err)
	}
	c = read()
	if len(c.Paths) != 3 || len(c.Items[0].Sources) != 3 {
		t.Fatal(c)
	}
}

func TestMovieSourcePathsAcrossVolumes(t *testing.T) {
	roots := []contracts.LibraryPathDTO{{ID: "A", Path: "Movies"}, {ID: "B", Path: "Movies2"}, {ID: "C", Path: "Movie"}}
	ids := movieSourcePathIDs(roots, "Movies/1.mp4", []string{"Movies/1.mp4", "Movies/2.mp4", "Movies2/3.mp4"})
	if !slices.Equal(ids, []string{"A", "B"}) {
		t.Fatal(ids)
	}
	if ids := movieSourcePathIDs(roots, "Movies2/1.mp4", nil); !slices.Equal(ids, []string{"B"}) {
		t.Fatal(ids)
	}
}

func TestLocalSourceCategoryPreservesViewBindings(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0080")
	in := contracts.LocalLibraryInput{Name: "Shows", Profile: "filename", Roots: []string{t.TempDir()}}
	id, err := s.SaveLocalLibrary(ctx, "", in)
	if err != nil {
		t.Fatal(err)
	}
	var key string
	if err := s.db.QueryRowContext(ctx, `SELECT source_key FROM library_view_sources WHERE owner=?`, id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLibraryView(ctx, "", contracts.LibraryViewInput{Name: "Weekend", Sources: []string{key}}); err != nil {
		t.Fatal(err)
	}
	if err := s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		rows, err := s.LocalLibraries(ctx)
		if err != nil || len(rows) != 1 || rows[0].Category != want {
			t.Fatal(rows, err)
		}
		views, err := s.LibraryViews(ctx)
		if err != nil || len(views.Items) != 1 || !slices.Equal(views.Items[0].Sources, []string{key}) {
			t.Fatal(views, err)
		}
	}
	check("video")
	for _, category := range []string{"anime", "series", "video"} {
		in.Category = category
		if _, err := s.SaveLocalLibrary(ctx, id, in); err != nil {
			t.Fatal(err)
		}
		in.Category = ""
		if _, err := s.SaveLocalLibrary(ctx, id, in); err != nil {
			t.Fatal(err)
		}
		check(category)
	}
	in.Category = "other"
	if _, err := s.SaveLocalLibrary(ctx, id, in); !errors.Is(err, ErrLibraryInvalid) {
		t.Fatal(err)
	}
}

func TestDirectoryTypesAndSharedPolicy(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0081")
	a, _ := canonicalRoot(t.TempDir())
	b, _ := canonicalRoot(t.TempDir())
	in := contracts.LocalLibraryInput{Name: "Shows", Profile: "filename", Category: "series", Roots: []string{a, b}}
	id, err := s.SaveLocalLibrary(ctx, "", in)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	in.RootCategories = map[string]string{a: "anime"}
	if _, err = s.SaveLocalLibrary(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	in.RootCategories[b] = "comic"
	if _, err = s.SaveLocalLibrary(ctx, id, in); !errors.Is(err, ErrLibraryInvalid) {
		t.Fatal(err)
	}
	libs, err := s.LocalLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].RootCategories[a] != "anime" || libs[0].Category != "series" {
		t.Fatal(libs, err)
	}
	comic, photo, video := t.TempDir(), t.TempDir(), t.TempDir()
	if _, err = s.AddComicLibraryPath(ctx, comic, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddLibraryPath(ctx, comic, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	if _, err = s.AddPhotoLibraryPath(ctx, comic, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	if _, err = s.AddPhotoLibraryPath(ctx, photo, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddLibraryPath(ctx, video, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddComicLibraryPath(ctx, video, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	cat, err := s.LibraryViews(ctx)
	if err != nil || len(cat.Paths) != 5 {
		t.Fatal(cat, err)
	}
	want := map[string]string{a: "anime", b: "series", comic: "comic", photo: "photo", video: "video"}
	for _, p := range cat.Paths {
		if p.MediaType != want[p.Path] {
			t.Fatal(p)
		}
	}
}
