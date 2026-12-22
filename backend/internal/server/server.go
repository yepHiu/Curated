// Package server provides HTTP handlers and routing for the Curated REST API.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/browserheaders"
	"curated-backend/internal/clienttracker"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/diskutil"
	"curated-backend/internal/movieimages"
	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scraper/metatube"
	"curated-backend/internal/storage"
	"curated-backend/internal/subtitles"
	"curated-backend/internal/tasks"
	"curated-backend/internal/version"
)

const (
	importCopyBufferSize          = 4 * 1024 * 1024
	importTaskSnapshotMinBytes    = 64 * 1024 * 1024
	importTaskSnapshotMinInterval = time.Second
)

// Handler holds all HTTP handler dependencies and implements the API route handlers.
type Handler struct {
	portableJobs                   portableJobs
	portableMu                     sync.Mutex
	movieImages                    *movieimages.Cache
	subtitles                      *subtitles.Service
	subtitleSettingsCtl            SubtitleSettingsController
	runtimeContext                 context.Context
	cfg                            config.Config
	logger                         *zap.Logger
	store                          *storage.SQLiteStore
	tasks                          *tasks.Manager
	importScanner                  ImportScanner
	scanStarter                    ScanStarter
	organizeLibraryCtl             OrganizeLibraryController
	autoLibraryWatchCtl            AutoLibraryWatchController
	autoActorProfileScrapeCtl      AutoActorProfileScrapeController
	autoDownloadUpdatesCtl         AutoDownloadUpdatesController
	launchAtLoginCtl               LaunchAtLoginController
	discoveryCtl                   DiscoverySettingsController
	lanAccessCtl                   LANAccessController
	browserPluginCtl               BrowserPluginController
	curatedFrameExportFormatCtl    CuratedFrameExportFormatController
	curatedFrameExportModeCtl      CuratedFrameExportModeController
	defaultImportLibraryPathCtl    DefaultImportLibraryPathController
	backupDirectoryCtl             BackupDirectoryController
	libraryPathStorageStatus       LibraryPathStorageStatusProvider
	metadataScrapeCtl              MetadataScrapeSettings
	providerHealthChecker          ProviderHealthChecker
	proxyCtl                       ProxyController
	backendLogCtl                  BackendLogSettingsController
	playerSettingsCtl              PlayerSettingsController
	aiSettingsCtl                  AISettingsController
	aiActionProvider               AIActionProvider
	aiGovernance                   AIGovernanceProvider
	bookOrganization               BookOrganizationProvider
	mcp                            MCPProvider
	movieMetadataRefresher         MovieMetadataRefresher
	actorProfileRefresher          ActorProfileRefresher
	libraryWatchReloader           LibraryWatchReloader
	devPerformanceProvider         DevPerformanceProvider
	playbackResolver               PlaybackResolver
	nativePlaybackLauncher         NativePlaybackLauncher
	topicOrganization              TopicOrganizationProvider
	homepageRecommendations        HomepageRecommendationsProvider
	homepageRecommendationFeedback HomepageRecommendationFeedbackProvider
	actorMergeProvider             ActorMergeProvider
	personalInsightsProvider       PersonalInsightsProvider
	appUpdateProvider              AppUpdateProvider
	backupProvider                 BackupProvider
	importUploads                  *movieImportUploadSessionStore
	clientTracker                  *clienttracker.Tracker
	authAttempts                   *authAttemptLimiter
	movieClipArtifacts             *sync.Map
	movieClipInit                  sync.Once
	movieClipSlots                 chan struct{}
	movieClipWorkers               chan struct{}
	movieClipCancels               sync.Map
	comicScanStarter               ComicScanStarter
	photoScanStarter               PhotoScanStarter
	comicSettingsCtl               ComicSettingsController
	photoSettingsCtl               PhotoSettingsController
	comicLibraryWatchReloader      ComicLibraryWatchReloader
	photoLibraryWatchReloader      PhotoLibraryWatchReloader
	userCoverDraftOnce             sync.Once
	userCoverDraftStore            *userCoverDraftStore
}

// Deps bundles all dependencies needed to construct a Handler.
type Deps struct {
	Subtitles                        *subtitles.Service
	SubtitleSettingsCtl              SubtitleSettingsController
	RuntimeContext                   context.Context
	Cfg                              config.Config
	Logger                           *zap.Logger
	Store                            *storage.SQLiteStore
	Tasks                            *tasks.Manager
	ImportScanner                    ImportScanner
	ScanStarter                      ScanStarter
	ComicScanStarter                 ComicScanStarter
	PhotoScanStarter                 PhotoScanStarter
	OrganizeLibraryCtl               OrganizeLibraryController
	AutoLibraryWatchCtl              AutoLibraryWatchController
	AutoActorProfileScrapeCtl        AutoActorProfileScrapeController
	AutoDownloadUpdatesCtl           AutoDownloadUpdatesController
	LaunchAtLoginCtl                 LaunchAtLoginController
	DiscoveryCtl                     DiscoverySettingsController
	LANAccessCtl                     LANAccessController
	BrowserPluginCtl                 BrowserPluginController
	CuratedFrameExportFormatCtl      CuratedFrameExportFormatController
	CuratedFrameExportModeCtl        CuratedFrameExportModeController
	DefaultImportLibraryPathCtl      DefaultImportLibraryPathController
	BackupDirectoryCtl               BackupDirectoryController
	ComicSettingsCtl                 ComicSettingsController
	PhotoSettingsCtl                 PhotoSettingsController
	LibraryPathStorageStatusProvider LibraryPathStorageStatusProvider
	MetadataScrapeCtl                MetadataScrapeSettings
	ProviderHealthChecker            ProviderHealthChecker
	ProxyCtl                         ProxyController
	BackendLogCtl                    BackendLogSettingsController
	PlayerSettingsCtl                PlayerSettingsController
	AISettingsCtl                    AISettingsController
	AIActionProvider                 AIActionProvider
	AIGovernance                     AIGovernanceProvider
	BookOrganization                 BookOrganizationProvider
	MCP                              MCPProvider
	MovieMetadataRefresher           MovieMetadataRefresher
	ActorProfileRefresher            ActorProfileRefresher
	LibraryWatchReloader             LibraryWatchReloader
	ComicLibraryWatchReloader        ComicLibraryWatchReloader
	PhotoLibraryWatchReloader        PhotoLibraryWatchReloader
	DevPerformanceProvider           DevPerformanceProvider
	PlaybackResolver                 PlaybackResolver
	NativePlaybackLauncher           NativePlaybackLauncher
	TopicOrganization                TopicOrganizationProvider
	HomepageRecommendations          HomepageRecommendationsProvider
	HomepageRecommendationFeedback   HomepageRecommendationFeedbackProvider
	ActorMergeProvider               ActorMergeProvider
	PersonalInsightsProvider         PersonalInsightsProvider
	AppUpdateProvider                AppUpdateProvider
	BackupProvider                   BackupProvider
	ClientTracker                    *clienttracker.Tracker
}

