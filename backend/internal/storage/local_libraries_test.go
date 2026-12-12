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
