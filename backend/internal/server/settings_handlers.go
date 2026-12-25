package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/logging"
	"curated-backend/internal/storage"
)

func (h *Handler) buildSettingsDTO(ctx context.Context) (contracts.SettingsDTO, error) {
	libraryPaths, err := h.store.ListLibraryPaths(ctx)
	if err != nil {
		return contracts.SettingsDTO{}, err
	}
	comicLibraryPaths, err := h.store.ListComicLibraryPaths(ctx)
	if err != nil {
		return contracts.SettingsDTO{}, err
	}
	photoLibraryPaths, err := h.store.ListPhotoLibraryPaths(ctx)
	if err != nil {
		return contracts.SettingsDTO{}, err
	}
	org := h.cfg.OrganizeLibrary
	if h.organizeLibraryCtl != nil {
		org = h.organizeLibraryCtl.OrganizeLibrary()
	}
	autoWatch := h.cfg.AutoLibraryWatch
	if h.autoLibraryWatchCtl != nil {
		autoWatch = h.autoLibraryWatchCtl.AutoLibraryWatch()
	}
	autoActorProfileScrape := h.cfg.AutoActorProfileScrape
	if h.autoActorProfileScrapeCtl != nil {
		autoActorProfileScrape = h.autoActorProfileScrapeCtl.AutoActorProfileScrape()
	}
	autoDownloadUpdates := h.cfg.AutoDownloadUpdates
	if h.autoDownloadUpdatesCtl != nil {
		autoDownloadUpdates = h.autoDownloadUpdatesCtl.AutoDownloadUpdates()
	}
	launchAtLogin := h.cfg.LaunchAtLogin
	launchAtLoginSupported := false
	if h.launchAtLoginCtl != nil {
		launchAtLogin = h.launchAtLoginCtl.LaunchAtLogin()
		launchAtLoginSupported = h.launchAtLoginCtl.LaunchAtLoginSupported()
	}
	discoveryEnabled := h.cfg.DiscoveryOn()
	if h.discoveryCtl != nil {
		discoveryEnabled = h.discoveryCtl.DiscoveryEnabled()
	}
	lanEnabled := h.cfg.LANEnabled
	lanListening := !config.HTTPAddrIsLoopback(h.cfg.HttpAddr)
	lanAccessURLs := config.LANAccessURLs(h.cfg.HttpAddr)
	if lanAccessURLs == nil {
		lanAccessURLs = []string{}
	}
	if h.lanAccessCtl != nil {
		lanEnabled = h.lanAccessCtl.LANEnabled()
		lanListening = h.lanAccessCtl.LANListening()
		lanAccessURLs = h.lanAccessCtl.LANAccessURLs()
		if lanAccessURLs == nil {
			lanAccessURLs = []string{}
		}
	}
	curatedFrameExportFormat := config.NormalizeCuratedFrameExportFormat(h.cfg.CuratedFrameExportFormat)
	if h.curatedFrameExportFormatCtl != nil {
		curatedFrameExportFormat = config.NormalizeCuratedFrameExportFormat(h.curatedFrameExportFormatCtl.CuratedFrameExportFormat())
	}
	curatedFrameExportMode := config.NormalizeCuratedFrameExportMode(h.cfg.CuratedFrameExportMode)
	if h.curatedFrameExportModeCtl != nil {
		curatedFrameExportMode = config.NormalizeCuratedFrameExportMode(h.curatedFrameExportModeCtl.CuratedFrameExportMode())
	}
	defaultImportLibraryPathID := strings.TrimSpace(h.cfg.DefaultImportLibraryPathID)
	if h.defaultImportLibraryPathCtl != nil {
		defaultImportLibraryPathID = strings.TrimSpace(h.defaultImportLibraryPathCtl.DefaultImportLibraryPathID())
	}
	backupDirectory := strings.TrimSpace(h.cfg.BackupDirectory)
	if h.backupDirectoryCtl != nil {
		backupDirectory = strings.TrimSpace(h.backupDirectoryCtl.BackupDirectory())
	}
	if backupDirectory == "" {
		backupDirectory = config.DefaultBackupDirectory()
	}
	comicLibraryEnabled := h.cfg.ComicLibraryEnabled
	autoComicLibraryWatch := h.cfg.AutoComicLibraryWatch
	defaultComicImportLibraryPathID := strings.TrimSpace(h.cfg.DefaultComicImportLibraryPathID)
	comicReader := comicReaderSettingsDTOFromConfig(h.cfg.ComicReader)
	comicCache := comicCacheSettingsDTOFromConfig(h.cfg.ComicCache)
	if h.comicSettingsCtl != nil {
		comicLibraryEnabled = h.comicSettingsCtl.ComicLibraryEnabled()
		autoComicLibraryWatch = h.comicSettingsCtl.AutoComicLibraryWatch()
		defaultComicImportLibraryPathID = strings.TrimSpace(h.comicSettingsCtl.DefaultComicImportLibraryPathID())
		comicReader = normalizeComicReaderSettingsDTO(h.comicSettingsCtl.ComicReaderSettings())
		comicCache = normalizeComicCacheSettingsDTO(h.comicSettingsCtl.ComicCacheSettings())
	}
	photoLibraryEnabled := h.cfg.PhotoLibraryEnabled
	autoPhotoLibraryWatch := h.cfg.AutoPhotoLibraryWatch
	defaultPhotoImportLibraryPathID := strings.TrimSpace(h.cfg.DefaultPhotoImportLibraryPathID)
	photoViewer := photoViewerSettingsDTOFromConfig(h.cfg.PhotoViewer)
	photoCache := photoCacheSettingsDTOFromConfig(h.cfg.PhotoCache)
	if h.photoSettingsCtl != nil {
		photoLibraryEnabled = h.photoSettingsCtl.PhotoLibraryEnabled()
		autoPhotoLibraryWatch = h.photoSettingsCtl.AutoPhotoLibraryWatch()
		defaultPhotoImportLibraryPathID = strings.TrimSpace(h.photoSettingsCtl.DefaultPhotoImportLibraryPathID())
		photoViewer = normalizePhotoViewerSettingsDTO(h.photoSettingsCtl.PhotoViewerSettings())
		photoCache = normalizePhotoCacheSettingsDTO(h.photoSettingsCtl.PhotoCacheSettings())
	}
	dto := contracts.SettingsDTO{
		LibraryPaths:                    libraryPaths,
		DefaultImportLibraryPathID:      defaultImportLibraryPathID,
		BackupDirectory:                 backupDirectory,
		ComicLibraryEnabled:             comicLibraryEnabled,
		AutoComicLibraryWatch:           autoComicLibraryWatch,
		ComicLibraryPaths:               comicLibraryPaths,
		DefaultComicImportLibraryPathID: defaultComicImportLibraryPathID,
		ComicReader:                     comicReader,
		ComicCache:                      comicCache,
		PhotoLibraryEnabled:             photoLibraryEnabled,
		AutoPhotoLibraryWatch:           autoPhotoLibraryWatch,
		PhotoLibraryPaths:               photoLibraryPaths,
		DefaultPhotoImportLibraryPathID: defaultPhotoImportLibraryPathID,
		PhotoViewer:                     photoViewer,
		PhotoCache:                      photoCache,
		Player: contracts.PlayerSettingsDTO{
			HardwareDecode:      h.cfg.Player.HardwareDecode,
			NativePlayerEnabled: h.cfg.Player.NativePlayerEnabled,
			NativePlayerCommand: h.cfg.Player.NativePlayerCommand,
			StreamPushEnabled:   h.cfg.Player.StreamPushEnabled,
			ForceStreamPush:     h.cfg.Player.ForceStreamPush,
			FFmpegCommand:       h.cfg.Player.FFmpegCommand,
			PreferNativePlayer:  h.cfg.Player.PreferNativePlayer,
			SeekForwardStepSec:  h.cfg.Player.SeekForwardStepSec,
			SeekBackwardStepSec: h.cfg.Player.SeekBackwardStepSec,
		},
		OrganizeLibrary:          org,
		AutoLibraryWatch:         autoWatch,
		AutoActorProfileScrape:   autoActorProfileScrape,
		AutoDownloadUpdates:      autoDownloadUpdates,
		LaunchAtLogin:            launchAtLogin,
		LaunchAtLoginSupported:   launchAtLoginSupported,
		LANEnabled:               lanEnabled,
		DiscoveryEnabled:         discoveryEnabled,
		BrowserPluginEnabled:     h.browserPluginEnabled(),
		LANListening:             lanListening,
		LANAccessURLs:            lanAccessURLs,
		CuratedFrameExportFormat: curatedFrameExportFormat,
		CuratedFrameExportMode:   curatedFrameExportMode,
		MetadataMovieProviders:   []string{},
	}
	if strings.TrimSpace(dto.Player.NativePlayerCommand) == "" {
		dto.Player.NativePlayerCommand = "mpv"
	}
	if strings.TrimSpace(dto.Player.FFmpegCommand) == "" {
		dto.Player.FFmpegCommand = "ffmpeg"
	}
	if dto.Player.SeekForwardStepSec <= 0 {
		dto.Player.SeekForwardStepSec = 10
	}
	if dto.Player.SeekBackwardStepSec <= 0 {
		dto.Player.SeekBackwardStepSec = 10
	}
	if h.playerSettingsCtl != nil {
		dto.Player = h.playerSettingsCtl.PlayerSettings()
	}
	if h.metadataScrapeCtl != nil {
		dto.MetadataMovieProvider = h.metadataScrapeCtl.MetadataMovieProvider()
		dto.MetadataMovieProviderChain = h.metadataScrapeCtl.MetadataMovieProviderChain()
		dto.MetadataMovieScrapeMode = h.metadataScrapeCtl.MetadataMovieScrapeMode()
		dto.MetadataMovieStrategy = h.metadataScrapeCtl.MetadataMovieStrategy()
		if list := h.metadataScrapeCtl.ListMetadataMovieProviders(); list != nil {
			dto.MetadataMovieProviders = list
		}
	}
	if h.proxyCtl != nil {
		p := h.proxyCtl.Proxy()
		dto.Proxy = contracts.ProxySettingsDTO{
			Mode:     p.EffectiveMode(),
			Enabled:  p.EffectiveMode() != config.ProxyModeDirect,
			URL:      p.URL,
			Username: p.Username,
			Password: p.Password,
		}
	}
	if h.aiSettingsCtl != nil {
		dto.AIProvider = h.aiSettingsCtl.AIProviderSettings()
	}
	if h.subtitleSettingsCtl != nil {
		dto.SubtitleProvider = h.subtitleSettingsCtl.SubtitleSettings()
	}
	if p := h.aiGovernance; p != nil {
		settings := p.AIGovernanceSettings()
		dto.AIGovernance = &settings
	}
	if h.backendLogCtl != nil {
		dto.BackendLog = h.backendLogCtl.BackendLogSettings()
	}
	return dto, nil
}