// NewHandler creates a Handler wired with all provided dependencies.
func NewHandler(deps Deps) *Handler {
	tracker := deps.ClientTracker
	if tracker == nil {
		tracker = clienttracker.New()
	}
	importUploads := newMovieImportUploadSessionStore(deps.Store, deps.Tasks, deps.Logger)
	if deps.Store != nil && deps.Tasks != nil {
		recoveryContext := deps.RuntimeContext
		if recoveryContext == nil {
			recoveryContext = context.Background()
		}
		if err := importUploads.recover(recoveryContext); err != nil {
			importUploads.initErr = err
			if deps.Logger != nil {
				deps.Logger.Error("recover movie import upload sessions failed", zap.Error(err))
			}
		}
	}
	if deps.Store != nil && deps.RuntimeContext != nil {
		if err := deps.Store.InterruptLibraryHealthRepairRuns(deps.RuntimeContext, time.Now()); err != nil && deps.Logger != nil {
			deps.Logger.Error("mark interrupted library health repairs failed", zap.Error(err))
		}
	}
	imageRoot := ""
	if strings.TrimSpace(deps.Cfg.CacheDir) != "" {
		imageRoot = filepath.Join(deps.Cfg.CacheDir, "movie-images-v1")
	}
	h := &Handler{
		movieImages:                    movieimages.New(deps.RuntimeContext, imageRoot),
		comicScanStarter:               deps.ComicScanStarter,
		photoScanStarter:               deps.PhotoScanStarter,
		comicSettingsCtl:               deps.ComicSettingsCtl,
		photoSettingsCtl:               deps.PhotoSettingsCtl,
		comicLibraryWatchReloader:      deps.ComicLibraryWatchReloader,
		photoLibraryWatchReloader:      deps.PhotoLibraryWatchReloader,
		runtimeContext:                 deps.RuntimeContext,
		cfg:                            deps.Cfg,
		logger:                         deps.Logger,
		store:                          deps.Store,
		tasks:                          deps.Tasks,
		importScanner:                  deps.ImportScanner,
		scanStarter:                    deps.ScanStarter,
		organizeLibraryCtl:             deps.OrganizeLibraryCtl,
		autoLibraryWatchCtl:            deps.AutoLibraryWatchCtl,
		autoActorProfileScrapeCtl:      deps.AutoActorProfileScrapeCtl,
		autoDownloadUpdatesCtl:         deps.AutoDownloadUpdatesCtl,
		launchAtLoginCtl:               deps.LaunchAtLoginCtl,
		lanAccessCtl:                   deps.LANAccessCtl,
		discoveryCtl:                   deps.DiscoveryCtl,
		browserPluginCtl:               deps.BrowserPluginCtl,
		curatedFrameExportFormatCtl:    deps.CuratedFrameExportFormatCtl,
		curatedFrameExportModeCtl:      deps.CuratedFrameExportModeCtl,
		defaultImportLibraryPathCtl:    deps.DefaultImportLibraryPathCtl,
		backupDirectoryCtl:             deps.BackupDirectoryCtl,
		libraryPathStorageStatus:       deps.LibraryPathStorageStatusProvider,
		metadataScrapeCtl:              deps.MetadataScrapeCtl,
		providerHealthChecker:          deps.ProviderHealthChecker,
		proxyCtl:                       deps.ProxyCtl,
		backendLogCtl:                  deps.BackendLogCtl,
		playerSettingsCtl:              deps.PlayerSettingsCtl,
		aiSettingsCtl:                  deps.AISettingsCtl,
		subtitles:                      deps.Subtitles,
		subtitleSettingsCtl:            deps.SubtitleSettingsCtl,
		aiActionProvider:               deps.AIActionProvider,
		aiGovernance:                   deps.AIGovernance,
		bookOrganization:               deps.BookOrganization,
		mcp:                            deps.MCP,
		movieMetadataRefresher:         deps.MovieMetadataRefresher,
		actorProfileRefresher:          deps.ActorProfileRefresher,
		libraryWatchReloader:           deps.LibraryWatchReloader,
		devPerformanceProvider:         deps.DevPerformanceProvider,
		playbackResolver:               deps.PlaybackResolver,
		nativePlaybackLauncher:         deps.NativePlaybackLauncher,
		topicOrganization:              deps.TopicOrganization,
		homepageRecommendations:        deps.HomepageRecommendations,
		homepageRecommendationFeedback: deps.HomepageRecommendationFeedback,
		actorMergeProvider:             deps.ActorMergeProvider,
		personalInsightsProvider:       deps.PersonalInsightsProvider,
		appUpdateProvider:              deps.AppUpdateProvider,
		backupProvider:                 deps.BackupProvider,
		importUploads:                  importUploads,
		clientTracker:                  tracker,
		authAttempts:                   newAuthAttemptLimiter(),
		movieClipArtifacts:             &sync.Map{},
	}
	if deps.RuntimeContext != nil {
		h.startMovieClipArtifactJanitor(deps.RuntimeContext)
		if deps.Tasks != nil && deps.Store != nil && importUploads.initErr == nil {
			h.resumeMovieCommits()
			importUploads.startJanitor(deps.RuntimeContext)
		}
	}
	return h
}

