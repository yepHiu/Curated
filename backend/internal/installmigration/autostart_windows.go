//go:build windows

package installmigration

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/launchprofile"
	"golang.org/x/sys/windows/registry"
)

// serverStartupKey reads and updates the same Run key for the signed-in user.
type serverStartupKey struct{ registry.Key }

// StartupCommand treats only a missing value as available for registration.
func (k serverStartupKey) StartupCommand() (string, error) {
	value, _, err := k.GetStringValue("Curated")
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err == nil && value == "" {
		return "", errors.New("existing Curated startup value is empty")
	}
	return value, err
}

// EnableServerLogin resolves the same migrated profile and settings location as Server startup.
func EnableServerLogin(directory string) error {
	registered, err := componentDirectory("Server")
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(directory), filepath.Clean(registered)) {
		return errors.New("Server installation location changed")
	}
	exe := filepath.Join(registered, "curated.exe")
	if file, err := os.Lstat(exe); err != nil || !file.Mode().IsRegular() {
		return errors.New("installed Server is missing")
	}
	profile, err := launchprofile.Resolve(launchprofile.Path(os.Getenv("LOCALAPPDATA")), "", os.Getenv("CURATED_DATA_DIR"))
	if err != nil {
		return err
	}
	configPath := ""
	if profile != nil {
		if err := os.Setenv("CURATED_DATA_DIR", profile.DataRoot); err != nil {
			return err
		}
		configPath = profile.ConfigPath
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if profile != nil && cfg.DatabasePath != profile.DatabasePath {
		return errors.New("migrated database location changed")
	}
	settings := config.DefaultLibrarySettingsPath()
	if !filepath.IsAbs(cfg.DatabasePath) || !filepath.IsAbs(settings) {
		return errors.New("Server data paths must be absolute")
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return enableInstalledServerLogin(cfg.DatabasePath, settings, `"`+exe+`" -mode tray -autostart`, serverStartupKey{key})
}
