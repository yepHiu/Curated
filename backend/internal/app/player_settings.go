package app

import (
	"fmt"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/nativeplayer"
	"curated-backend/internal/playback"
)

// PlayerSettings returns current player/playback preferences exposed to Settings UI.
func (a *App) PlayerSettings() contracts.PlayerSettingsDTO {
	a.playerSettingsMu.RLock()
	defer a.playerSettingsMu.RUnlock()
	nativePreset := nativeplayer.NormalizePreset(a.cfg.Player.NativePlayerPreset, a.cfg.Player.NativePlayerCommand)
	nativeCommand := strings.TrimSpace(a.cfg.Player.NativePlayerCommand)
	if nativeCommand == "" {
		nativeCommand = nativeplayer.DefaultCommandForPreset(nativePreset)
	}
	ffmpegCommand := strings.TrimSpace(a.cfg.Player.FFmpegCommand)
	if ffmpegCommand == "" {
		ffmpegCommand = "ffmpeg"
	}
	seekForward := a.cfg.Player.SeekForwardStepSec
	if seekForward <= 0 {
		seekForward = 10
	}
	seekBackward := a.cfg.Player.SeekBackwardStepSec
	if seekBackward <= 0 {
		seekBackward = 10
	}
	forceStreamPush := a.cfg.Player.ForceStreamPush
	if !a.cfg.Player.StreamPushEnabled {
		forceStreamPush = false
	}
	return contracts.PlayerSettingsDTO{
		HardwareDecode:      a.cfg.Player.HardwareDecode,
		HardwareEncoder:     config.NormalizeHardwareEncoderPreference(a.cfg.Player.HardwareEncoder),
		NativePlayerPreset:  nativePreset,
		NativePlayerEnabled: a.cfg.Player.NativePlayerEnabled,
		NativePlayerCommand: nativeCommand,
		StreamPushEnabled:   a.cfg.Player.StreamPushEnabled,
		ForceStreamPush:     forceStreamPush,
		FFmpegCommand:       ffmpegCommand,
		PreferNativePlayer:  a.cfg.Player.PreferNativePlayer,
		SeekForwardStepSec:  seekForward,
		SeekBackwardStepSec: seekBackward,
	}
}

// SetPlayerSettingsPatch merges playback settings into library-config.cfg, updates in-memory config,
// and hot-applies native-player / HLS session runtime behavior for subsequent requests.
func (a *App) SetPlayerSettingsPatch(p contracts.PatchPlayerSettingsDTO) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}

	a.playerSettingsMu.RLock()
	next := a.cfg.Player
	a.playerSettingsMu.RUnlock()

	if p.HardwareDecode != nil {
		next.HardwareDecode = *p.HardwareDecode
	}
	if p.HardwareEncoder != nil {
		next.HardwareEncoder = config.NormalizeHardwareEncoderPreference(*p.HardwareEncoder)
	}
	if p.NativePlayerPreset != nil {
		next.NativePlayerPreset = nativeplayer.NormalizePreset(*p.NativePlayerPreset, next.NativePlayerCommand)
	}
	if p.NativePlayerEnabled != nil {
		next.NativePlayerEnabled = *p.NativePlayerEnabled
	}
	if p.NativePlayerCommand != nil {
		cmd := strings.TrimSpace(*p.NativePlayerCommand)
		if cmd == "" {
			cmd = nativeplayer.DefaultCommandForPreset(next.NativePlayerPreset)
		}
		next.NativePlayerCommand = cmd
	}
	if p.StreamPushEnabled != nil {
		next.StreamPushEnabled = *p.StreamPushEnabled
	}
	if p.ForceStreamPush != nil {
		next.ForceStreamPush = *p.ForceStreamPush
	}
	if p.FFmpegCommand != nil {
		cmd := strings.TrimSpace(*p.FFmpegCommand)
		if cmd == "" {
			cmd = "ffmpeg"
		}
		next.FFmpegCommand = cmd
	}
	if p.PreferNativePlayer != nil {
		next.PreferNativePlayer = *p.PreferNativePlayer
	}
	if p.SeekForwardStepSec != nil {
		if *p.SeekForwardStepSec <= 0 {
			return fmt.Errorf("seekForwardStepSec must be greater than 0")
		}
		next.SeekForwardStepSec = *p.SeekForwardStepSec
	}
	if p.SeekBackwardStepSec != nil {
		if *p.SeekBackwardStepSec <= 0 {
			return fmt.Errorf("seekBackwardStepSec must be greater than 0")
		}
		next.SeekBackwardStepSec = *p.SeekBackwardStepSec
	}

	next.NativePlayerPreset = nativeplayer.NormalizePreset(next.NativePlayerPreset, next.NativePlayerCommand)
	if strings.TrimSpace(next.NativePlayerCommand) == "" {
		next.NativePlayerCommand = nativeplayer.DefaultCommandForPreset(next.NativePlayerPreset)
	}
	if strings.TrimSpace(next.FFmpegCommand) == "" {
		next.FFmpegCommand = "ffmpeg"
	}
	next.HardwareEncoder = config.NormalizeHardwareEncoderPreference(next.HardwareEncoder)
	if next.SeekForwardStepSec <= 0 {
		next.SeekForwardStepSec = 10
	}
	if next.SeekBackwardStepSec <= 0 {
		next.SeekBackwardStepSec = 10
	}
	// Invariant: enabling StreamPushEnabled must never imply enabling ForceStreamPush (no auto-couple).
	// Only the converse is applied: when push is off, force-HLS is cleared.
	if !next.StreamPushEnabled {
		next.ForceStreamPush = false
	}

	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		playerMap, _ := m["player"].(map[string]any)
		if playerMap == nil {
			playerMap = map[string]any{}
		}
		playerMap["hardwareDecode"] = next.HardwareDecode
		playerMap["hardwareEncoder"] = next.HardwareEncoder
		playerMap["nativePlayerPreset"] = next.NativePlayerPreset
		playerMap["nativePlayerEnabled"] = next.NativePlayerEnabled
		playerMap["nativePlayerCommand"] = next.NativePlayerCommand
		playerMap["streamPushEnabled"] = next.StreamPushEnabled
		playerMap["forceStreamPush"] = next.ForceStreamPush
		playerMap["ffmpegCommand"] = next.FFmpegCommand
		playerMap["preferNativePlayer"] = next.PreferNativePlayer
		playerMap["seekForwardStepSec"] = next.SeekForwardStepSec
		playerMap["seekBackwardStepSec"] = next.SeekBackwardStepSec
		m["player"] = playerMap
		return nil
	}); err != nil {
		return err
	}

	a.playerSettingsMu.Lock()
	a.cfg.Player = next
	a.playerSettingsMu.Unlock()

	if a.player != nil {
		a.player.SetConfig(nativeplayer.Config{
			Enabled: next.NativePlayerEnabled,
			Preset:  next.NativePlayerPreset,
			Command: next.NativePlayerCommand,
			Args:    next.NativePlayerArgs,
		})
	}
	if a.streams != nil {
		a.streams.SetConfig(playback.Config{
			Enabled:         next.StreamPushEnabled,
			HardwareDecode:  next.HardwareDecode,
			HardwareEncoder: next.HardwareEncoder,
			FFmpegCommand:   next.FFmpegCommand,
			SessionRoot:     next.StreamSessionRoot,
		})
	}
	return nil
}