// Routes builds the HTTP mux with all registered API routes, access logging, and CORS.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	h.registerWishlistRoutes(mux)

	mux.HandleFunc("GET /api/health", h.handleHealth)
	mux.HandleFunc("GET /api/server-info", h.handleServerInfo)
	mux.HandleFunc("GET /discovery/description.xml", h.handleDiscoveryDescription)
	mux.HandleFunc("GET /api/auth/status", h.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/setup-pin", localServerManagement(h.handleSetupPIN))
	mux.HandleFunc("POST /api/auth/unlock", h.handleUnlockPIN)
	mux.HandleFunc("POST /api/auth/change-pin", localServerManagement(h.handleChangePIN))
	mux.HandleFunc("POST /api/auth/lock", h.handleLockPIN)
	mux.HandleFunc("PATCH /api/auth/settings", localServerManagement(h.handlePatchAuthSettings))
	mux.HandleFunc("GET /api/auth/sessions", localServerManagement(h.handleListAuthSessions))
	mux.HandleFunc("DELETE /api/auth/sessions/{publicId}", localServerManagement(h.handleRevokeAuthSession))
	mux.HandleFunc("POST /api/auth/sessions/revoke-others", localServerManagement(h.handleRevokeOtherAuthSessions))
	mux.HandleFunc("GET /api/connected-clients", localServerManagement(h.handleConnectedClients))
	mux.HandleFunc("GET /api/events", h.handleEvents)
	mux.HandleFunc("GET /api/dev/performance", h.handleDevPerformance)
	mux.HandleFunc("GET /api/app-update/status", h.handleGetAppUpdateStatus)
	mux.HandleFunc("POST /api/app-update/check", h.handleCheckAppUpdate)
	mux.HandleFunc("POST /api/app-update/download", h.handleDownloadAppUpdateInstaller)
	mux.HandleFunc("POST /api/app-update/install", h.handleInstallAppUpdate)
	mux.HandleFunc("DELETE /api/app-update/downloaded-installer", h.handleClearDownloadedAppUpdateInstaller)
	mux.HandleFunc("GET /api/maintenance/migration/jobs/{id}", localServerManagement(h.handleMigrationJob))
	mux.HandleFunc("GET /api/maintenance/migration", localServerManagement(h.handleMigration))
	mux.HandleFunc("POST /api/maintenance/migration/{action}", localServerManagement(h.handleMigration))
	mux.HandleFunc("GET /api/maintenance/backups/latest", localServerManagement(h.handleLatestBackup))
	mux.HandleFunc("POST /api/maintenance/backups/inspect-file", localServerManagement(h.handleInspectBackupFile))
	mux.HandleFunc("POST /api/maintenance/backups", localServerManagement(h.handleCreateBackup))
	mux.HandleFunc("POST /api/maintenance/backups/verify", localServerManagement(h.handleVerifyBackup))
	mux.HandleFunc("POST /api/maintenance/backups/preflight", localServerManagement(h.handlePreflightBackupRestore))
	mux.HandleFunc("POST /api/library/health/scan", localServerManagement(h.handleScanLibraryHealth))
	mux.HandleFunc("POST /api/library/health/repairs", localServerManagement(h.handleStartLibraryHealthRepair))
	mux.HandleFunc("GET /api/metadata/scrape-batches", h.handleListMetadataScrapeBatches)
	mux.HandleFunc("GET /api/metadata/scrape-batches/{batchId}", h.handleGetMetadataScrapeBatch)
	mux.HandleFunc("POST /api/metadata/scrape-batches/{batchId}/revert", localServerManagement(h.handleRevertMetadataScrapeBatch))
	mux.HandleFunc("GET /api/maintenance/file-recovery/candidates", h.handleListFileRecoveryCandidates)
	mux.HandleFunc("POST /api/maintenance/file-recovery/candidates/{candidateId}/confirm", localServerManagement(h.handleConfirmFileRecoveryCandidate))
	mux.HandleFunc("POST /api/maintenance/file-recovery/candidates/{candidateId}/reject", localServerManagement(h.handleRejectFileRecoveryCandidate))
	mux.HandleFunc("GET /api/library/health/repairs/{repairId}", localServerManagement(h.handleGetLibraryHealthRepair))
	mux.HandleFunc("POST /api/library/health/actions", localServerManagement(h.handleStartLibraryHealthAction))
	mux.HandleFunc("GET /api/library/topics", h.handleListTopics)
	mux.HandleFunc("GET /api/library/topics/{topicId}", h.handleGetTopic)
	mux.HandleFunc("PATCH /api/library/topics/{topicId}", h.handleGetTopic)
	mux.HandleFunc("GET /api/homepage/topics", h.handleHomepageTopics)
	mux.HandleFunc("GET /api/ai/tag-organizations", h.handleTagOrganizations)
	mux.HandleFunc("GET /api/ai/tag-organizations/stats", h.handleTagOrganizationStats)
	mux.HandleFunc("GET /api/ai/tag-organizations/issues", h.handleTagOrganizationIssues)
	mux.HandleFunc("POST /api/ai/book-organizations", localServerManagement(h.handleBookOrganizations))
	mux.HandleFunc("GET /api/ai/book-organizations/{jobId}/items", h.handleBookOrganizationItems)
	mux.HandleFunc("POST /api/ai/book-organizations/{jobId}/{operation}", localServerManagement(h.handleBookOrganizations))
	mux.HandleFunc("POST /api/ai/tag-organizations", h.handleTagOrganizations)
	mux.HandleFunc("POST /api/ai/tag-organizations/preview", h.handleTagOrganizationPreview)
	mux.HandleFunc("GET /api/ai/tag-organizations/{jobId}", h.handleTagOrganization)
	mux.HandleFunc("DELETE /api/ai/tag-organizations/{jobId}", h.handleTagOrganization)
	mux.HandleFunc("GET /api/ai/tag-organizations/{jobId}/{operation}", h.handleTagOrganization)
	mux.HandleFunc("POST /api/ai/tag-organizations/{jobId}/{operation}", h.handleTagOrganization)
	mux.HandleFunc("GET /api/homepage/recommendations", h.handleGetHomepageRecommendations)
	mux.HandleFunc("POST /api/homepage/recommendations/refresh", h.handleRefreshHomepageRecommendations)
	mux.HandleFunc("GET /api/homepage/recommendations/feedback", h.handleListHomepageRecommendationFeedback)
	mux.HandleFunc("POST /api/homepage/recommendations/feedback", h.handleCreateHomepageRecommendationFeedback)
	mux.HandleFunc("DELETE /api/homepage/recommendations/feedback/{feedbackId}", h.handleDeleteHomepageRecommendationFeedback)
	mux.HandleFunc("GET /api/library/played-movies", h.handleListPlayedMovies)
	mux.HandleFunc("POST /api/library/played-movies/{movieId}", h.handleRecordPlayedMovie)
	mux.HandleFunc("GET /api/library/saved-views", h.handleListSavedViews)
	mux.HandleFunc("POST /api/library/saved-views", h.handleCreateSavedView)
	mux.HandleFunc("PUT /api/library/saved-views/order", h.handleReorderSavedViews)
	mux.HandleFunc("PATCH /api/library/saved-views/{savedViewId}", h.handlePatchSavedView)
	mux.HandleFunc("DELETE /api/library/saved-views/{savedViewId}", h.handleDeleteSavedView)
	mux.HandleFunc("GET /api/library/movies", h.handleListMovies)
	mux.HandleFunc("POST /api/library/movies/summaries", h.handleMovieCards)
	mux.HandleFunc("GET /api/library/actors", h.handleListActors)
	mux.HandleFunc("GET /api/library/actors/profile", h.handleGetActorProfile)
	mux.HandleFunc("GET /api/library/actors/{name}/asset/avatar", h.handleGetActorAvatarAsset)
	mux.HandleFunc("POST /api/library/actors/scrape", h.handleScrapeActorProfile)
	mux.HandleFunc("PATCH /api/library/actors/tags", h.handlePatchActorUserTags)
	mux.HandleFunc("PATCH /api/library/actors/external-links", h.handlePatchActorExternalLinks)
	mux.HandleFunc("POST /api/library/actors/merge-preview", h.handlePreviewActorMerge)
	mux.HandleFunc("POST /api/library/actors/merge", h.handleApplyActorMerge)
	mux.HandleFunc("GET /api/library/actors/merge-audits", h.handleListActorMergeAudits)
	mux.HandleFunc("GET /api/insights/captures", h.handleCaptureInsights)
	mux.HandleFunc("PUT /api/insights/captures/recommendations", localServerManagement(h.handleCaptureRecommendations))
	mux.HandleFunc("GET /api/insights/overview", h.handleGetPersonalInsightsOverview)
	mux.HandleFunc("GET /api/insights/breakdown", h.handleGetPersonalInsightsBreakdown)
	mux.HandleFunc("GET /api/library/movies/{movieId}/asset/preview/{index}", h.handleGetMoviePreviewAsset)
	mux.HandleFunc("GET /api/library/movies/{movieId}/asset/{kind}", h.handleGetMovieAsset)
	mux.HandleFunc("POST /api/library/movies/{movieId}/user-cover/preview", h.handlePreviewUserCover)
	mux.HandleFunc("GET /api/library/movies/{movieId}/user-cover/preview/{token}", h.handleGetUserCoverPreview)
	mux.HandleFunc("POST /api/library/movies/{movieId}/user-cover", h.handleSetUserCover)
	mux.HandleFunc("DELETE /api/library/movies/{movieId}/user-cover", h.handleDeleteUserCover)
	mux.HandleFunc("GET /api/library/movies/{movieId}/playback", h.handleGetMoviePlayback)
	mux.HandleFunc("POST /api/library/movies/{movieId}/playback-session", h.handleCreatePlaybackSession)
	mux.HandleFunc("POST /api/library/movies/{movieId}/native-play", h.handleLaunchNativePlayback)
	mux.HandleFunc("GET /api/library/movies/{movieId}/stream", h.handleStreamMovie)
	mux.HandleFunc("GET /api/playback/sessions/recent", h.handleGetRecentPlaybackSessions)
	mux.HandleFunc("GET /api/playback/sessions/{sessionId}", h.handleGetPlaybackSession)
	mux.HandleFunc("GET /api/playback/sessions/{sessionId}/hls/{file}", h.handleGetPlaybackSessionFile)
	mux.HandleFunc("DELETE /api/playback/sessions/{sessionId}", h.handleDeletePlaybackSession)
	mux.HandleFunc("POST /api/library/movies/{movieId}/reveal", h.handleRevealMovieInFileManager)
	mux.HandleFunc("GET /api/library/movies/{movieId}/comment", h.handleGetMovieComment)
	mux.HandleFunc("PUT /api/library/movies/{movieId}/comment", h.handlePutMovieComment)
	mux.HandleFunc("GET /api/library/movies/{movieId}", h.handleGetMovie)
	mux.HandleFunc("PATCH /api/library/movies/{movieId}", h.handlePatchMovie)
	mux.HandleFunc("POST /api/library/movies/{movieId}/field-protection", localServerManagement(h.handleSetMovieFieldProtection))
	mux.HandleFunc("POST /api/library/movies/{movieId}/restore", h.handleRestoreMovie)
	mux.HandleFunc("POST /api/library/movies/{movieId}/scrape", h.handleRefreshMovieMetadata)
	mux.HandleFunc("POST /api/library/movies/{movieId}/clips", h.handleCreateMovieClip)
	mux.HandleFunc("POST /api/library/movies/{movieId}/frame", h.handleExtractMovieFrame)
	mux.HandleFunc("DELETE /api/tasks/{taskId}/clip", h.handleCancelMovieClip)
	mux.HandleFunc("POST /api/library/metadata-scrape", h.handleMetadataScrapeByPaths)
	mux.HandleFunc("DELETE /api/library/movies/{movieId}", h.handleDeleteMovie)
	mux.HandleFunc("GET /api/settings", h.handleGetSettings)
	mux.HandleFunc("PATCH /api/settings", localServerManagement(h.handlePatchSettings))
	mux.HandleFunc("POST /api/settings/logs/reveal", localServerManagement(h.handleRevealLogDirectory))
	mux.HandleFunc("POST /api/import/movies", h.handleImportMovies)
	mux.HandleFunc("POST /api/import/movies/code-check", h.handleCheckImportMovieCodes)
	mux.HandleFunc("POST /api/import/movies/uploads", h.handleCreateMovieImportUpload)
	mux.HandleFunc("GET /api/import/movies/uploads/{uploadId}", h.handleGetMovieImportUpload)
	mux.HandleFunc("DELETE /api/import/movies/uploads/{uploadId}", h.handleAbortMovieImportUpload)
	mux.HandleFunc("PUT /api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}", h.handlePutMovieImportUploadChunk)
	mux.HandleFunc("POST /api/import/movies/uploads/{uploadId}/commit", h.handleCommitMovieImportUpload)
	mux.HandleFunc("POST /api/import/comics", h.handleImportComics)
	mux.HandleFunc("POST /api/import/photos", h.handleImportPhotos)
	mux.HandleFunc("POST /api/library/paths", localLibraryPathManagement(h.handleAddLibraryPath))
	mux.HandleFunc("GET /api/library/paths/storage-status", h.handleGetLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/paths/storage-status/check", h.handleCheckLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/paths/{id}/reveal", localLibraryPathManagement(h.handleRevealLibraryPathInFileManager))
	mux.HandleFunc("POST /api/library/paths/{id}/storage-binding/rebind", localLibraryPathManagement(h.handleRebindLibraryPathStorage))
	mux.HandleFunc("PATCH /api/library/paths/{id}", localLibraryPathManagement(h.handlePatchLibraryPath))
	mux.HandleFunc("DELETE /api/library/paths/{id}", localLibraryPathManagement(h.handleDeleteLibraryPath))
	mux.HandleFunc("POST /api/scans", h.handleStartScan)
	mux.HandleFunc("GET /api/library/comics/paths", h.handleListComicLibraryPaths)
	mux.HandleFunc("POST /api/library/comics/paths", localLibraryPathManagement(h.handleAddComicLibraryPath))
	mux.HandleFunc("PATCH /api/library/comics/paths/{id}", localLibraryPathManagement(h.handlePatchComicLibraryPath))
	mux.HandleFunc("DELETE /api/library/comics/paths/{id}", localLibraryPathManagement(h.handleDeleteComicLibraryPath))
	mux.HandleFunc("GET /api/library/photos/paths", h.handleListPhotoLibraryPaths)
	mux.HandleFunc("POST /api/library/photos/paths", localLibraryPathManagement(h.handleAddPhotoLibraryPath))
	mux.HandleFunc("PATCH /api/library/photos/paths/{id}", localLibraryPathManagement(h.handlePatchPhotoLibraryPath))
	mux.HandleFunc("DELETE /api/library/photos/paths/{id}", localLibraryPathManagement(h.handleDeletePhotoLibraryPath))
	mux.HandleFunc("POST /api/library/photos/scans", h.handleStartPhotoScan)
	mux.HandleFunc("GET /api/library/photos", h.handleListPhotos)
	mux.HandleFunc("GET /api/library/photos/{photoId}", h.handleGetPhoto)
	mux.HandleFunc("PATCH /api/library/photos/{photoId}", h.handlePatchPhoto)
	mux.HandleFunc("DELETE /api/library/photos/{photoId}", h.handleDeletePhoto)
	mux.HandleFunc("PATCH /api/library/photos/books/{photoId}/tags", h.handleReplacePhotoTags)
	mux.HandleFunc("GET /api/library/photos/books/{photoId}/comment", h.handleGetPhotoComment)
	mux.HandleFunc("PUT /api/library/photos/books/{photoId}/comment", h.handlePutPhotoComment)
	mux.HandleFunc("GET /api/library/photos/books/{photoId}/pages", h.handleListPhotoPages)
	mux.HandleFunc("GET /api/library/photos/books/{photoId}/pages/{pageIndex}/image", h.handleGetPhotoPageImage)
	mux.HandleFunc("GET /api/library/photos/books/{photoId}/pages/{pageIndex}/thumbnail", h.handleGetPhotoPageThumbnail)
	mux.HandleFunc("POST /api/library/comics/scans", h.handleStartComicScan)
	mux.HandleFunc("GET /api/library/comics/cache/status", h.handleGetComicCacheStatus)
	mux.HandleFunc("POST /api/library/comics/cache/cleanup", localServerManagement(h.handleCleanupComicCache))
	mux.HandleFunc("GET /api/library/comics", h.handleListComics)
	mux.HandleFunc("GET /api/library/comics/{comicId}", h.handleGetComic)
	mux.HandleFunc("PATCH /api/library/comics/{comicId}", h.handlePatchComic)
	mux.HandleFunc("DELETE /api/library/comics/{comicId}", h.handleDeleteComic)
	mux.HandleFunc("POST /api/library/comics/books/{comicId}/reveal", h.handleRevealComicSource)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/pages", h.handleListComicPages)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/pages/{pageIndex}/image", h.handleGetComicPageImage)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/pages/{pageIndex}/thumbnail", h.handleGetComicPageThumbnail)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/progress", h.handleGetComicProgress)
	mux.HandleFunc("PUT /api/library/comics/books/{comicId}/progress", h.handlePutComicProgress)
	mux.HandleFunc("DELETE /api/library/comics/books/{comicId}/progress", h.handleDeleteComicProgress)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/preferences", h.handleGetComicPreferences)
	mux.HandleFunc("PUT /api/library/comics/books/{comicId}/preferences", h.handlePutComicPreferences)
	mux.HandleFunc("GET /api/library/comics/books/{comicId}/comment", h.handleGetComicComment)
	mux.HandleFunc("PUT /api/library/comics/books/{comicId}/comment", h.handlePutComicComment)
	mux.HandleFunc("GET /api/tasks/recent", h.handleGetRecentTasks)
	mux.HandleFunc("GET /api/tasks/{taskId}/artifact", h.handleGetMovieClipArtifact)
	mux.HandleFunc("GET /api/tasks/{taskId}", h.handleGetTaskStatus)

	mux.HandleFunc("GET /api/playback/progress", h.handleListPlaybackProgress)
	mux.HandleFunc("PUT /api/playback/progress/{movieId}", h.handlePutPlaybackProgress)
	mux.HandleFunc("DELETE /api/playback/progress/{movieId}", h.handleDeletePlaybackProgress)
	mux.HandleFunc("GET /api/playback/watch-time/daily", h.handleListPlaybackWatchTimeDaily)
	mux.HandleFunc("POST /api/playback/watch-time/daily", h.handlePostPlaybackWatchTimeDaily)

	mux.HandleFunc("GET /api/curated-frames", h.handleListCuratedFrames)
	mux.HandleFunc("GET /api/curated-frames/stats", h.handleGetCuratedFrameStats)
	mux.HandleFunc("GET /api/curated-frames/tags", h.handleListCuratedFrameTags)
	mux.HandleFunc("GET /api/curated-frames/actors", h.handleListCuratedFrameActors)
	mux.HandleFunc("POST /api/curated-frames", h.handlePostCuratedFrame)
	mux.HandleFunc("GET /api/curated-frames/{id}/thumbnail", h.handleGetCuratedFrameThumbnail)
	mux.HandleFunc("GET /api/curated-frames/{id}/motion", h.handleGetCuratedFrameMotion)
	mux.HandleFunc("GET /api/curated-frames/{id}/image", h.handleGetCuratedFrameImage)
	mux.HandleFunc("PATCH /api/curated-frames/{id}/tags", h.handlePatchCuratedFrameTags)
	mux.HandleFunc("DELETE /api/curated-frames/{id}", h.handleDeleteCuratedFrame)
	mux.HandleFunc("POST /api/curated-frames/export", h.handlePostCuratedFramesExport)

	mux.HandleFunc("POST /api/providers/ping", localServerManagement(h.handlePingProvider))
	mux.HandleFunc("POST /api/providers/ping-all", localServerManagement(h.handlePingAllProviders))

	mux.HandleFunc("POST /api/proxy/ping-javbus", localServerManagement(h.handleProxyPingJavbus))
	mux.HandleFunc("POST /api/proxy/ping-google", localServerManagement(h.handleProxyPingGoogle))

	h.registerSubtitleRoutes(mux)
	h.registerTaskCenterRoutes(mux)
	mux.HandleFunc("POST /api/ai/provider/test", localServerManagement(h.handleAIProviderTest))
	mux.HandleFunc("POST /api/ai/actions/{name}", h.handleAIAction)
	mux.HandleFunc("POST /api/ai/confirm", h.handleAIConfirm)
	mux.HandleFunc("GET /api/ai/settings", h.handleAIGovernance)
	mux.HandleFunc("PATCH /api/ai/settings", localServerManagement(h.handleAIGovernance))
	mux.HandleFunc("GET /api/ai/usage", localServerManagement(h.handleAIReport))
	mux.HandleFunc("GET /api/ai/audit", localServerManagement(h.handleAIAudit))
	mux.HandleFunc("POST /api/ai/cleanup", localServerManagement(h.handleAICleanup))
	mux.HandleFunc("GET /api/ai/mcp/settings", h.handleMCPSettings)
	mux.HandleFunc("PATCH /api/ai/mcp/settings", localServerManagement(h.handleMCPSettings))
	mux.HandleFunc("POST /api/ai/mcp/token/rotate", localServerManagement(h.handleMCPRotateToken))
	mux.HandleFunc("DELETE /api/ai/mcp/token", localServerManagement(h.handleMCPRevokeToken))
	mux.HandleFunc("GET /api/ai/mcp/snapshots", h.handleMCPListSnapshots)
	mux.HandleFunc("GET /api/ai/mcp/snapshots/{batchId}", h.handleMCPGetSnapshotDetail)
	mux.HandleFunc("POST /api/ai/mcp/snapshots/{batchId}/revert", localServerManagement(h.handleMCPRevertSnapshotBatch))
	mux.HandleFunc("POST /api/ai/mcp/snapshots/entries/{entryId}/revert", localServerManagement(h.handleMCPRevertSnapshotEntry))
	mux.HandleFunc("/api/mcp", h.handleMCPProtocol)

	return WithAccessLog(h.logger, withClientTracking(h.withRequestSecurity(h.withAuthLock(withMovieFileSelection(mux))), h.clientTracker))
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, contracts.HealthDTO{
		CanManageLibraryPaths: isDirectLocalRequest(r),
		Name:                  version.BackendName(),
		Version:               version.ProductVersion(),
		BuildStamp:            version.Stamp(),
		Channel:               version.Channel,
		InstallerVersion:      version.PackageVersion(),
		Transport:             "http",
		DatabasePath:          h.cfg.DatabasePath,
	})
}

