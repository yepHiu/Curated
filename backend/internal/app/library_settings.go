package app

import (
	"fmt"
	"strings"

	"go.uber.org/zap/zapcore"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/desktop"
	"curated-backend/internal/proxyenv"
)

var (
	launchAtLoginSupportedFn = desktop.LaunchAtLoginSupported
	syncLaunchAtLoginFn      = desktop.SyncLaunchAtLogin
)

// OrganizeLibrary returns whether scan/scrape should move files and write NFO/assets into 番号 folders.
func (a *App) OrganizeLibrary() bool {
	a.organizeMu.RLock()
	defer a.organizeMu.RUnlock()
	return a.organizeLibrary
}

// SetOrganizeLibrary persists organizeLibrary to library-config.cfg, then updates in-memory state.
// Fails without mutating memory if the file cannot be written.
func (a *App) SetOrganizeLibrary(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["organizeLibrary"] = v
		return nil
	}); err != nil {
		return err
	}

	a.organizeMu.Lock()
	a.organizeLibrary = v
	a.cfg.OrganizeLibrary = v
	a.organizeMu.Unlock()
	return nil
}

// AutoLibraryWatch reports whether directory watching may queue scans for new files under library roots.
func (a *App) AutoLibraryWatch() bool {
	a.autoLibraryWatchMu.RLock()
	defer a.autoLibraryWatchMu.RUnlock()
	return a.autoLibraryWatch
}

// AutoActorProfileScrape reports whether movie metadata scrapes may auto-enqueue missing actor profiles.
func (a *App) AutoActorProfileScrape() bool {
	a.autoActorProfileScrapeMu.RLock()
	defer a.autoActorProfileScrapeMu.RUnlock()
	return a.autoActorProfileScrape
}

// AutoDownloadUpdates reports whether startup update checks may download and verify newer installers.
func (a *App) AutoDownloadUpdates() bool {
	a.autoDownloadUpdatesMu.RLock()
	defer a.autoDownloadUpdatesMu.RUnlock()
	return a.autoDownloadUpdates
}

// LaunchAtLogin reports whether the persisted login autostart preference is enabled.
func (a *App) LaunchAtLogin() bool {
	a.launchAtLoginMu.RLock()
	defer a.launchAtLoginMu.RUnlock()
	return a.launchAtLogin
}

// LaunchAtLoginSupported reports whether the current runtime can safely manage OS login autostart.
func (a *App) LaunchAtLoginSupported() bool {
	return launchAtLoginSupportedFn()
}

// CuratedFrameExportFormat returns the current curated-frame export output format.
func (a *App) CuratedFrameExportFormat() string {
	a.curatedFrameExportFormatMu.RLock()
	defer a.curatedFrameExportFormatMu.RUnlock()
	return config.NormalizeCuratedFrameExportFormat(a.curatedFrameExportFormat)
}

// CuratedFrameExportMode returns the default curated-frame export mode.
func (a *App) CuratedFrameExportMode() string {
	a.curatedFrameExportModeMu.RLock()
	defer a.curatedFrameExportModeMu.RUnlock()
	return config.NormalizeCuratedFrameExportMode(a.curatedFrameExportMode)
}

// DefaultImportLibraryPathID returns the configured library_paths row id used by movie import.
func (a *App) DefaultImportLibraryPathID() string {
	a.defaultImportLibraryPathIDMu.RLock()
	defer a.defaultImportLibraryPathIDMu.RUnlock()
	return strings.TrimSpace(a.defaultImportLibraryPathID)
}

// BackupDirectory returns the remembered destination directory for backup packages.
func (a *App) BackupDirectory() string {
	a.backupDirectoryMu.RLock()
	defer a.backupDirectoryMu.RUnlock()
	return strings.TrimSpace(a.backupDirectory)
}

