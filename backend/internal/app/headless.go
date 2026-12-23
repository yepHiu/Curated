//go:build headless

package app

import (
	"context"
	"errors"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/server"
)

const desktopAvailable = false

var launchAtLoginSupportedFn = func() bool { return false }
var syncLaunchAtLoginFn = func(enabled bool) error {
	if enabled {
		return errors.New("launch at login is unavailable on a headless Server")
	}
	return nil
}

type desktopServices struct{}

func (*App) initDesktopServices()                          {}
func (*App) applyNativeSettings(config.PlayerConfig)       {}
func (*App) nativeLauncher() server.NativePlaybackLauncher { return nil }
func (*App) updateProvider() server.AppUpdateProvider      { return nil }

// LaunchNativePlayback rejects host-side actions without linking a desktop player.
func (*App) LaunchNativePlayback(context.Context, string, float64) (contracts.NativePlaybackLaunchDTO, error) {
	return contracts.NativePlaybackLaunchDTO{}, errors.New("native playback on the host is unavailable on a headless Server")
}