func (h *Handler) handleDevPerformance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.devPerformanceProvider == nil {
		writeJSON(w, http.StatusOK, contracts.DevPerformanceSummaryDTO{Supported: false})
		return
	}
	writeJSON(w, http.StatusOK, h.devPerformanceProvider.GetDevPerformanceSummary(r.Context()))
}

func (h *Handler) handleRevealLibraryPathInFileManager(w http.ResponseWriter, r *http.Request) {
	if !requireLocalDesktopOperation(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	dto, err := h.store.GetLibraryPath(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("get library path for reveal failed", zap.Error(err), zap.String("id", id))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load library path")
		return
	}

	absDir := filepath.Clean(strings.TrimSpace(dto.Path))
	if absDir == "" || !filepath.IsAbs(absDir) {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path is invalid")
		return
	}

	info, err := os.Stat(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path directory not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("stat library path for reveal failed", zap.Error(err), zap.String("path", absDir))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to access library path")
		return
	}
	if !info.IsDir() {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path directory not found")
		return
	}

	revealCtx, revealCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer revealCancel()
	if err := openDirectoryFn(revealCtx, absDir); err != nil {
		if h.logger != nil {
			h.logger.Warn("open library path in file manager failed", zap.Error(err), zap.String("path", absDir))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to open file manager")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleImportMovies(w http.ResponseWriter, r *http.Request) {
	timing := newImportTiming("multipart")
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.store == nil || h.tasks == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "movie import runtime not available")
		return
	}

	targetID := h.defaultImportLibraryPathID()
	if targetID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeImportTargetNotConfigured, "default import library path is not configured")
		return
	}
	target, err := h.store.GetLibraryPath(r.Context(), targetID)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path was not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("load default import library path failed", zap.Error(err), zap.String("libraryPathId", targetID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load default import library path")
		return
	}
	targetRoot := filepath.Clean(strings.TrimSpace(target.Path))
	if targetRoot == "" || targetRoot == "." {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path is invalid")
		return
	}
	if stat, err := os.Stat(targetRoot); err != nil || !stat.IsDir() {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path is unavailable")
		return
	}

	reader, err := r.MultipartReader()
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "multipart form data is required")
		return
	}

	task := h.tasks.CreateContext(r.Context(), contracts.TaskTypeImportMovies, map[string]any{
		"targetLibraryPathId": target.ID,
		"targetPath":          targetRoot,
		"stage":               "copying",
		"completedFiles":      0,
		"failedFiles":         0,
	})
	task = h.tasks.Start(task.TaskID, "Importing movies")
	h.saveTaskSnapshot(r.Context(), task)
	throttle := newImportProgressThrottle(time.Now())

	var (
		totalFiles      int
		completedFiles  int
		failedFiles     int
		copiedBytes     int64
		declaredBytes   int64
		pendingRelPath  string
		errorItems      []map[string]any
		published       []string
		lastCurrentName string
	)

	defer func() {
		timing.outcome = task.Status
		timing.bytes = copiedBytes
		timing.log(h.logger, task.Type, task.TaskID)
	}()

	progressPatch := func(extra map[string]any) map[string]any {
		patch := map[string]any{
			"targetLibraryPathId": target.ID,
			"targetPath":          targetRoot,
			"stage":               "copying",
			"totalFiles":          totalFiles,
			"completedFiles":      completedFiles,
			"failedFiles":         failedFiles,
			"copiedBytes":         copiedBytes,
			"totalBytes":          declaredBytes,
			"currentFileName":     lastCurrentName,
			"errorItems":          errorItems,
		}
		for k, v := range extra {
			patch[k] = v
		}
		return patch
	}

	interrupted := false
	for {
		part, err := reader.NextPart()
		// Only a clean final boundary returns bare EOF. A truncated stream can wrap EOF.
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(published) > 0 {
				interrupted = true
				break
			}
			task = h.tasks.ProgressWithMetadata(task.TaskID, task.Progress, "Failed to read import payload", progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportSourceUnavailable, "failed to read import payload")
			h.saveTaskSnapshot(r.Context(), task)
			writeJSON(w, http.StatusAccepted, task)
			return
		}

		formName := part.FormName()
		fileName := strings.TrimSpace(part.FileName())
		if fileName == "" {
			value, _ := io.ReadAll(io.LimitReader(part, 64*1024))
			switch formName {
			case "relativePath":
				pendingRelPath = strings.TrimSpace(string(value))
			case "totalBytes":
				if n, err := strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64); err == nil && n > 0 {
					declaredBytes = n
					if totalFiles == 0 {
						if err := ensureImportDiskSpace(targetRoot, declaredBytes); err != nil {
							task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportNotEnoughSpace, "not enough disk space on the default import path")
							h.saveTaskSnapshot(r.Context(), task)
							writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeImportNotEnoughSpace, "not enough disk space on the default import path")
							return
						}
					}
				}
			}
			_ = part.Close()
			continue
		}

		totalFiles++
		lastCurrentName = fileName
		relPath := sanitizeImportRelativePath(pendingRelPath, fileName)
		pendingRelPath = ""
		if !isSupportedImportVideoPath(relPath) {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportSourceUnavailable, "unsupported video file type"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped unsupported file "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		destPath, err := importDestinationPath(targetRoot, relPath)
		if err != nil {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportSourceUnavailable, "invalid destination path"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped invalid path "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		if _, err := os.Stat(destPath); err == nil {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportConflict, "target file already exists"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped existing file "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to prepare "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to prepare "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		tempPath := destPath + "." + task.TaskID + ".tmp"
		start := time.Now()
		n, err := copyImportPartToFile(tempPath, part, func(delta int64) {
			copiedBytes += delta
			publish, save := throttle.due(time.Now(), copiedBytes)
			if !publish {
				return
			}
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Copying "+fileName, progressPatch(nil))
			if save {
				h.saveTaskSnapshot(r.Context(), task)
			}
		})
		timing.copyTime += time.Since(start)
		_ = part.Close()
		if err != nil {
			_ = os.Remove(tempPath)
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to copy "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}
		start = time.Now()
		err = h.publishImport("scan.library", destPath, func() error { return os.Rename(tempPath, destPath) })
		timing.publish += time.Since(start)
		if err != nil {
			_ = os.Remove(tempPath)
			copiedBytes -= n
			if copiedBytes < 0 {
				copiedBytes = 0
			}
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to finish "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}
		completedFiles++
		published = append(published, destPath)
		task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Copied "+fileName, progressPatch(nil))
		h.saveTaskSnapshot(r.Context(), task)
	}

	finalPatch := progressPatch(map[string]any{"stage": "completed"})
	if totalFiles == 0 {
		finalPatch["stage"] = "failed"
		task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "No movie files were provided", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeBadRequest, "no movie files were provided")
		h.saveTaskSnapshot(r.Context(), task)
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "no movie files were provided")
		return
	}

	batch := contracts.ImportScan{Type: "scan.library", ImportTaskID: task.TaskID, LibraryID: target.ID, Root: targetRoot, Files: published}
	scanErr := h.queueMultipartScan(r.Context(), batch, finalPatch, &timing)
	if interrupted {
		task = h.interruptedImport(r.Context(), task.TaskID, finalPatch)
		writeJSON(w, http.StatusAccepted, task)
		return
	}
	if scanErr != nil && failedFiles == 0 {
		finalPatch["stage"] = "partial_failed"
		task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movies copied, but scan could not start", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		task = h.tasks.PartialFail(task.TaskID, contracts.ErrorCodeImportScanFailed, "movies copied, but scan could not start", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		writeJSON(w, http.StatusAccepted, task)
		return
	}

	if failedFiles > 0 {
		finalPatch["stage"] = "partial_failed"
		if completedFiles == 0 {
			finalPatch["stage"] = "failed"
			task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movie import failed", finalPatch)
			h.saveTaskSnapshot(r.Context(), task)
			task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportCopyFailed, "movie import failed")
			h.saveTaskSnapshot(r.Context(), task)
			writeJSON(w, http.StatusAccepted, task)
			return
		}
		task = h.tasks.PartialFail(task.TaskID, contracts.ErrorCodeImportCopyFailed, "movie import partially completed", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		writeJSON(w, http.StatusAccepted, task)
		return
	}

	task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movie import completed", finalPatch)
	h.saveTaskSnapshot(r.Context(), task)
	task = h.tasks.Complete(task.TaskID, "Movie import completed")
	h.saveTaskSnapshot(r.Context(), task)
	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) defaultImportLibraryPathID() string {
	if h.defaultImportLibraryPathCtl != nil {
		return strings.TrimSpace(h.defaultImportLibraryPathCtl.DefaultImportLibraryPathID())
	}
	return strings.TrimSpace(h.cfg.DefaultImportLibraryPathID)
}