// SetAutoLibraryWatch persists autoLibraryWatch to library-config.cfg, updates in-memory state, and starts/stops the watcher loop when yaml allows watching.
func (a *App) SetAutoLibraryWatch(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["autoLibraryWatch"] = v
		return nil
	}); err != nil {
		return err
	}
	a.autoLibraryWatchMu.Lock()
	a.autoLibraryWatch = v
	a.cfg.AutoLibraryWatch = v
	a.autoLibraryWatchMu.Unlock()
	if v && a.cfg.LibraryWatchOn() {
		return a.EnsureLibraryWatchRunning()
	}
	a.StopLibraryWatchLoop()
	return nil
}

// SetAutoActorProfileScrape persists autoActorProfileScrape to library-config.cfg and updates in-memory state.
func (a *App) SetAutoActorProfileScrape(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["autoActorProfileScrape"] = v
		return nil
	}); err != nil {
		return err
	}
	a.autoActorProfileScrapeMu.Lock()
	a.autoActorProfileScrape = v
	a.cfg.AutoActorProfileScrape = v
	a.autoActorProfileScrapeMu.Unlock()
	if v {
		go a.enqueueMissingLibraryActorProfileSweep(a.autoActorSweepContext())
	}
	return nil
}

// SetAutoDownloadUpdates persists autoDownloadUpdates to library-config.cfg and updates in-memory state.
func (a *App) SetAutoDownloadUpdates(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["autoDownloadUpdates"] = v
		return nil
	}); err != nil {
		return err
	}
	a.autoDownloadUpdatesMu.Lock()
	a.autoDownloadUpdates = v
	a.cfg.AutoDownloadUpdates = v
	a.autoDownloadUpdatesMu.Unlock()
	return nil
}

// SetLaunchAtLogin persists launchAtLogin to library-config.cfg, synchronizes the OS autostart entry,
// and only updates in-memory state after both steps succeed.
func (a *App) SetLaunchAtLogin(v bool) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if v && !a.LaunchAtLoginSupported() {
		return fmt.Errorf("launch at login is not supported in this runtime")
	}

	prev := a.LaunchAtLogin()
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["launchAtLogin"] = v
		return nil
	}); err != nil {
		return err
	}
	if err := syncLaunchAtLoginFn(v); err != nil {
		revertErr := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
			m["launchAtLogin"] = prev
			return nil
		})
		if revertErr != nil {
			return fmt.Errorf("sync launch at login: %w (revert settings: %v)", err, revertErr)
		}
		return fmt.Errorf("sync launch at login: %w", err)
	}

	a.launchAtLoginMu.Lock()
	a.launchAtLogin = v
	a.cfg.LaunchAtLogin = v
	a.launchAtLoginMu.Unlock()
	return nil
}

// SetCuratedFrameExportFormat persists the curated-frame export format to library-config.cfg and updates memory.
func (a *App) SetCuratedFrameExportFormat(v string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizeCuratedFrameExportFormat(v)
	if strings.TrimSpace(strings.ToLower(v)) != next {
		return fmt.Errorf(`curatedFrameExportFormat must be one of "jpg", "webp", or "png"`)
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["curatedFrameExportFormat"] = next
		return nil
	}); err != nil {
		return err
	}
	a.curatedFrameExportFormatMu.Lock()
	a.curatedFrameExportFormat = next
	a.cfg.CuratedFrameExportFormat = next
	a.curatedFrameExportFormatMu.Unlock()
	return nil
}

// SetCuratedFrameExportMode persists the default curated-frame export mode and updates memory.
func (a *App) SetCuratedFrameExportMode(v string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	next := config.NormalizeCuratedFrameExportMode(v)
	if strings.TrimSpace(strings.ToLower(v)) != next {
		return fmt.Errorf(`curatedFrameExportMode must be one of "raw" or "watermarked"`)
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["curatedFrameExportMode"] = next
		return nil
	}); err != nil {
		return err
	}
	a.curatedFrameExportModeMu.Lock()
	a.curatedFrameExportMode = next
	a.cfg.CuratedFrameExportMode = next
	a.curatedFrameExportModeMu.Unlock()
	return nil
}

