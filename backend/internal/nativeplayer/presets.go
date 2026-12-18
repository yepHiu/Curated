package nativeplayer

import (
	"path/filepath"
	"strings"
)

// NormalizePreset maps a preset value and command path to a canonical preset name.
func NormalizePreset(value string, command string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "mpv":
		return "mpv"
	case "potplayer":
		return "potplayer"
	case "custom":
		return "custom"
	}

	cmdLower := strings.ToLower(filepath.Base(strings.TrimSpace(command)))
	switch {
	case strings.Contains(cmdLower, "potplayer"):
		return "potplayer"
	case cmdLower == "", strings.Contains(cmdLower, "mpv"):
		return "mpv"
	default:
		return "custom"
	}
}

// DefaultCommandForPreset returns the default executable name for a given preset.
func DefaultCommandForPreset(preset string) string {
	switch NormalizePreset(preset, "") {
	case "potplayer":
		return "PotPlayerMini64.exe"
	default:
		return "mpv"
	}
}