func patchBackendLogHasChanges(p *contracts.PatchBackendLogSettings) bool {
	if p == nil {
		return false
	}
	return p.LogDir != nil || p.LogFilePrefix != nil || p.LogMaxAgeDays != nil || p.LogLevel != nil
}

func movieProviderNameAllowed(want string, allowed []string) bool {
	if strings.TrimSpace(want) == "" {
		return true
	}
	lw := strings.ToLower(strings.TrimSpace(want))
	for _, a := range allowed {
		if strings.ToLower(strings.TrimSpace(a)) == lw {
			return true
		}
	}
	return false
}

type settingsPatchFailure struct {
	status  int
	code    string
	message func(error) string
}

func fixedSettingsPatchMessage(msg string) func(error) string {
	return func(error) string { return msg }
}

func (f settingsPatchFailure) userMessage(err error) string {
	if f.message != nil {
		return f.message(err)
	}
	if err != nil {
		return err.Error()
	}
	return "failed to update settings"
}

type settingsPatchOperation struct {
	name     string
	apply    func() error
	rollback func() error
	failure  settingsPatchFailure
}

func rollbackSettingsPatchOperations(ops []settingsPatchOperation, applied int) (string, error) {
	for i := applied - 1; i >= 0; i-- {
		if ops[i].rollback == nil {
			continue
		}
		if err := ops[i].rollback(); err != nil {
			return ops[i].name, err
		}
	}
	return "", nil
}