// SetDefaultImportLibraryPathID persists the default import destination library path id.
func (a *App) SetDefaultImportLibraryPathID(id string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	id = strings.TrimSpace(id)
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["defaultImportLibraryPathId"] = id
		return nil
	}); err != nil {
		return err
	}
	a.defaultImportLibraryPathIDMu.Lock()
	a.defaultImportLibraryPathID = id
	a.cfg.DefaultImportLibraryPathID = id
	a.defaultImportLibraryPathIDMu.Unlock()
	return nil
}

// SetBackupDirectory persists the remembered backup destination directory.
// An empty value clears the preference; path validation is performed by the HTTP boundary.
func (a *App) SetBackupDirectory(directory string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	directory = strings.TrimSpace(directory)
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["backupDirectory"] = directory
		return nil
	}); err != nil {
		return err
	}
	a.backupDirectoryMu.Lock()
	a.backupDirectory = directory
	a.cfg.BackupDirectory = directory
	a.backupDirectoryMu.Unlock()
	return nil
}

// Proxy returns the current HTTP proxy configuration.
func (a *App) Proxy() config.ProxyConfig {
	a.proxyMu.RLock()
	defer a.proxyMu.RUnlock()
	return a.cfg.Proxy
}

// SetProxy persists the proxy configuration to library-config.cfg and updates memory.
func (a *App) SetProxy(p config.ProxyConfig) error {
	normalized, err := config.NormalizeProxy(p)
	if err != nil {
		return err
	}
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.librarySettingsPath == "" {
		return fmt.Errorf("library settings path not configured")
	}
	if err := config.WriteLibrarySettingsMerge(a.librarySettingsPath, func(m map[string]any) error {
		m["proxy"] = normalized
		return nil
	}); err != nil {
		return err
	}
	a.cfg.Proxy = normalized
	proxyenv.Sync(normalized, a.logger)
	return nil
}

// BackendLogSettings returns current backend log fields (merged config + library-config.cfg).
func (a *App) BackendLogSettings() contracts.BackendLogSettingsDTO {
	return contracts.BackendLogSettingsDTO{
		LogDir:        config.ResolveLogDir(a.cfg.LogDir),
		LogFilePrefix: a.cfg.LogFilePrefix,
		LogMaxAgeDays: a.cfg.LogMaxAgeDays,
		LogLevel:      a.cfg.LogLevel,
	}
}

// SetBackendLogPatch merges patch into current values, persists to library-config.cfg, and updates memory.
// Changing retention/level takes effect after backend restart. The directory is managed by the app.
func (a *App) SetBackendLogPatch(p contracts.PatchBackendLogSettings) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	nextPrefix := a.cfg.LogFilePrefix
	nextMaxAge := a.cfg.LogMaxAgeDays
	nextLevel := a.cfg.LogLevel
	if p.LogFilePrefix != nil {
		nextPrefix = strings.TrimSpace(*p.LogFilePrefix)
	}
	if p.LogMaxAgeDays != nil {
		nextMaxAge = *p.LogMaxAgeDays
		if nextMaxAge < 0 {
			return fmt.Errorf("logMaxAgeDays must be non-negative")
		}
	}
	if p.LogLevel != nil {
		lvl := strings.TrimSpace(*p.LogLevel)
		if lvl == "" {
			lvl = "info"
		}
		var zl zapcore.Level
		if err := zl.UnmarshalText([]byte(lvl)); err != nil {
			return fmt.Errorf("invalid logLevel: %w", err)
		}
		nextLevel = lvl
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		delete(m, "logDir")
		if strings.TrimSpace(nextPrefix) == "" {
			delete(m, "logFilePrefix")
		} else {
			m["logFilePrefix"] = nextPrefix
		}
		if nextMaxAge <= 0 {
			delete(m, "logMaxAgeDays")
		} else {
			m["logMaxAgeDays"] = nextMaxAge
		}
		m["logLevel"] = nextLevel
		return nil
	}); err != nil {
		return err
	}
	a.cfg.LogDir = config.DefaultLogDir()
	a.cfg.LogFilePrefix = nextPrefix
	a.cfg.LogMaxAgeDays = nextMaxAge
	a.cfg.LogLevel = nextLevel
	return nil
}