func (h *Handler) saveTaskSnapshot(ctx context.Context, task contracts.TaskDTO) {
	if h.store == nil {
		return
	}
	if err := h.store.SaveTask(ctx, task); err != nil && h.logger != nil {
		h.logger.Warn("save task snapshot failed", zap.Error(err), zap.String("taskId", task.TaskID))
	}
}

type importProgressThrottle struct {
	progress *importTaskSnapshotThrottle
	snapshot *importTaskSnapshotThrottle
}

func newImportProgressThrottle(start time.Time) importProgressThrottle {
	return importProgressThrottle{
		progress: newImportTaskSnapshotThrottle(start, 200*time.Millisecond, 8<<20),
		snapshot: newImportTaskSnapshotThrottle(start, importTaskSnapshotMinInterval, importTaskSnapshotMinBytes),
	}
}

// A due snapshot needs fresh metadata even if progress was just published.
// File results and terminal states bypass both throttles.
func (t importProgressThrottle) due(now time.Time, copiedBytes int64) (publish, save bool) {
	save = t.snapshot.ShouldSave(now, copiedBytes, false)
	return t.progress.ShouldSave(now, copiedBytes, save), save
}

type importTaskSnapshotThrottle struct {
	lastSavedAt    time.Time
	lastSavedBytes int64
	minInterval    time.Duration
	minBytes       int64
}