func boolPtr(v bool) *bool       { return &v }
func stringPtr(v string) *string { return &v }
func intPtr(v int) *int          { return &v }

func backendLogPatchFromDTO(dto contracts.BackendLogSettingsDTO) contracts.PatchBackendLogSettings {
	return contracts.PatchBackendLogSettings{
		LogDir:        stringPtr(dto.LogDir),
		LogFilePrefix: stringPtr(dto.LogFilePrefix),
		LogMaxAgeDays: intPtr(dto.LogMaxAgeDays),
		LogLevel:      stringPtr(dto.LogLevel),
	}
}

func playerSettingsPatchFromDTO(dto contracts.PlayerSettingsDTO) contracts.PatchPlayerSettingsDTO {
	return contracts.PatchPlayerSettingsDTO{
		HardwareDecode:      boolPtr(dto.HardwareDecode),
		HardwareEncoder:     stringPtr(dto.HardwareEncoder),
		NativePlayerPreset:  stringPtr(dto.NativePlayerPreset),
		NativePlayerEnabled: boolPtr(dto.NativePlayerEnabled),
		NativePlayerCommand: stringPtr(dto.NativePlayerCommand),
		StreamPushEnabled:   boolPtr(dto.StreamPushEnabled),
		ForceStreamPush:     boolPtr(dto.ForceStreamPush),
		FFmpegCommand:       stringPtr(dto.FFmpegCommand),
		PreferNativePlayer:  boolPtr(dto.PreferNativePlayer),
		SeekForwardStepSec:  intPtr(dto.SeekForwardStepSec),
		SeekBackwardStepSec: intPtr(dto.SeekBackwardStepSec),
	}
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

func normalizeComicReaderSettingsDTO(v contracts.ComicReaderSettingsDTO) contracts.ComicReaderSettingsDTO {
	return comicReaderSettingsDTOFromConfig(config.ComicReaderConfig{
		Mode:      v.Mode,
		Fit:       v.Fit,
		Direction: v.Direction,
	})
}

func normalizeComicCacheSettingsDTO(v contracts.ComicCacheSettingsDTO) contracts.ComicCacheSettingsDTO {
	return comicCacheSettingsDTOFromConfig(config.ComicCacheConfig{MaxBytes: v.MaxBytes})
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

func normalizePhotoViewerSettingsDTO(v contracts.PhotoViewerSettingsDTO) contracts.PhotoViewerSettingsDTO {
	return photoViewerSettingsDTOFromConfig(config.PhotoViewerConfig{
		Mode:      v.Mode,
		Fit:       v.Fit,
		Direction: v.Direction,
	})
}

func normalizePhotoCacheSettingsDTO(v contracts.PhotoCacheSettingsDTO) contracts.PhotoCacheSettingsDTO {
	return photoCacheSettingsDTOFromConfig(config.PhotoCacheConfig{MaxBytes: v.MaxBytes})
}

func (h *Handler) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	dto, err := h.buildSettingsDTO(r.Context())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("build settings dto failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list library paths")
		return
	}
	if !isDirectLocalRequest(r) {
		dto.Proxy = contracts.ProxySettingsDTO{Mode: dto.Proxy.Mode, Enabled: dto.Proxy.Enabled}
		dto.AIProvider.Alternatives = nil
		dto.AIProvider.Name = ""
		dto.AIProvider.APIKey = ""
		dto.AIProvider.BaseURL = ""
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, dto)
}
func (h *Handler) hasAnySettingsRuntime() bool {
	return h.browserPluginCtl != nil ||
		h.organizeLibraryCtl != nil ||
		h.metadataScrapeCtl != nil ||
		h.autoLibraryWatchCtl != nil ||
		h.autoActorProfileScrapeCtl != nil ||
		h.autoDownloadUpdatesCtl != nil ||
		h.launchAtLoginCtl != nil ||
		h.lanAccessCtl != nil ||
		h.curatedFrameExportFormatCtl != nil ||
		h.curatedFrameExportModeCtl != nil ||
		h.defaultImportLibraryPathCtl != nil ||
		h.backupDirectoryCtl != nil ||
		h.proxyCtl != nil ||
		h.backendLogCtl != nil ||
		h.playerSettingsCtl != nil ||
		h.aiSettingsCtl != nil ||
		h.comicSettingsCtl != nil ||
		h.photoSettingsCtl != nil
}

