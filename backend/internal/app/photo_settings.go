package app

import (
	"fmt"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

// PhotoLibraryEnabled reports whether the optional photo book library domain is enabled.
func (a *App) PhotoLibraryEnabled() bool {
	a.photoLibraryEnabledMu.RLock()
	defer a.photoLibraryEnabledMu.RUnlock()
	return a.photoLibraryEnabled
}

// AutoPhotoLibraryWatch reports whether future directory watching may queue photo scans.
func (a *App) AutoPhotoLibraryWatch() bool {
	a.autoPhotoLibraryWatchMu.RLock()
	defer a.autoPhotoLibraryWatchMu.RUnlock()
	return a.autoPhotoLibraryWatch
}

// DefaultPhotoImportLibraryPathID returns the configured photo_library_paths row id used by photo import.
func (a *App) DefaultPhotoImportLibraryPathID() string {
	a.defaultPhotoImportLibraryPathIDMu.RLock()
	defer a.defaultPhotoImportLibraryPathIDMu.RUnlock()
	return strings.TrimSpace(a.defaultPhotoImportLibraryPathID)
}

// PhotoViewerSettings returns global default photo book viewer preferences exposed to Settings UI.
func (a *App) PhotoViewerSettings() contracts.PhotoViewerSettingsDTO {
	a.photoSettingsMu.RLock()
	defer a.photoSettingsMu.RUnlock()
	return photoViewerSettingsDTOFromConfig(a.cfg.PhotoViewer)
}

// PhotoCacheSettings returns photo book cache governance settings exposed to Settings UI.
func (a *App) PhotoCacheSettings() contracts.PhotoCacheSettingsDTO {
	a.photoSettingsMu.RLock()
	defer a.photoSettingsMu.RUnlock()
	return photoCacheSettingsDTOFromConfig(a.cfg.PhotoCache)
}

// SetPhotoLibraryEnabled persists the optional photo book library gate.
func (a *App) SetPhotoLibraryEnabled(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["photoLibraryEnabled"] = v
		return nil
	}); err != nil {
		return err
	}
	a.photoLibraryEnabledMu.Lock()
	a.photoLibraryEnabled = v
	a.cfg.PhotoLibraryEnabled = v
	a.photoLibraryEnabledMu.Unlock()
	if v && a.cfg.LibraryWatchOn() && a.AutoPhotoLibraryWatch() {
		return a.EnsurePhotoLibraryWatchRunning()
	}
	a.StopPhotoLibraryWatchLoop()
	return nil
}

// SetAutoPhotoLibraryWatch persists the photo fsnotify auto scan gate.
func (a *App) SetAutoPhotoLibraryWatch(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["autoPhotoLibraryWatch"] = v
		return nil
	}); err != nil {
		return err
	}
	a.autoPhotoLibraryWatchMu.Lock()
	a.autoPhotoLibraryWatch = v
	a.cfg.AutoPhotoLibraryWatch = v
	a.autoPhotoLibraryWatchMu.Unlock()
	if v && a.cfg.LibraryWatchOn() && a.PhotoLibraryEnabled() {
		return a.EnsurePhotoLibraryWatchRunning()
	}
	a.StopPhotoLibraryWatchLoop()
	return nil
}

// SetDefaultPhotoImportLibraryPathID persists the default photo import destination path id.
func (a *App) SetDefaultPhotoImportLibraryPathID(id string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	id = strings.TrimSpace(id)
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["defaultPhotoImportLibraryPathId"] = id
		return nil
	}); err != nil {
		return err
	}
	a.defaultPhotoImportLibraryPathIDMu.Lock()
	a.defaultPhotoImportLibraryPathID = id
	a.cfg.DefaultPhotoImportLibraryPathID = id
	a.defaultPhotoImportLibraryPathIDMu.Unlock()
	return nil
}

// SetPhotoViewerSettings persists global default photo book viewer preferences.
func (a *App) SetPhotoViewerSettings(v contracts.PhotoViewerSettingsDTO) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizePhotoViewerConfig(config.PhotoViewerConfig{
		Mode:      v.Mode,
		Fit:       v.Fit,
		Direction: v.Direction,
	})
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["photoViewer"] = map[string]any{
			"mode":      next.Mode,
			"fit":       next.Fit,
			"direction": next.Direction,
		}
		return nil
	}); err != nil {
		return err
	}
	a.photoSettingsMu.Lock()
	a.cfg.PhotoViewer = next
	a.photoSettingsMu.Unlock()
	return nil
}

// SetPhotoCacheSettings persists photo book cache governance settings.
func (a *App) SetPhotoCacheSettings(v contracts.PhotoCacheSettingsDTO) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizePhotoCacheConfig(config.PhotoCacheConfig{MaxBytes: v.MaxBytes})
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["photoCache"] = map[string]any{
			"maxBytes": next.MaxBytes,
		}
		return nil
	}); err != nil {
		return err
	}
	a.photoSettingsMu.Lock()
	a.cfg.PhotoCache = next
	a.photoSettingsMu.Unlock()
	return nil
}

func photoViewerSettingsDTOFromConfig(v config.PhotoViewerConfig) contracts.PhotoViewerSettingsDTO {
	n := config.NormalizePhotoViewerConfig(v)
	return contracts.PhotoViewerSettingsDTO{
		Mode:      n.Mode,
		Fit:       n.Fit,
		Direction: n.Direction,
	}
}

func photoCacheSettingsDTOFromConfig(v config.PhotoCacheConfig) contracts.PhotoCacheSettingsDTO {
	n := config.NormalizePhotoCacheConfig(v)
	return contracts.PhotoCacheSettingsDTO{MaxBytes: n.MaxBytes}
}