func newImportTaskSnapshotThrottle(start time.Time, minInterval time.Duration, minBytes int64) *importTaskSnapshotThrottle {
	return &importTaskSnapshotThrottle{
		lastSavedAt: start,
		minInterval: minInterval,
		minBytes:    minBytes,
	}
}

func (t *importTaskSnapshotThrottle) ShouldSave(now time.Time, copiedBytes int64, force bool) bool {
	if force {
		t.markSaved(now, copiedBytes)
		return true
	}
	if t.minBytes > 0 && copiedBytes-t.lastSavedBytes >= t.minBytes {
		t.markSaved(now, copiedBytes)
		return true
	}
	if t.minInterval > 0 && now.Sub(t.lastSavedAt) >= t.minInterval {
		t.markSaved(now, copiedBytes)
		return true
	}
	return false
}

func (t *importTaskSnapshotThrottle) markSaved(now time.Time, copiedBytes int64) {
	t.lastSavedAt = now
	t.lastSavedBytes = copiedBytes
}

func mergeTaskMetadata(current map[string]any, patch map[string]any) map[string]any {
	if current == nil && patch == nil {
		return nil
	}
	out := make(map[string]any, len(current)+len(patch))
	for k, v := range current {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out
}

func importErrorItem(fileName, code, message string) map[string]any {
	return map[string]any{
		"fileName": fileName,
		"code":     code,
		"message":  message,
	}
}

func sanitizeImportRelativePath(relativePath string, fallbackFileName string) string {
	raw := strings.TrimSpace(relativePath)
	if raw == "" {
		raw = strings.TrimSpace(fallbackFileName)
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	parts := strings.Split(raw, "/")
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		part = sanitizeImportPathSegment(part)
		if part == "" || part == "." || part == ".." {
			continue
		}
		clean = append(clean, part)
	}
	if len(clean) == 0 {
		name := sanitizeImportPathSegment(filepath.Base(strings.TrimSpace(fallbackFileName)))
		if name == "" {
			name = "movie"
		}
		clean = append(clean, name)
	}
	return filepath.Join(clean...)
}

func sanitizeImportPathSegment(segment string) string {
	segment = strings.TrimSpace(segment)
	segment = filepath.Base(segment)
	segment = strings.TrimSpace(segment)
	if segment == "" || segment == "." || segment == ".." {
		return ""
	}
	replacer := strings.NewReplacer(
		"<", "_",
		">", "_",
		":", "_",
		`"`, "_",
		"|", "_",
		"?", "_",
		"*", "_",
	)
	segment = replacer.Replace(segment)
	segment = strings.Map(func(r rune) rune {
		if r < 32 {
			return '_'
		}
		return r
	}, segment)
	return strings.Trim(segment, " .")
}

func importDestinationPath(root string, relativePath string) (string, error) {
	root = filepath.Clean(root)
	dest := filepath.Clean(filepath.Join(root, relativePath))
	rel, err := filepath.Rel(root, dest)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("destination escapes import root")
	}
	return dest, nil
}