func patchSettingsHasAnyField(body *contracts.PatchSettingsRequest) bool {
	return body.SubtitleProvider != nil ||
		body.DiscoveryEnabled != nil ||
		body.BrowserPluginEnabled != nil ||
		body.OrganizeLibrary != nil ||
		body.AutoLibraryWatch != nil ||
		body.AutoActorProfileScrape != nil ||
		body.AutoDownloadUpdates != nil ||
		body.LaunchAtLogin != nil ||
		body.LANEnabled != nil ||
		body.CuratedFrameExportFormat != nil ||
		body.CuratedFrameExportMode != nil ||
		body.DefaultImportLibraryPathID != nil ||
		body.BackupDirectory != nil ||
		body.MetadataMovieProvider != nil ||
		body.MetadataMovieProviderChain != nil ||
		body.MetadataMovieScrapeMode != nil ||
		body.MetadataMovieStrategy != nil ||
		body.Proxy != nil ||
		body.AIProvider != nil ||
		patchBackendLogHasChanges(body.BackendLog) ||
		body.Player != nil ||
		body.ComicLibraryEnabled != nil ||
		body.AutoComicLibraryWatch != nil ||
		body.DefaultComicImportLibraryPathID != nil ||
		body.ComicReader != nil ||
		body.ComicCache != nil ||
		body.PhotoLibraryEnabled != nil ||
		body.AutoPhotoLibraryWatch != nil ||
		body.DefaultPhotoImportLibraryPathID != nil ||
		body.PhotoViewer != nil ||
		body.PhotoCache != nil
}

