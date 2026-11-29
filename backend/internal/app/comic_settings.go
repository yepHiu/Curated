package app

import (
	"fmt"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

// ComicLibraryEnabled reports whether the optional comic library domain is enabled.
func (a *App) ComicLibraryEnabled() bool {
	a.comicLibraryEnabledMu.RLock()
	defer a.comicLibraryEnabledMu.RUnlock()
	return a.comicLibraryEnabled
}

// AutoComicLibraryWatch reports whether directory watching may queue comic scans for new archives under comic roots.
func (a *App) AutoComicLibraryWatch() bool {
	a.autoComicLibraryWatchMu.RLock()
	defer a.autoComicLibraryWatchMu.RUnlock()
	return a.autoComicLibraryWatch
}

// DefaultComicImportLibraryPathID returns the configured comic_library_paths row id used by comic import.
func (a *App) DefaultComicImportLibraryPathID() string {
	a.defaultComicImportLibraryPathIDMu.RLock()
	defer a.defaultComicImportLibraryPathIDMu.RUnlock()
	return strings.TrimSpace(a.defaultComicImportLibraryPathID)
}

// ComicReaderSettings returns global default comic reader preferences exposed to Settings UI.
func (a *App) ComicReaderSettings() contracts.ComicReaderSettingsDTO {
	a.comicSettingsMu.RLock()
	defer a.comicSettingsMu.RUnlock()
	return comicReaderSettingsDTOFromConfig(a.cfg.ComicReader)
}

// ComicCacheSettings returns comic cache governance settings exposed to Settings UI.
func (a *App) ComicCacheSettings() contracts.ComicCacheSettingsDTO {
	a.comicSettingsMu.RLock()
	defer a.comicSettingsMu.RUnlock()
	return comicCacheSettingsDTOFromConfig(a.cfg.ComicCache)
}

// SetComicLibraryEnabled persists the optional comic library gate.
func (a *App) SetComicLibraryEnabled(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["comicLibraryEnabled"] = v
		return nil
	}); err != nil {
		return err
	}
	a.comicLibraryEnabledMu.Lock()
	a.comicLibraryEnabled = v
	a.cfg.ComicLibraryEnabled = v
	a.comicLibraryEnabledMu.Unlock()
	if v && a.cfg.LibraryWatchOn() && a.AutoComicLibraryWatch() {
		return a.EnsureComicLibraryWatchRunning()
	}
	a.StopComicLibraryWatchLoop()
	return nil
}

// SetAutoComicLibraryWatch persists the comic fsnotify auto scan gate.
func (a *App) SetAutoComicLibraryWatch(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["autoComicLibraryWatch"] = v
		return nil
	}); err != nil {
		return err
	}
	a.autoComicLibraryWatchMu.Lock()
	a.autoComicLibraryWatch = v
	a.cfg.AutoComicLibraryWatch = v
	a.autoComicLibraryWatchMu.Unlock()
	if v && a.cfg.LibraryWatchOn() && a.ComicLibraryEnabled() {
		return a.EnsureComicLibraryWatchRunning()
	}
	a.StopComicLibraryWatchLoop()
	return nil
}

// SetDefaultComicImportLibraryPathID persists the default comic import destination path id.
func (a *App) SetDefaultComicImportLibraryPathID(id string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	id = strings.TrimSpace(id)
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["defaultComicImportLibraryPathId"] = id
		return nil
	}); err != nil {
		return err
	}
	a.defaultComicImportLibraryPathIDMu.Lock()
	a.defaultComicImportLibraryPathID = id
	a.cfg.DefaultComicImportLibraryPathID = id
	a.defaultComicImportLibraryPathIDMu.Unlock()
	return nil
}

// SetComicReaderSettings persists global default comic reader preferences.
func (a *App) SetComicReaderSettings(v contracts.ComicReaderSettingsDTO) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizeComicReaderConfig(config.ComicReaderConfig{
		Mode:      v.Mode,
		Fit:       v.Fit,
		Direction: v.Direction,
	})
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["comicReader"] = map[string]any{
			"mode":      next.Mode,
			"fit":       next.Fit,
			"direction": next.Direction,
		}
		return nil
	}); err != nil {
		return err
	}
	a.comicSettingsMu.Lock()
	a.cfg.ComicReader = next
	a.comicSettingsMu.Unlock()
	return nil
}

// SetComicCacheSettings persists comic cache governance settings.
func (a *App) SetComicCacheSettings(v contracts.ComicCacheSettingsDTO) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizeComicCacheConfig(config.ComicCacheConfig{MaxBytes: v.MaxBytes})
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["comicCache"] = map[string]any{
			"maxBytes": next.MaxBytes,
		}
		return nil
	}); err != nil {
		return err
	}
	a.comicSettingsMu.Lock()
	a.cfg.ComicCache = next
	a.comicSettingsMu.Unlock()
	return nil
}

func comicReaderSettingsDTOFromConfig(v config.ComicReaderConfig) contracts.ComicReaderSettingsDTO {
	n := config.NormalizeComicReaderConfig(v)
	return contracts.ComicReaderSettingsDTO{
		Mode:      n.Mode,
		Fit:       n.Fit,
		Direction: n.Direction,
	}
}

func comicCacheSettingsDTOFromConfig(v config.ComicCacheConfig) contracts.ComicCacheSettingsDTO {
	n := config.NormalizeComicCacheConfig(v)
	return contracts.ComicCacheSettingsDTO{MaxBytes: n.MaxBytes}
}
