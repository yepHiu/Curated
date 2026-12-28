// Package server provides HTTP handlers and routing for the Curated REST API.
package server

import (
	"context"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

// ScanStarter starts an async library scan task and returns its task descriptor.
type ScanStarter interface {
	StartScan(ctx context.Context, paths []string) (contracts.TaskDTO, error)
}

// ComicScanStarter starts an async comic library scan task and returns its task descriptor.
type ComicScanStarter interface {
	StartComicScan(ctx context.Context, paths []contracts.ComicLibraryPathDTO) (contracts.TaskDTO, error)
}

// PhotoScanStarter starts an async photo library scan task and returns its task descriptor.
type PhotoScanStarter interface {
	StartPhotoScan(ctx context.Context, paths []contracts.PhotoLibraryPathDTO) (contracts.TaskDTO, error)
}

// MovieMetadataRefresher starts an async single-movie metadata rescrape and returns the scrape task.
type MovieMetadataRefresher interface {
	StartMovieMetadataRefresh(ctx context.Context, movieID string) (contracts.TaskDTO, error)
	StartMetadataRefreshForLibraryPaths(ctx context.Context, paths []string) (contracts.MetadataRefreshQueuedDTO, error)
}

// ActorProfileRefresher starts an async actor profile scrape (Metatube) for an existing library actor name.
type ActorProfileRefresher interface {
	StartActorProfileScrape(ctx context.Context, actorName string) (contracts.TaskDTO, error)
}

// OrganizeLibraryController exposes whether the library auto-organize feature is enabled (persisted in library-config.cfg).
type OrganizeLibraryController interface {
	OrganizeLibrary() bool
	SetOrganizeLibrary(v bool) error
}

// AutoLibraryWatchController exposes whether fsnotify-driven library scans are allowed (library-config.cfg).
type AutoLibraryWatchController interface {
	AutoLibraryWatch() bool
	SetAutoLibraryWatch(v bool) error
}

// AutoActorProfileScrapeController exposes whether movie metadata scrapes may auto-enqueue missing actor profiles.
type AutoActorProfileScrapeController interface {
	AutoActorProfileScrape() bool
	SetAutoActorProfileScrape(v bool) error
}

// AutoDownloadUpdatesController exposes whether startup update checks may auto-download verified installers.
type AutoDownloadUpdatesController interface {
	AutoDownloadUpdates() bool
	SetAutoDownloadUpdates(v bool) error
}

// MetadataScrapeSettings exposes Metatube movie provider preference (empty = auto) and the list of valid provider names.
type MetadataScrapeSettings interface {
	MetadataMovieProvider() string
	SetMetadataMovieProvider(name string) error
	MetadataMovieProviderChain() []string
	SetMetadataMovieProviderChain(chain []string) error
	MetadataMovieScrapeMode() string
	SetMetadataMovieScrapeMode(mode string) error
	MetadataMovieStrategy() string
	SetMetadataMovieStrategy(strategy string) error
	ListMetadataMovieProviders() []string
}

// ProviderHealthChecker provides health check capabilities for metadata providers.
type ProviderHealthChecker interface {
	ListProviders() []string
	CheckProviderHealth(ctx context.Context, name string) (status string, latencyMs int64, err error)
}

// ProxyController exposes and updates HTTP proxy configuration (library-config.cfg).
type ProxyController interface {
	Proxy() config.ProxyConfig
	SetProxy(cfg config.ProxyConfig) error
}

// BackendLogSettingsController exposes and updates backend log paths/level (library-config.cfg); restart applies to Zap.
type BackendLogSettingsController interface {
	BackendLogSettings() contracts.BackendLogSettingsDTO
	SetBackendLogPatch(p contracts.PatchBackendLogSettings) error
}

// PlayerSettingsController exposes and updates player configuration (persisted in library-config.cfg).
type PlayerSettingsController interface {
	PlayerSettings() contracts.PlayerSettingsDTO
	SetPlayerSettingsPatch(p contracts.PatchPlayerSettingsDTO) error
}

// AISettingsController exposes and updates the specialist AI provider configuration (library-config.cfg).
type AISettingsController interface {
	AIProviderSettings() contracts.AIProviderSettingsDTO
	SetAIProviderSettingsPatch(p contracts.PatchAIProviderSettings) error
}

// AIActionProvider handles explicit, single-purpose actions and provider checks.
type AIActionProvider interface {
	ListAIModels(ctx context.Context, draft contracts.AIModelsRequest) contracts.AIModelsResponse
	TestAIProvider(ctx context.Context, override *contracts.AIProviderSettingsDTO) contracts.AIProviderTestResponse
	RunAIAction(ctx context.Context, name string, req contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error)
	ApplyAITool(ctx context.Context, req contracts.AIToolApplyRequest) (contracts.AIToolApplyDTO, error)
}

// LaunchAtLoginController exposes whether Windows login autostart is enabled and whether the current runtime supports it.
type LaunchAtLoginController interface {
	LaunchAtLogin() bool
	LaunchAtLoginSupported() bool
	SetLaunchAtLogin(v bool) error
}

// BrowserPluginController controls browser plugin integration at runtime.
type BrowserPluginController interface {
	BrowserPluginEnabled() bool
	SetBrowserPluginEnabled(bool) error
}

// LANAccessController exposes the persisted LAN HTTP exposure preference and current bind state.
type DiscoverySettingsController interface {
	DiscoveryEnabled() bool
	SetDiscoveryEnabled(bool) error
}

type LANAccessController interface {
	LANEnabled() bool
	LANListening() bool
	LANAccessURLs() []string
	SetLANEnabled(v bool) error
}

// CuratedFrameExportFormatController exposes and updates the export format preference for curated frames.
type CuratedFrameExportFormatController interface {
	CuratedFrameExportFormat() string
	SetCuratedFrameExportFormat(v string) error
}

// CuratedFrameExportModeController exposes and updates the default export mode preference for curated frames.
type CuratedFrameExportModeController interface {
	CuratedFrameExportMode() string
	SetCuratedFrameExportMode(v string) error
}

// DefaultImportLibraryPathController exposes the library root used by top-bar movie import.
type DefaultImportLibraryPathController interface {
	DefaultImportLibraryPathID() string
	SetDefaultImportLibraryPathID(id string) error
}

// BackupDirectoryController exposes the remembered backup package destination directory.
type BackupDirectoryController interface {
	BackupDirectory() string
	SetBackupDirectory(directory string) error
}

// ComicSettingsController exposes and updates optional comic library settings.
type ComicSettingsController interface {
	ComicLibraryEnabled() bool
	SetComicLibraryEnabled(v bool) error
	AutoComicLibraryWatch() bool
	SetAutoComicLibraryWatch(v bool) error
	DefaultComicImportLibraryPathID() string
	SetDefaultComicImportLibraryPathID(id string) error
	ComicReaderSettings() contracts.ComicReaderSettingsDTO
	SetComicReaderSettings(v contracts.ComicReaderSettingsDTO) error
	ComicCacheSettings() contracts.ComicCacheSettingsDTO
	SetComicCacheSettings(v contracts.ComicCacheSettingsDTO) error
}

// PhotoSettingsController exposes and updates optional photo book library settings.
type PhotoSettingsController interface {
	PhotoLibraryEnabled() bool
	SetPhotoLibraryEnabled(v bool) error
	AutoPhotoLibraryWatch() bool
	SetAutoPhotoLibraryWatch(v bool) error
	DefaultPhotoImportLibraryPathID() string
	SetDefaultPhotoImportLibraryPathID(id string) error
	PhotoViewerSettings() contracts.PhotoViewerSettingsDTO
	SetPhotoViewerSettings(v contracts.PhotoViewerSettingsDTO) error
	PhotoCacheSettings() contracts.PhotoCacheSettingsDTO
	SetPhotoCacheSettings(v contracts.PhotoCacheSettingsDTO) error
}

// LibraryPathStorageStatusProvider checks whether configured library paths' backing storage is available.
type LibraryPathStorageStatusProvider interface {
	ListLibraryPathStorageStatus(ctx context.Context) (contracts.LibraryPathStorageStatusListDTO, error)
	CheckLibraryPathStorageStatus(ctx context.Context, libraryPathIDs []string) (contracts.LibraryPathStorageStatusListDTO, error)
	RebindLibraryPathStorage(ctx context.Context, libraryPathID string) (contracts.LibraryPathStorageStatusDTO, error)
}

// ComicLibraryPathStorageStatusProvider checks whether configured comic library paths' backing storage is available.
type ComicLibraryPathStorageStatusProvider interface {
	ListComicLibraryPathStorageStatus(ctx context.Context) (contracts.LibraryPathStorageStatusListDTO, error)
	CheckComicLibraryPathStorageStatus(ctx context.Context, libraryPathIDs []string) (contracts.LibraryPathStorageStatusListDTO, error)
}

// PhotoLibraryPathStorageStatusProvider checks whether configured photo library paths' backing storage is available.
type PhotoLibraryPathStorageStatusProvider interface {
	ListPhotoLibraryPathStorageStatus(ctx context.Context) (contracts.LibraryPathStorageStatusListDTO, error)
	CheckPhotoLibraryPathStorageStatus(ctx context.Context, libraryPathIDs []string) (contracts.LibraryPathStorageStatusListDTO, error)
}

// LibraryWatchReloader rebuilds fsnotify watches after library roots change.
type LibraryWatchReloader interface {
	ReloadLibraryWatches(ctx context.Context) error
}

// ComicLibraryWatchReloader rebuilds comic fsnotify watches after comic roots change.
type ComicLibraryWatchReloader interface {
	ReloadComicLibraryWatches(ctx context.Context) error
}

// PhotoLibraryWatchReloader rebuilds photo fsnotify watches after photo roots change.
type PhotoLibraryWatchReloader interface {
	ReloadPhotoLibraryWatches(ctx context.Context) error
}

// DevPerformanceProvider returns a development-only CPU and runtime performance summary.
type DevPerformanceProvider interface {
	GetDevPerformanceSummary(ctx context.Context) contracts.DevPerformanceSummaryDTO
}

// PlaybackResolver resolves movie playback descriptors and manages HLS playback sessions.
type PlaybackResolver interface {
	// clientVideoCodecs optionally carries browser-reported decodable mp4-family
	// video codecs (the `clientVideoCodecs` query parameter).
	ResolvePlayback(ctx context.Context, movieID string, clientVideoCodecs []string, startPositionSec *float64) (contracts.PlaybackDescriptorDTO, error)
	CreatePlaybackSession(ctx context.Context, movieID string, mode contracts.PlaybackMode, startPositionSec float64) (contracts.PlaybackDescriptorDTO, error)
	GetPlaybackSession(ctx context.Context, sessionID string) (contracts.PlaybackSessionStatusDTO, error)
	ListRecentPlaybackSessions(ctx context.Context, limit int) (contracts.PlaybackSessionListDTO, error)
	ResolvePlaybackSessionFile(sessionID string, name string) (string, error)
	DeletePlaybackSession(sessionID string) error
}

// MovieFileMetadataEnricher backfills missing media metadata (size, duration, resolution) on movie files.
type MovieFileMetadataEnricher interface {
	EnrichMovieFilesMetadata(ctx context.Context, files []contracts.MovieFileDTO)
}

// NativePlaybackLauncher launches an external native player process for a movie.
type NativePlaybackLauncher interface {
	LaunchNativePlayback(ctx context.Context, movieID string, startPositionSec float64) (contracts.NativePlaybackLaunchDTO, error)
}

// HomepageRecommendationsProvider generates and persists daily UTC-day homepage recommendation snapshots.
type HomepageRecommendationsProvider interface {
	GetOrCreateHomepageDailyRecommendations(ctx context.Context, dateUTC string) (contracts.HomepageDailyRecommendationsDTO, error)
	RegenerateHomepageDailyRecommendations(ctx context.Context, dateUTC string, options ...contracts.HomepageDailyRecommendationsRefreshOptions) (contracts.HomepageDailyRecommendationsDTO, error)
}

type HomepageRecommendationFeedbackProvider interface {
	ListHomepageRecommendationFeedback(ctx context.Context) (contracts.RecommendationFeedbackListDTO, error)
	CreateHomepageRecommendationFeedback(ctx context.Context, body contracts.CreateRecommendationFeedbackBody) (contracts.RecommendationFeedbackDTO, error)
	DeleteHomepageRecommendationFeedback(ctx context.Context, id string) error
}

type ActorMergeProvider interface {
	PreviewActorMerge(ctx context.Context, req contracts.ActorMergePreviewRequest) (contracts.ActorMergePreviewDTO, error)
	ApplyActorMerge(ctx context.Context, req contracts.ApplyActorMergeRequest) (contracts.ActorMergeAuditDTO, error)
	ListActorMergeAudits(ctx context.Context, limit, offset int) (contracts.ActorMergeAuditListDTO, error)
}

type PersonalInsightsProvider interface {
	GetPersonalInsightsOverview(ctx context.Context, rangeValue string, timezone string) (contracts.PersonalInsightsOverviewDTO, error)
	GetPersonalInsightsBreakdown(ctx context.Context, rangeValue string, timezone string, dimension string, limit int) (contracts.PersonalInsightsBreakdownDTO, error)
}

// AppUpdateProvider checks and returns packaged-app update status from GitHub Releases.
type AppUpdateProvider interface {
	GetAppUpdateStatus(ctx context.Context) (contracts.AppUpdateStatusDTO, error)
	CheckAppUpdateNow(ctx context.Context) (contracts.AppUpdateStatusDTO, error)
	DownloadAppUpdateInstaller(ctx context.Context) (contracts.AppUpdateStatusDTO, error)
	InstallAppUpdate(ctx context.Context, req contracts.AppUpdateInstallRequest) (contracts.AppUpdateStatusDTO, error)
	ClearDownloadedAppUpdateInstaller(ctx context.Context) (contracts.AppUpdateStatusDTO, error)
}

type BackupProvider interface {
	CreateBackup(ctx context.Context, destinationPath string) (contracts.BackupManifestDTO, error)
	VerifyBackup(ctx context.Context, backupPath string) (contracts.BackupVerificationDTO, error)
	PreflightBackupRestore(ctx context.Context, backupPath string) (contracts.BackupRestorePreflightDTO, error)
}