func isSupportedImportVideoPath(path string) bool {
	return contracts.IsSupportedVideoExtension(filepath.Ext(strings.TrimSpace(path)))
}

// importDiskSpaceMarginBytes keeps a safety buffer on top of the declared import
// payload so a copy does not fill the target volume to the last byte.
const importDiskSpaceMarginBytes = 512 * 1024 * 1024

var errImportNotEnoughSpace = errors.New("target volume does not have enough free space for the import payload")

// ensureImportDiskSpace returns errImportNotEnoughSpace when targetRoot cannot
// hold requiredBytes plus the safety margin. The probe is advisory: on lookup
// failure the import proceeds and still relies on write-time error classification.
func ensureImportDiskSpace(targetRoot string, requiredBytes int64) error {
	if requiredBytes <= 0 {
		return nil
	}
	available, err := diskutil.AvailableDiskBytes(targetRoot)
	if err != nil {
		return nil
	}
	need := uint64(requiredBytes)
	if need > available || available-need < importDiskSpaceMarginBytes {
		return errImportNotEnoughSpace
	}
	return nil
}

// Each copy owns its buffer until the final read or write has returned.
var importCopyBuffers = sync.Pool{New: func() any { return new([importCopyBufferSize]byte) }}

func copyImportPartToFile(tempPath string, src io.Reader, onProgress func(delta int64)) (int64, error) {
	dst, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() { _ = dst.Close() }()

	buf := importCopyBuffers.Get().(*[importCopyBufferSize]byte)
	defer importCopyBuffers.Put(buf)
	var copied int64
	for {
		nr, er := src.Read(buf[:])
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				copied += int64(nw)
				if onProgress != nil {
					onProgress(int64(nw))
				}
			}
			if ew != nil {
				return copied, ew
			}
			if nw != nr {
				return copied, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				break
			}
			return copied, er
		}
	}
	if err := dst.Sync(); err != nil {
		return copied, err
	}
	return copied, nil
}

func importProgressPercent(copiedBytes int64, declaredTotalBytes int64) int {
	if declaredTotalBytes <= 0 {
		return 0
	}
	p := int((float64(copiedBytes) / float64(declaredTotalBytes)) * 100)
	if p < 0 {
		return 0
	}
	if p > 99 {
		return 99
	}
	return p
}

func classifyImportCopyError(err error) string {
	if err == nil {
		return contracts.ErrorCodeImportCopyFailed
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "no space left") || strings.Contains(msg, "not enough space") || strings.Contains(msg, "disk full") {
		return contracts.ErrorCodeImportNotEnoughSpace
	}
	return contracts.ErrorCodeImportCopyFailed
}

func (h *Handler) handleAddLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	var body contracts.AddLibraryPathRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "path is required")
		return
	}

	dto, err := h.store.AddLibraryPath(r.Context(), path, strings.TrimSpace(body.Title))
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotAbsolute) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "library path must be an absolute path")
			return
		}
		if errors.Is(err, storage.ErrLibraryPathDuplicate) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "library path already exists")
			return
		}
		h.logger.Error("add library path failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to add library path")
		return
	}

	h.reloadLibraryWatchIfAny(r.Context())

	resp := contracts.AddLibraryPathResponse{LibraryPathDTO: dto}
	if h.scanStarter != nil {
		if task, err := h.scanStarter.StartScan(r.Context(), []string{dto.Path}); err != nil {
			if errors.Is(err, contracts.ErrScanAlreadyRunning) {
				if h.logger != nil {
					h.logger.Warn("add library path: initial scan skipped (scan already in progress)", zap.String("path", dto.Path))
				}
			} else if h.logger != nil {
				h.logger.Warn("add library path: failed to start initial scan", zap.Error(err), zap.String("path", dto.Path))
			}
		} else {
			resp.ScanTask = &task
		}
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) handleGetLibraryPathStorageStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}
	dto, err := h.libraryPathStorageStatus.ListLibraryPathStorageStatus(r.Context())
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to read library path storage status")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleCheckLibraryPathStorageStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}

	var body contracts.CheckLibraryPathStorageStatusRequest
	if r.Body != nil && r.Body != http.NoBody {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid storage status check request")
			return
		}
	}

	dto, err := h.libraryPathStorageStatus.CheckLibraryPathStorageStatus(r.Context(), body.LibraryPathIDs)
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to check library path storage status")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleRebindLibraryPathStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.libraryPathStorageStatus == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library path storage status is not available")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "library path id is required")
		return
	}
	dto, err := h.libraryPathStorageStatus.RebindLibraryPathStorage(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to rebind library path storage")
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleDeleteLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	_, err := h.store.DeleteLibraryPathAndPruneOrphanMovies(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		h.logger.Error("delete library path failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to delete library path")
		return
	}
	h.reloadLibraryWatchIfAny(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handlePatchLibraryPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "id is required")
		return
	}

	var body contracts.UpdateLibraryPathRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	dto, err := h.store.UpdateLibraryPathTitle(r.Context(), id, body.Title)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "library path not found")
			return
		}
		h.logger.Error("update library path title failed", zap.Error(err))
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to update library path")
		return
	}

	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleStartScan(w http.ResponseWriter, r *http.Request) {
	var request contracts.StartScanRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid json body")
			return
		}
	}

	task, err := h.scanStarter.StartScan(r.Context(), request.Paths)
	if err != nil {
		if errors.Is(err, contracts.ErrScanAlreadyRunning) {
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, "scan already in progress")
			return
		}
		if h.logger != nil {
			h.logger.Warn("start scan failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to start scan")
		return
	}

	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) handleGetTaskStatus(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskId")
	if taskID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "taskId is required")
		return
	}

	task, ok := h.tasks.Get(taskID)
	if !ok && h.store != nil {
		if strings.HasPrefix(taskID, contracts.TaskTypeImportMovies+"-") {
			if receipt, err := h.store.MovieUploadReceipt(r.Context(), "", taskID, h.importUploads.currentTime()); err == nil {
				task, ok = receipt.Task, true
			}
		} else if strings.HasPrefix(taskID, "scan.") && strings.Contains(taskID, "-import.") {
			if persisted, err := h.store.ScanTask(r.Context(), taskID); err == nil {
				task, ok = persisted, true
			}
		}
	}
	if !ok {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) handleGetRecentTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	limit := 30
	if q := strings.TrimSpace(r.URL.Query().Get("limit")); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	tasks := h.tasks.ListRecentFinished(limit)
	writeJSON(w, http.StatusOK, contracts.RecentTasksDTO{Tasks: tasks})
}

func (h *Handler) reloadLibraryWatchIfAny(ctx context.Context) {
	if h.libraryWatchReloader == nil {
		return
	}
	if err := h.libraryWatchReloader.ReloadLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("library watch reload failed", zap.Error(err))
	}
}

