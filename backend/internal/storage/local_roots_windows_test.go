package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/executil"
)

// Junction creation does not require Developer Mode. Use only the test's
// private directories and pass names as values rather than shell expressions.
func TestLocalWindowsJunction(t *testing.T) {
	ctx := context.Background()
	s := legacyStore(t, "0074")
	if err := s.MigrateForStartup(ctx); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	alias := filepath.Join(t.TempDir(), "library junction")
	cmd := executil.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `New-Item -ItemType Junction -Path $env:TEST_JUNCTION -Target $env:TEST_TARGET -ErrorAction Stop`)
	cmd.Env = append(os.Environ(), "TEST_JUNCTION="+alias, "TEST_TARGET="+target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create test junction: %v: %s", err, out)
	}
	defer os.Remove(alias)
	input := contracts.LocalLibraryInput{Name: "Family", Profile: "filename", Roots: []string{target}}
	if _, err := s.SaveLocalLibrary(ctx, "", input); err != nil {
		t.Fatal(err)
	}
	input.Name = "Other"
	input.Roots = []string{alias}
	if _, err := s.SaveLocalLibrary(ctx, "", input); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatalf("junction entered a second library: %v", err)
	}
	if err := s.CheckLegacyPaths(ctx, []string{filepath.Join(alias, "offline")}); !errors.Is(err, ErrLibraryOverlap) {
		t.Fatalf("missing child under junction: %v", err)
	}
}
