//go:build release

package config

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestReleaseDataDirectories(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CURATED_DATA_DIR", "")
	t.Setenv("HOME", root)
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "Local"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg"))

	switch runtime.GOOS {
	case "windows":
		checkReleaseDirectories(t, filepath.Join(root, "Local", "Curated"))
	case "darwin":
		checkReleaseDirectories(t, filepath.Join(root, "Library", "Application Support", "Curated"))
	case "linux":
		checkReleaseDirectories(t, filepath.Join(root, "xdg", "curated"))
		t.Setenv("XDG_DATA_HOME", "")
		checkReleaseDirectories(t, filepath.Join(root, ".local", "share", "curated"))
	}

	data := filepath.Join(root, "mounted-data")
	t.Setenv("CURATED_DATA_DIR", data)
	checkReleaseDirectories(t, data)
}

func checkReleaseDirectories(t *testing.T, root string) {
	t.Helper()
	cfg := Default()
	for _, path := range []struct{ got, relative string }{
		{cfg.LogDir, "logs"},
		{cfg.DatabasePath, "data/curated.db"},
		{cfg.CacheDir, "cache"},
		{cfg.Player.StreamSessionRoot, "cache/playback-sessions"},
		{DefaultLibrarySettingsPath(), "config/library-config.cfg"},
		{DefaultBackupDirectory(), "backups"},
	} {
		if want := filepath.Join(root, path.relative); path.got != want {
			t.Errorf("release path for %s = %q, want %q", path.relative, path.got, want)
		}
	}
}