func (h *Handler) reloadComicLibraryWatchIfAny(ctx context.Context) {
	if h.comicLibraryWatchReloader == nil {
		return
	}
	if err := h.comicLibraryWatchReloader.ReloadComicLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("comic library watch reload failed", zap.Error(err))
	}
}

func (h *Handler) reloadPhotoLibraryWatchIfAny(ctx context.Context) {
	if h.photoLibraryWatchReloader == nil {
		return
	}
	if err := h.photoLibraryWatchReloader.ReloadPhotoLibraryWatches(ctx); err != nil && h.logger != nil {
		h.logger.Warn("photo library watch reload failed", zap.Error(err))
	}
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// ListenAndServe starts an HTTP server on addr and gracefully shuts down when ctx is cancelled.
func ListenAndServe(ctx context.Context, addr string, handler http.Handler, logger *zap.Logger) error {
	return ListenAndServeWithReady(ctx, addr, handler, logger, nil)
}

// ListenAndServeWithReady starts an HTTP server, calls onReady after the TCP
// listener is bound, and gracefully shuts down when ctx is cancelled.
func ListenAndServeWithReady(ctx context.Context, addr string, handler http.Handler, logger *zap.Logger, onReady func(addr string)) error {
	srv := newHTTPServer(addr, handler)
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	boundAddr := listener.Addr().String()

	go func() {
		<-ctx.Done()
		if logger != nil {
			logger.Info("HTTP server shutdown initiated")
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil && logger != nil {
			logger.Warn("HTTP server shutdown error", zap.Error(err))
		} else if logger != nil {
			logger.Info("HTTP server stopped")
		}
	}()

	if logger != nil {
		logger.Info("HTTP server listening", zap.String("addr", boundAddr), zap.String("configuredAddr", addr))
	}
	if onReady != nil {
		onReady(boundAddr)
	}
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeAppError(w http.ResponseWriter, status int, code string, message string) {
	writeAppErrorWithDetails(w, status, code, message, nil)
}

func writeAppErrorWithDetails(w http.ResponseWriter, status int, code string, message string, details map[string]any) {
	if recorder, ok := w.(*statusRecorder); ok {
		recorder.errorCode = code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.AppError{
		Code:      code,
		Message:   message,
		Retryable: status >= 500,
		Details:   details,
	})
}

func (h *Handler) handlePingProvider(w http.ResponseWriter, r *http.Request) {
	var req contracts.PingProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.Warn("invalid ping provider request body", zap.Error(err))
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Invalid request body")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Provider name is required")
		return
	}

	// Verify provider exists
	found := false
	for _, p := range h.providerHealthChecker.ListProviders() {
		if strings.EqualFold(p, name) {
			found = true
			name = p // Use the canonical name from the list
			break
		}
	}
	if !found {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeProviderNotFound, "Provider not found: "+name)
		return
	}

	status, latencyMs, err := h.providerHealthChecker.CheckProviderHealth(r.Context(), name)
	if err != nil {
		h.logger.Warn("provider health check failed", zap.String("provider", name), zap.Error(err))
	}

	dto := contracts.ProviderHealthDTO{
		Name:      name,
		Status:    contracts.ProviderHealthStatus(status),
		LatencyMs: latencyMs,
	}
	if err != nil {
		dto.Message = err.Error()
		dto.ErrorCategory = classifyProviderHealthError(err)
	}
	h.enrichProviderHealthRuntime(&dto)

	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handlePingAllProviders(w http.ResponseWriter, r *http.Request) {
	providers := h.providerHealthChecker.ListProviders()
	results := make([]contracts.ProviderHealthDTO, 0, len(providers))

	okCount := 0
	failCount := 0

	for _, name := range providers {
		status, latencyMs, err := h.providerHealthChecker.CheckProviderHealth(r.Context(), name)
		dto := contracts.ProviderHealthDTO{
			Name:      name,
			Status:    contracts.ProviderHealthStatus(status),
			LatencyMs: latencyMs,
		}
		if err != nil {
			dto.Message = err.Error()
			dto.ErrorCategory = classifyProviderHealthError(err)
			failCount++
		} else if status == "ok" {
			okCount++
		}
		h.enrichProviderHealthRuntime(&dto)
		results = append(results, dto)
	}

	writeJSON(w, http.StatusOK, contracts.PingAllProvidersResponse{
		Providers: results,
		Total:     len(providers),
		OK:        okCount,
		Fail:      failCount,
	})
}

func (h *Handler) enrichProviderHealthRuntime(dto *contracts.ProviderHealthDTO) {
	if dto == nil {
		return
	}
	checker, ok := h.providerHealthChecker.(*metatube.Service)
	if !ok {
		return
	}
	snap := checker.ProviderRuntimeHealth(dto.Name)
	if dto.ErrorCategory == "" {
		dto.ErrorCategory = snap.ErrorCategory
	}
	dto.CooldownUntil = snap.CooldownUntil
	dto.ConsecutiveFailures = snap.ConsecutiveFailures
	dto.AvgLatencyMs = snap.AvgLatencyMs
}

func classifyProviderHealthError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "lookup "):
		return "dns_failure"
	case strings.Contains(msg, "timeout"):
		return "connect_timeout"
	case strings.Contains(msg, "tls"):
		return "tls_failure"
	case strings.Contains(msg, "restricted"), strings.Contains(msg, "geo"), strings.Contains(msg, "region"):
		return "region_restricted"
	case strings.Contains(msg, "forbidden"), strings.Contains(msg, "referer"), strings.Contains(msg, "hotlink"):
		return "hotlink_denied"
	case strings.Contains(msg, "no results"):
		return "provider_empty_result"
	default:
		return "provider_invalid_content"
	}
}

func (h *Handler) handleProxyPingJavbus(w http.ResponseWriter, r *http.Request) {
	h.handleProxyPingURL(w, r, "https://www.javbus.com/")
}

func (h *Handler) handleProxyPingGoogle(w http.ResponseWriter, r *http.Request) {
	h.handleProxyPingURL(w, r, "https://www.google.com/")
}

// handleProxyPingURL GETs targetURL using optional body.proxy or persisted proxy (same contract as ping-javbus).
func (h *Handler) handleProxyPingURL(w http.ResponseWriter, r *http.Request, targetURL string) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "Method not allowed")
		return
	}

	var req contracts.ProxyJavBusPingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		h.logger.Warn("invalid proxy outbound ping body", zap.Error(err))
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Invalid request body")
		return
	}

	var cfg config.ProxyConfig
	if req.Proxy != nil {
		cfg = config.ProxyConfig{
			Mode:     req.Proxy.Mode,
			Enabled:  req.Proxy.Enabled,
			URL:      strings.TrimSpace(req.Proxy.URL),
			Username: strings.TrimSpace(req.Proxy.Username),
			Password: req.Proxy.Password,
		}
	} else {
		if h.proxyCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "proxy settings not available")
			return
		}
		cfg = h.proxyCtl.Proxy()
	}

	normalized, err := config.NormalizeProxy(cfg)
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}

	// 与设置页「测试 JavBus / Google 连通」一致：超过 5s 即视为超时失败
	const proxyOutboundPingTimeout = 5 * time.Second
	client, err := proxyenv.NewHTTPClientForProxy(normalized, proxyOutboundPingTimeout)
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
			OK:      false,
			Message: err.Error(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), proxyOutboundPingTimeout)
	defer cancel()

	start := time.Now()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{OK: false, Message: err.Error()})
		return
	}
	httpReq.Header.Set("User-Agent", browserheaders.UserAgentChrome120)
	httpReq.Header.Set("Accept", browserheaders.AcceptLikeChrome)

	resp, err := client.Do(httpReq)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
			OK:        false,
			LatencyMs: latencyMs,
			Message:   err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 64*1024)

	ok := resp.StatusCode < 500
	msg := ""
	if !ok {
		msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
		OK:         ok,
		LatencyMs:  latencyMs,
		HTTPStatus: resp.StatusCode,
		Message:    msg,
	})
}
