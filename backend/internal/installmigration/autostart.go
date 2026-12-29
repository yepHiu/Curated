package installmigration

import (
	"errors"
	"fmt"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/portable"
	"curated-backend/internal/processlock"
)

// startupKey isolates the current user's Run value for installer tests.
type startupKey interface {
	StartupCommand() (string, error)
	SetStringValue(string, string) error
	DeleteValue(string) error
}

// enableInstalledServerLogin updates the active library under the Server's runtime lock.
// Only a newly written Run value may be rolled back if saving preferences fails.
func enableInstalledServerLogin(base, hostSettings, command string, key startupKey) error {
	lock, err := processlock.Acquire(base + ".runtime.lock")
	if err != nil {
		return err
	}
	defer lock.Release()
	state, err := portable.Status(base)
	if err != nil {
		return err
	}
	_, settings := portable.Paths(base, hostSettings, state.Active)
	current, err := key.StartupCommand()
	if err != nil {
		return err
	}
	if current != "" && !strings.EqualFold(current, command) {
		return errors.New("Curated startup belongs to a different application or installation")
	}
	if current == "" {
		if err := key.SetStringValue("Curated", command); err != nil {
			return err
		}
	}
	err = config.WriteLibrarySettingsMerge(settings, func(values map[string]any) error {
		// Preserve all unrelated preferences, including unknown settings from newer releases.
		values["launchAtLogin"] = true
		return nil
	})
	if err != nil && current == "" {
		if value, readErr := key.StartupCommand(); readErr != nil {
			return errors.Join(err, readErr)
		} else if value == command {
			if rollbackErr := key.DeleteValue("Curated"); rollbackErr != nil {
				return errors.Join(err, fmt.Errorf("undo login registration: %w", rollbackErr))
			}
		}
	}
	return err
}