func (h *Handler) collectGeneralLibrarySettingsPatchOps(
	w http.ResponseWriter,
	r *http.Request,
	body *contracts.PatchSettingsRequest,
	ops []settingsPatchOperation,
) ([]settingsPatchOperation, bool) {
	if body.OrganizeLibrary != nil {
		if h.organizeLibraryCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "organize library settings not available")
			return nil, false
		}
		prev := h.organizeLibraryCtl.OrganizeLibrary()
		target := *body.OrganizeLibrary
		ops = append(ops, settingsPatchOperation{
			name:     "organizeLibrary",
			apply:    func() error { return h.organizeLibraryCtl.SetOrganizeLibrary(target) },
			rollback: func() error { return h.organizeLibraryCtl.SetOrganizeLibrary(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.AutoLibraryWatch != nil {
		if h.autoLibraryWatchCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "auto library watch settings not available")
			return nil, false
		}
		prev := h.autoLibraryWatchCtl.AutoLibraryWatch()
		target := *body.AutoLibraryWatch
		ops = append(ops, settingsPatchOperation{
			name:     "autoLibraryWatch",
			apply:    func() error { return h.autoLibraryWatchCtl.SetAutoLibraryWatch(target) },
			rollback: func() error { return h.autoLibraryWatchCtl.SetAutoLibraryWatch(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.AutoActorProfileScrape != nil {
		if h.autoActorProfileScrapeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "auto actor profile scrape settings not available")
			return nil, false
		}
		prev := h.autoActorProfileScrapeCtl.AutoActorProfileScrape()
		target := *body.AutoActorProfileScrape
		ops = append(ops, settingsPatchOperation{
			name:     "autoActorProfileScrape",
			apply:    func() error { return h.autoActorProfileScrapeCtl.SetAutoActorProfileScrape(target) },
			rollback: func() error { return h.autoActorProfileScrapeCtl.SetAutoActorProfileScrape(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.AutoDownloadUpdates != nil {
		if h.autoDownloadUpdatesCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "auto download update settings not available")
			return nil, false
		}
		prev := h.autoDownloadUpdatesCtl.AutoDownloadUpdates()
		target := *body.AutoDownloadUpdates
		ops = append(ops, settingsPatchOperation{
			name:     "autoDownloadUpdates",
			apply:    func() error { return h.autoDownloadUpdatesCtl.SetAutoDownloadUpdates(target) },
			rollback: func() error { return h.autoDownloadUpdatesCtl.SetAutoDownloadUpdates(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.LaunchAtLogin != nil {
		if h.launchAtLoginCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "launch at login settings not available")
			return nil, false
		}
		if *body.LaunchAtLogin && !h.launchAtLoginCtl.LaunchAtLoginSupported() {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "launch at login is not supported in this runtime")
			return nil, false
		}
		prev := h.launchAtLoginCtl.LaunchAtLogin()
		target := *body.LaunchAtLogin
		ops = append(ops, settingsPatchOperation{
			name:     "launchAtLogin",
			apply:    func() error { return h.launchAtLoginCtl.SetLaunchAtLogin(target) },
			rollback: func() error { return h.launchAtLoginCtl.SetLaunchAtLogin(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.BrowserPluginEnabled != nil {
		if h.browserPluginCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "browser plugin settings not available")
			return nil, false
		}
		prev := h.browserPluginCtl.BrowserPluginEnabled()
		target := *body.BrowserPluginEnabled
		ops = append(ops, settingsPatchOperation{
			name:     "browserPluginEnabled",
			apply:    func() error { return h.browserPluginCtl.SetBrowserPluginEnabled(target) },
			rollback: func() error { return h.browserPluginCtl.SetBrowserPluginEnabled(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.DiscoveryEnabled != nil {
		if h.discoveryCtl == nil {
			writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "discovery settings unavailable")
			return nil, false
		}
		prev, target := h.discoveryCtl.DiscoveryEnabled(), *body.DiscoveryEnabled
		ops = append(ops, settingsPatchOperation{name: "discoveryEnabled", apply: func() error { return h.discoveryCtl.SetDiscoveryEnabled(target) }, rollback: func() error { return h.discoveryCtl.SetDiscoveryEnabled(prev) }, failure: settingsPatchFailure{status: http.StatusInternalServerError, code: contracts.ErrorCodeInternal, message: fixedSettingsPatchMessage("failed to save discovery settings")}})
	}
	if body.LANEnabled != nil {
		if h.lanAccessCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "LAN access settings not available")
			return nil, false
		}
		prev := h.lanAccessCtl.LANEnabled()
		target := *body.LANEnabled
		ops = append(ops, settingsPatchOperation{
			name:     "lanEnabled",
			apply:    func() error { return h.lanAccessCtl.SetLANEnabled(target) },
			rollback: func() error { return h.lanAccessCtl.SetLANEnabled(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.CuratedFrameExportFormat != nil {
		if h.curatedFrameExportFormatCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "curated frame export format settings not available")
			return nil, false
		}
		target := strings.ToLower(strings.TrimSpace(*body.CuratedFrameExportFormat))
		if target != "jpg" && target != "webp" && target != "png" {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, `curatedFrameExportFormat must be one of "jpg", "webp", or "png"`)
			return nil, false
		}
		prev := h.curatedFrameExportFormatCtl.CuratedFrameExportFormat()
		ops = append(ops, settingsPatchOperation{
			name:     "curatedFrameExportFormat",
			apply:    func() error { return h.curatedFrameExportFormatCtl.SetCuratedFrameExportFormat(target) },
			rollback: func() error { return h.curatedFrameExportFormatCtl.SetCuratedFrameExportFormat(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.CuratedFrameExportMode != nil {
		if h.curatedFrameExportModeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "curated frame export mode settings not available")
			return nil, false
		}
		target := strings.ToLower(strings.TrimSpace(*body.CuratedFrameExportMode))
		if target != "raw" && target != "watermarked" {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, `curatedFrameExportMode must be one of "raw" or "watermarked"`)
			return nil, false
		}
		prev := h.curatedFrameExportModeCtl.CuratedFrameExportMode()
		ops = append(ops, settingsPatchOperation{
			name:     "curatedFrameExportMode",
			apply:    func() error { return h.curatedFrameExportModeCtl.SetCuratedFrameExportMode(target) },
			rollback: func() error { return h.curatedFrameExportModeCtl.SetCuratedFrameExportMode(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.DefaultImportLibraryPathID != nil {
		if h.defaultImportLibraryPathCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "default import library path settings not available")
			return nil, false
		}
		target := strings.TrimSpace(*body.DefaultImportLibraryPathID)
		if target != "" {
			if _, err := h.store.GetLibraryPath(r.Context(), target); err != nil {
				if errors.Is(err, storage.ErrLibraryPathNotFound) {
					writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "unknown defaultImportLibraryPathId")
					return nil, false
				}
				if h.logger != nil {
					h.logger.Warn("validate default import library path failed", zap.Error(err))
				}
				writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to validate default import library path")
				return nil, false
			}
		}
		prev := h.defaultImportLibraryPathCtl.DefaultImportLibraryPathID()
		ops = append(ops, settingsPatchOperation{
			name:     "defaultImportLibraryPathId",
			apply:    func() error { return h.defaultImportLibraryPathCtl.SetDefaultImportLibraryPathID(target) },
			rollback: func() error { return h.defaultImportLibraryPathCtl.SetDefaultImportLibraryPathID(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.BackupDirectory != nil {
		if h.backupDirectoryCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "backup directory settings not available")
			return nil, false
		}
		target := strings.TrimSpace(*body.BackupDirectory)
		if target != "" && !isAbsoluteBackupPath(target) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "backupDirectory must be an absolute path or empty")
			return nil, false
		}
		prev := h.backupDirectoryCtl.BackupDirectory()
		ops = append(ops, settingsPatchOperation{
			name:     "backupDirectory",
			apply:    func() error { return h.backupDirectoryCtl.SetBackupDirectory(target) },
			rollback: func() error { return h.backupDirectoryCtl.SetBackupDirectory(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	return ops, true
}

func (h *Handler) collectBookSettingsPatchOps(
	w http.ResponseWriter,
	r *http.Request,
	body *contracts.PatchSettingsRequest,
	ops []settingsPatchOperation,
) ([]settingsPatchOperation, bool) {
	if body.ComicLibraryEnabled != nil {
		if h.comicSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "comic library settings not available")
			return nil, false
		}
		prev := h.comicSettingsCtl.ComicLibraryEnabled()
		target := *body.ComicLibraryEnabled
		// 开启 Beta 后再配置路径，扫描入口仍要求有效路径。

		ops = append(ops, settingsPatchOperation{
			name:     "comicLibraryEnabled",
			apply:    func() error { return h.comicSettingsCtl.SetComicLibraryEnabled(target) },
			rollback: func() error { return h.comicSettingsCtl.SetComicLibraryEnabled(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save comic library settings"),
			},
		})
	}

	if body.AutoComicLibraryWatch != nil {
		if h.comicSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "comic library settings not available")
			return nil, false
		}
		prev := h.comicSettingsCtl.AutoComicLibraryWatch()
		target := *body.AutoComicLibraryWatch
		ops = append(ops, settingsPatchOperation{
			name:     "autoComicLibraryWatch",
			apply:    func() error { return h.comicSettingsCtl.SetAutoComicLibraryWatch(target) },
			rollback: func() error { return h.comicSettingsCtl.SetAutoComicLibraryWatch(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save comic library settings"),
			},
		})
	}

	if body.DefaultComicImportLibraryPathID != nil {
		if h.comicSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "comic library settings not available")
			return nil, false
		}
		target := strings.TrimSpace(*body.DefaultComicImportLibraryPathID)
		if target != "" {
			if _, err := h.store.GetComicLibraryPath(r.Context(), target); err != nil {
				if errors.Is(err, storage.ErrComicLibraryPathNotFound) {
					writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeComicPathNotFound, "unknown defaultComicImportLibraryPathId")
					return nil, false
				}
				if h.logger != nil {
					h.logger.Warn("validate default comic import library path failed", zap.Error(err))
				}
				writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to validate default comic import library path")
				return nil, false
			}
		}
		prev := h.comicSettingsCtl.DefaultComicImportLibraryPathID()
		ops = append(ops, settingsPatchOperation{
			name:     "defaultComicImportLibraryPathId",
			apply:    func() error { return h.comicSettingsCtl.SetDefaultComicImportLibraryPathID(target) },
			rollback: func() error { return h.comicSettingsCtl.SetDefaultComicImportLibraryPathID(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save comic library settings"),
			},
		})
	}

	if body.ComicReader != nil {
		if h.comicSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "comic library settings not available")
			return nil, false
		}
		prev := normalizeComicReaderSettingsDTO(h.comicSettingsCtl.ComicReaderSettings())
		target := normalizeComicReaderSettingsDTO(*body.ComicReader)
		ops = append(ops, settingsPatchOperation{
			name:     "comicReader",
			apply:    func() error { return h.comicSettingsCtl.SetComicReaderSettings(target) },
			rollback: func() error { return h.comicSettingsCtl.SetComicReaderSettings(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.ComicCache != nil {
		if h.comicSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "comic library settings not available")
			return nil, false
		}
		prev := normalizeComicCacheSettingsDTO(h.comicSettingsCtl.ComicCacheSettings())
		target := normalizeComicCacheSettingsDTO(*body.ComicCache)
		ops = append(ops, settingsPatchOperation{
			name:     "comicCache",
			apply:    func() error { return h.comicSettingsCtl.SetComicCacheSettings(target) },
			rollback: func() error { return h.comicSettingsCtl.SetComicCacheSettings(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.PhotoLibraryEnabled != nil {
		if h.photoSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "photo library settings not available")
			return nil, false
		}
		prev := h.photoSettingsCtl.PhotoLibraryEnabled()
		target := *body.PhotoLibraryEnabled
		// 开启 Beta 后再配置路径，扫描入口仍要求有效路径。

		ops = append(ops, settingsPatchOperation{
			name:     "photoLibraryEnabled",
			apply:    func() error { return h.photoSettingsCtl.SetPhotoLibraryEnabled(target) },
			rollback: func() error { return h.photoSettingsCtl.SetPhotoLibraryEnabled(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save photo library settings"),
			},
		})
	}

	if body.AutoPhotoLibraryWatch != nil {
		if h.photoSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "photo library settings not available")
			return nil, false
		}
		prev := h.photoSettingsCtl.AutoPhotoLibraryWatch()
		target := *body.AutoPhotoLibraryWatch
		ops = append(ops, settingsPatchOperation{
			name:     "autoPhotoLibraryWatch",
			apply:    func() error { return h.photoSettingsCtl.SetAutoPhotoLibraryWatch(target) },
			rollback: func() error { return h.photoSettingsCtl.SetAutoPhotoLibraryWatch(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save photo library settings"),
			},
		})
	}

	if body.DefaultPhotoImportLibraryPathID != nil {
		if h.photoSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "photo library settings not available")
			return nil, false
		}
		prev := h.photoSettingsCtl.DefaultPhotoImportLibraryPathID()
		target := strings.TrimSpace(*body.DefaultPhotoImportLibraryPathID)
		if target != "" {
			if _, err := h.store.GetPhotoLibraryPath(r.Context(), target); err != nil {
				if errors.Is(err, storage.ErrPhotoLibraryPathNotFound) {
					writeAppError(w, http.StatusNotFound, contracts.ErrorCodePhotoPathNotFound, "photo library path not found")
					return nil, false
				}
				if h.logger != nil {
					h.logger.Warn("validate default photo import library path failed", zap.Error(err))
				}
				writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to validate default photo import library path")
				return nil, false
			}
		}
		ops = append(ops, settingsPatchOperation{
			name:     "defaultPhotoImportLibraryPathId",
			apply:    func() error { return h.photoSettingsCtl.SetDefaultPhotoImportLibraryPathID(target) },
			rollback: func() error { return h.photoSettingsCtl.SetDefaultPhotoImportLibraryPathID(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save photo library settings"),
			},
		})
	}

	if body.PhotoViewer != nil {
		if h.photoSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "photo library settings not available")
			return nil, false
		}
		prev := normalizePhotoViewerSettingsDTO(h.photoSettingsCtl.PhotoViewerSettings())
		target := normalizePhotoViewerSettingsDTO(*body.PhotoViewer)
		ops = append(ops, settingsPatchOperation{
			name:     "photoViewer",
			apply:    func() error { return h.photoSettingsCtl.SetPhotoViewerSettings(target) },
			rollback: func() error { return h.photoSettingsCtl.SetPhotoViewerSettings(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.PhotoCache != nil {
		if h.photoSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "photo library settings not available")
			return nil, false
		}
		prev := normalizePhotoCacheSettingsDTO(h.photoSettingsCtl.PhotoCacheSettings())
		target := normalizePhotoCacheSettingsDTO(*body.PhotoCache)
		ops = append(ops, settingsPatchOperation{
			name:     "photoCache",
			apply:    func() error { return h.photoSettingsCtl.SetPhotoCacheSettings(target) },
			rollback: func() error { return h.photoSettingsCtl.SetPhotoCacheSettings(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	return ops, true
}

func (h *Handler) collectMetadataSettingsPatchOps(
	w http.ResponseWriter,
	body *contracts.PatchSettingsRequest,
	ops []settingsPatchOperation,
) ([]settingsPatchOperation, bool) {
	if body.MetadataMovieProvider != nil {
		if h.metadataScrapeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata scrape settings not available")
			return nil, false
		}
		name := strings.TrimSpace(*body.MetadataMovieProvider)
		if name != "" {
			allowed := h.metadataScrapeCtl.ListMetadataMovieProviders()
			if len(allowed) == 0 || !movieProviderNameAllowed(name, allowed) {
				writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "unknown metadataMovieProvider")
				return nil, false
			}
		}
		prev := h.metadataScrapeCtl.MetadataMovieProvider()
		target := name
		ops = append(ops, settingsPatchOperation{
			name:     "metadataMovieProvider",
			apply:    func() error { return h.metadataScrapeCtl.SetMetadataMovieProvider(target) },
			rollback: func() error { return h.metadataScrapeCtl.SetMetadataMovieProvider(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.MetadataMovieProviderChain != nil {
		if h.metadataScrapeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata scrape settings not available")
			return nil, false
		}
		chain := *body.MetadataMovieProviderChain
		// Validate chain providers
		if len(chain) > 0 {
			allowed := h.metadataScrapeCtl.ListMetadataMovieProviders()
			for _, name := range chain {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				if len(allowed) == 0 || !movieProviderNameAllowed(name, allowed) {
					writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "unknown provider in chain: "+name)
					return nil, false
				}
			}
		}
		prev := append([]string(nil), h.metadataScrapeCtl.MetadataMovieProviderChain()...)
		target := append([]string(nil), chain...)
		ops = append(ops, settingsPatchOperation{
			name:     "metadataMovieProviderChain",
			apply:    func() error { return h.metadataScrapeCtl.SetMetadataMovieProviderChain(target) },
			rollback: func() error { return h.metadataScrapeCtl.SetMetadataMovieProviderChain(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.MetadataMovieScrapeMode != nil {
		if h.metadataScrapeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata scrape settings not available")
			return nil, false
		}
		mode := strings.TrimSpace(strings.ToLower(*body.MetadataMovieScrapeMode))
		if mode != "auto" && mode != "specified" && mode != "chain" {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid metadataMovieScrapeMode")
			return nil, false
		}
		prev := h.metadataScrapeCtl.MetadataMovieScrapeMode()
		target := mode
		ops = append(ops, settingsPatchOperation{
			name:     "metadataMovieScrapeMode",
			apply:    func() error { return h.metadataScrapeCtl.SetMetadataMovieScrapeMode(target) },
			rollback: func() error { return h.metadataScrapeCtl.SetMetadataMovieScrapeMode(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	if body.MetadataMovieStrategy != nil {
		if h.metadataScrapeCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "metadata scrape settings not available")
			return nil, false
		}
		strategy := strings.TrimSpace(strings.ToLower(*body.MetadataMovieStrategy))
		if strategy != "auto-global" && strategy != "auto-cn-friendly" && strategy != "custom-chain" && strategy != "specified" {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid metadataMovieStrategy")
			return nil, false
		}
		prev := h.metadataScrapeCtl.MetadataMovieStrategy()
		target := strategy
		ops = append(ops, settingsPatchOperation{
			name:     "metadataMovieStrategy",
			apply:    func() error { return h.metadataScrapeCtl.SetMetadataMovieStrategy(target) },
			rollback: func() error { return h.metadataScrapeCtl.SetMetadataMovieStrategy(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save library settings"),
			},
		})
	}

	return ops, true
}

func (h *Handler) collectRuntimeSettingsPatchOps(
	w http.ResponseWriter,
	body *contracts.PatchSettingsRequest,
	ops []settingsPatchOperation,
) ([]settingsPatchOperation, bool) {
	if body.Proxy != nil {
		if h.proxyCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "proxy settings not available")
			return nil, false
		}
		cfg := config.ProxyConfig{
			Mode:     body.Proxy.Mode,
			Enabled:  body.Proxy.Enabled,
			URL:      strings.TrimSpace(body.Proxy.URL),
			Username: strings.TrimSpace(body.Proxy.Username),
			Password: body.Proxy.Password,
		}
		normalized, err := config.NormalizeProxy(cfg)
		if err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
			return nil, false
		}
		cfg = normalized
		prev := h.proxyCtl.Proxy()
		target := cfg
		ops = append(ops, settingsPatchOperation{
			name:     "proxy",
			apply:    func() error { return h.proxyCtl.SetProxy(target) },
			rollback: func() error { return h.proxyCtl.SetProxy(prev) },
			failure: settingsPatchFailure{
				status:  http.StatusInternalServerError,
				code:    contracts.ErrorCodeInternal,
				message: fixedSettingsPatchMessage("failed to save proxy settings"),
			},
		})
	}

	if body.SubtitleProvider != nil {
		if h.subtitleSettingsCtl == nil {
			writeAppError(w, 503, contracts.ErrorCodeInternal, "subtitle settings unavailable")
			return nil, false
		}
		prev := h.subtitleSettingsCtl.SubtitleConfig()
		target := *body.SubtitleProvider
		ops = append(ops, settingsPatchOperation{name: "subtitleProvider", apply: func() error { return h.subtitleSettingsCtl.SetSubtitleSettings(target) }, rollback: func() error {
			return h.subtitleSettingsCtl.SetSubtitleSettings(contracts.SubtitleSettingsPatch{RecognitionModel: &prev.RecognitionModel, Enabled: &prev.Enabled, APIKey: &prev.APIKey, TranslationModel: &prev.TranslationModel})
		}, failure: settingsPatchFailure{status: 400, code: contracts.ErrorCodeBadRequest, message: func(e error) string { return e.Error() }}})
	}
	if body.AIProvider != nil {
		if h.aiSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "ai provider settings not available")
			return nil, false
		}
		prev := h.aiSettingsCtl.AIProviderSettings()
		target := *body.AIProvider
		ops = append(ops, settingsPatchOperation{
			name:  "aiProvider",
			apply: func() error { return h.aiSettingsCtl.SetAIProviderSettingsPatch(target) },
			rollback: func() error {
				return h.aiSettingsCtl.SetAIProviderSettingsPatch(contracts.PatchAIProviderSettings{
					Name: &prev.Name, Alternatives: &prev.Alternatives, ContextWindow: &prev.ContextWindow,
					Kind:    &prev.Kind,
					BaseURL: &prev.BaseURL,
					APIKey:  &prev.APIKey,
					Model:   &prev.Model,
				})
			},
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.BackendLog != nil && patchBackendLogHasChanges(body.BackendLog) {
		if h.backendLogCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "backend log settings not available")
			return nil, false
		}
		prev := h.backendLogCtl.BackendLogSettings()
		target := *body.BackendLog
		ops = append(ops, settingsPatchOperation{
			name:     "backendLog",
			apply:    func() error { return h.backendLogCtl.SetBackendLogPatch(target) },
			rollback: func() error { return h.backendLogCtl.SetBackendLogPatch(backendLogPatchFromDTO(prev)) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	if body.Player != nil {
		if h.playerSettingsCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "player settings not available")
			return nil, false
		}
		prev := h.playerSettingsCtl.PlayerSettings()
		target := *body.Player
		ops = append(ops, settingsPatchOperation{
			name:     "player",
			apply:    func() error { return h.playerSettingsCtl.SetPlayerSettingsPatch(target) },
			rollback: func() error { return h.playerSettingsCtl.SetPlayerSettingsPatch(playerSettingsPatchFromDTO(prev)) },
			failure: settingsPatchFailure{
				status:  http.StatusBadRequest,
				code:    contracts.ErrorCodeBadRequest,
				message: func(err error) string { return err.Error() },
			},
		})
	}

	return ops, true
}

func (h *Handler) applySettingsPatchOps(w http.ResponseWriter, r *http.Request, ops []settingsPatchOperation) bool {
	logger := logging.ForRequest(r.Context(), h.logger)
	applied := make([]string, 0, len(ops))
	for i, op := range ops {
		if err := op.apply(); err != nil {
			logger.Warn("settings.apply_failed", zap.String("field", op.name), zap.String("errorCode", op.failure.code), zap.Strings("appliedFields", applied))
			if failedField, rollbackErr := rollbackSettingsPatchOperations(ops, i); rollbackErr != nil {
				logger.Error("settings.rollback_failed", zap.String("applyFailedAt", op.name), zap.String("rollbackFailedAt", failedField), zap.Strings("appliedFields", applied))
				writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to roll back settings after patch error")
				return false
			}
			if len(applied) > 0 {
				logger.Warn("settings.rolled_back", zap.Strings("fields", applied))
			}
			writeAppError(w, op.failure.status, op.failure.code, op.failure.userMessage(err))
			return false
		}
		applied = append(applied, op.name)
	}
	if len(applied) > 0 {
		logger.Info("settings.saved", zap.Strings("fields", applied))
	}
	return true
}

func (h *Handler) handlePatchSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if !h.hasAnySettingsRuntime() {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "settings runtime not available")
		return
	}

	var body contracts.PatchSettingsRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	if body.DefaultImportLibraryPathID != nil || body.DefaultComicImportLibraryPathID != nil || body.DefaultPhotoImportLibraryPathID != nil {
		if !requireLocalLibraryPathManagement(w, r) {
			return
		}
	}

	if !patchSettingsHasAnyField(&body) {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "no supported fields to update")
		return
	}

	ops := make([]settingsPatchOperation, 0, 26)
	var ok bool
	if ops, ok = h.collectGeneralLibrarySettingsPatchOps(w, r, &body, ops); !ok {
		return
	}
	if ops, ok = h.collectBookSettingsPatchOps(w, r, &body, ops); !ok {
		return
	}
	if ops, ok = h.collectMetadataSettingsPatchOps(w, &body, ops); !ok {
		return
	}
	if ops, ok = h.collectRuntimeSettingsPatchOps(w, &body, ops); !ok {
		return
	}
	if !h.applySettingsPatchOps(w, r, ops) {
		return
	}

	dto, err := h.buildSettingsDTO(r.Context())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("build settings dto failed after patch", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list library paths")
		return
	}
	// 设置保存后库根可能变化，下一笔流媒体请求重新读取授权。
	if h.store != nil {
		h.store.InvalidateStreamPathCache()
	}
	writeJSON(w, http.StatusOK, dto)
}
