//go:build headless

package app

import (
	"testing"

	"curated-backend/internal/config"
)

func TestHeadlessDisablesHostIntegrations(t *testing.T) {
	cfg := config.Default()
	cfg.Player.NativePlayerEnabled = true
	cfg.Player.PreferNativePlayer = true
	a := &App{cfg: cfg}
	a.initDesktopServices()
	if a.updateProvider() != nil || a.nativeLauncher() != nil || a.LaunchAtLoginSupported() {
		t.Fatal("desktop services registered in headless build")
	}
	if result, err := a.LaunchNativePlayback(t.Context(), "example", 0); err == nil || result.OK {
		t.Fatal("headless actions must reject launching a player on the server")
	}
	if settings := a.PlayerSettings(); settings.NativePlayerEnabled || settings.PreferNativePlayer {
		t.Fatal("desktop preferences must not enable playback on the server host")
	}
}
