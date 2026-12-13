package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
)

func TestLocalRootExclusion(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0074")
	if err := s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	a, b := filepath.Join(root, "home"), filepath.Join(root, "home2")
	for _, p := range []string{a, b, filepath.Join(a, "sub")} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddLibraryPath(ctx, b, ""); err != nil {
		t.Fatal(err)
	}
	input := contracts.LocalLibraryInput{Name: "Family", Profile: "filename", Roots: []string{a}}
	release := s.ReserveLegacyScan()
	_, err := s.SaveLocalLibrary(ctx, "", input)
	release()
	if !errors.Is(err, ErrLibraryConflict) {
		t.Fatal(err)
	}
	id, err := s.SaveLocalLibrary(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	input.Name = "Other"
	for _, path := range []string{root, a, b, filepath.Join(a, "sub")} {
		input.Roots = []string{path}
		if _, err = s.SaveLocalLibrary(ctx, "", input); !errors.Is(err, ErrLibraryOverlap) {
			t.Fatalf("accepted %s: %v", path, err)
		}
	}
	if _, err = s.AddLibraryPath(ctx, root, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	if _, err = s.AddPhotoLibraryPath(ctx, a, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	if _, err = s.AddComicLibraryPath(ctx, a, ""); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if os.Symlink(a, alias) == nil {
		if err = s.CheckLegacyPaths(ctx, []string{filepath.Join(alias, "missing")}); !errors.Is(err, ErrLibraryOverlap) {
			t.Fatal(err)
		}
	}
	if _, err = s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "AB-123", Path: filepath.Join(a, "AB-123.mp4")}); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatal(err)
	}
	input.Roots = []string{a}
	if _, err = s.SaveLocalLibrary(ctx, id, input); err != nil {
		t.Fatal(err)
	}
	libs, err := s.LocalLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].Name != "Other" || libs[0].Revision != 2 {
		t.Fatal(libs, err)
	}
	if err = s.DeleteLocalLibrary(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteLocalLibrary(ctx, contracts.LegacyMovieLibraryID); err == nil {
		t.Fatal("legacy delete")
	}
}

func TestCachedLegacyStreamRejectsLocalReplacement(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0075")
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	local, legacy := t.TempDir(), t.TempDir()
	if _, err := s.AddLibraryPath(ctx, legacy, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLocalLibrary(ctx, "", contracts.LocalLibraryInput{Name: "Family", Profile: "filename", Roots: []string{local}}); err != nil {
		t.Fatal(err)
	}
	path, other := filepath.Join(legacy, "AB-123.mp4"), filepath.Join(local, "private.mp4")
	for _, p := range []string{path, other} {
		if err := os.WriteFile(p, []byte("movie"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	item, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "AB-123", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolvePrimaryVideoPath(ctx, item.MovieID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Skip(err)
	}
	if _, err := s.ResolvePrimaryVideoPath(ctx, item.MovieID); !errors.Is(err, ErrMovieVideoForbidden) {
		t.Fatal(err)
	}
}

func TestLocalFileIdentityUpgradeAndMoves(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0075")
	root := t.TempDir()
	execFixture(t, s, `INSERT INTO local_movie_libraries(id,name,profile) VALUES('L','Films','filename')`)
	execFixture(t, s, `INSERT INTO local_movie_roots VALUES('L',?)`, root)
	execFixture(t, s, `INSERT INTO local_movies(id,library_id,root,relative_path,title,year,user_title,position_sec) VALUES('old','L',?,'a.mp4','a',0,'Holiday',33)`, root)
	if err := s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	lib := contracts.LocalLibrary{ID: "L", Revision: 1}
	entry := func(name, key string) LocalIndexEntry {
		return LocalIndexEntry{Root: root, RelativePath: name + ".mp4", Title: name, FileKey: key}
	}
	scan := func(entries ...LocalIndexEntry) {
		t.Helper()
		if err := s.IndexLocalMovies(ctx, lib, entries); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path string, n int) {
		t.Helper()
		_, rel, err := s.LocalMediaPath(ctx, "L", "old")
		if err != nil || rel != path+".mp4" {
			t.Fatal(rel, err)
		}
		m, err := s.LocalMovie(ctx, "L", "old")
		if err != nil || m.Title != "Holiday" || m.Position != 33 {
			t.Fatal(m, err)
		}
		if _, total, err := s.LocalMovies(ctx, "L", "", 20, 0); err != nil || total != n {
			t.Fatal(total, err)
		}
	}
	check("a", 1)
	scan(entry("a", "first"), entry("b", "second"))
	scan(entry("a", "second"), entry("b", "first"))
	check("b", 2)
	scan(entry("b", "third"), entry("c", "first"))
	check("c", 3)
	// An occupied destination rolls back the entire batch, including temporary paths.
	if err := s.IndexLocalMovies(ctx, lib, []LocalIndexEntry{entry("a", "first")}); !errors.Is(err, ErrLibraryConflict) {
		t.Fatal(err)
	}
	check("c", 3)
	scan(entry("d", "first"), entry("e", "first"))
	check("c", 5)
	scan(entry("f", "first"))
	check("c", 6)
}

// Branch upgrades must preserve explicit local grants and never silently
// authorize a newly added source, including when the media is offline.
func TestLocalGrantUpgrade(t *testing.T) {
	ctx := context.Background()
	for _, version := range []string{"0077", "0078"} {
		t.Run(version, func(t *testing.T) {
			s := legacyStore(t, version)
			root := filepath.Join(t.TempDir(), "offline")
			execFixture(t, s, `INSERT INTO local_movie_libraries(id,name,profile) VALUES('L','Films','filename')`)
			execFixture(t, s, `INSERT INTO local_movie_roots VALUES('L',?)`, root)
			execFixture(t, s, `INSERT INTO local_movies(id,library_id,root,relative_path,title,year,position_sec,duration_sec) VALUES('old','L',?,'a.mp4','a',0,33,100)`, root)
			execFixture(t, s, `INSERT INTO local_file_identity VALUES('old','original')`)
			execFixture(t, s, `INSERT INTO local_nfo_grants VALUES('L')`)
			execFixture(t, s, `INSERT INTO local_nfo_metadata VALUES('old','L','Title',2020,'imdb:tt123')`)
			sidecars := version == "0078"
			if sidecars {
				execFixture(t, s, `INSERT INTO local_sidecar_grants VALUES('L')`)
				execFixture(t, s, `INSERT INTO local_sidecars VALUES('old','L','.jpg','.vtt')`)
			}
			for range 2 {
				if err := s.MigrateForStartup(ctx); err != nil {
					t.Fatal(err)
				}
				libs, err := s.LocalLibraries(ctx)
				if err != nil || len(libs) != 1 || libs[0].AllowWikidata || libs[0].ReadSidecars != sidecars || !libs[0].ReadNFO {
					t.Fatal(libs, err)
				}
				m, err := s.LocalMovie(ctx, "L", "old")
				if err != nil || m.Title != "Title" || m.Position != 33 || m.Year != 2020 || m.ExternalID != "imdb:tt123" || m.HasPoster != sidecars || m.HasSubtitle != sidecars || m.AllowWikidata {
					t.Fatal(m, err)
				}
			}
		})
	}
}
