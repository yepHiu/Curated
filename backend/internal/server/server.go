// Package server provides HTTP handlers and routing for the Curated REST API.
package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/clienttracker"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/movieimages"
	"curated-backend/internal/storage"
	"curated-backend/internal/subtitles"
	"curated-backend/internal/tasks"
	"curated-backend/internal/version"
)

type Handler struct {
	fileUse                        movieFileUse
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
	scrapeQueue                    func() contracts.ScrapeQueueDTO
	importScanner                  ImportScanner
	scanStarter                    ScanStarter
	directoryRepairer              DirectoryRepairer
	movieTransfer                  MovieTransferService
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
	comicLibraryPathStorageStatus  ComicLibraryPathStorageStatusProvider
	photoLibraryPathStorageStatus  PhotoLibraryPathStorageStatusProvider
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
	movieFileMetadataEnricher      MovieFileMetadataEnricher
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
	ScrapeQueue                      func() contracts.ScrapeQueueDTO
	ImportScanner                    ImportScanner
	ScanStarter                      ScanStarter
	DirectoryRepairer                     DirectoryRepairer
	MovieTransfer                         MovieTransferService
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
	LibraryPathStorageStatusProvider      LibraryPathStorageStatusProvider
	ComicLibraryPathStorageStatusProvider ComicLibraryPathStorageStatusProvider
	PhotoLibraryPathStorageStatusProvider PhotoLibraryPathStorageStatusProvider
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
	MovieFileMetadataEnricher        MovieFileMetadataEnricher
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
	comicStorageStatus := deps.ComicLibraryPathStorageStatusProvider
	if comicStorageStatus == nil {
		if p, ok := deps.LibraryPathStorageStatusProvider.(ComicLibraryPathStorageStatusProvider); ok {
			comicStorageStatus = p
		}
	}
	photoStorageStatus := deps.PhotoLibraryPathStorageStatusProvider
	if photoStorageStatus == nil {
		if p, ok := deps.LibraryPathStorageStatusProvider.(PhotoLibraryPathStorageStatusProvider); ok {
			photoStorageStatus = p
		}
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
		scrapeQueue:                    deps.ScrapeQueue,
		importScanner:                  deps.ImportScanner,
		scanStarter:                    deps.ScanStarter,
		directoryRepairer:              deps.DirectoryRepairer,
		movieTransfer:                  deps.MovieTransfer,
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
		comicLibraryPathStorageStatus:  comicStorageStatus,
		photoLibraryPathStorageStatus:  photoStorageStatus,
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
		movieFileMetadataEnricher:      deps.MovieFileMetadataEnricher,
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
	mux.HandleFunc("GET /api/ai/book-organizations", h.handleBookOrganizationList)
	mux.HandleFunc("GET /api/ai/book-organizations/stats", h.handleBookOrganizationStats)
	mux.HandleFunc("GET /api/ai/book-organizations/issues", h.handleBookOrganizationIssues)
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
	mux.HandleFunc("GET /api/library/actors/tags", h.handleActorTagOptions)
	mux.HandleFunc("GET /api/library/actors/curation", h.handleCurationHistory)
	mux.HandleFunc("PATCH /api/library/actors/curation", h.handleCurationEdit)
	mux.HandleFunc("POST /api/library/photos/link-models", localServerManagement(h.handlePhotoLinkBatch))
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
	mux.HandleFunc("PUT /api/library/movies/{movieId}/files/{fileId}/ltx", h.handleMovieFileLTX)
	mux.HandleFunc("GET /api/library/trashed-movie-files", h.handleFileBin)
	mux.HandleFunc("DELETE /api/library/movies/{movieId}/files/{fileId}", h.handleFileChange)
	mux.HandleFunc("POST /api/library/movies/{movieId}/files/{fileId}/restore", h.handleFileChange)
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
	mux.HandleFunc("POST /api/library/paths/{id}/directory-repair", localLibraryPathManagement(h.handleDirectoryRepair))
	mux.HandleFunc("POST /api/library/transfers", localLibraryPathManagement(h.handleMovieTransfer))
	mux.HandleFunc("GET /api/library/paths/storage-status", h.handleGetLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/paths/storage-status/check", h.handleCheckLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/paths/{id}/reveal", localLibraryPathManagement(h.handleRevealLibraryPathInFileManager))
	mux.HandleFunc("POST /api/library/paths/{id}/storage-binding/rebind", localLibraryPathManagement(h.handleRebindLibraryPathStorage))
	mux.HandleFunc("PATCH /api/library/paths/{id}", localLibraryPathManagement(h.handlePatchLibraryPath))
	mux.HandleFunc("DELETE /api/library/paths/{id}", localLibraryPathManagement(h.handleDeleteLibraryPath))
	mux.HandleFunc("POST /api/scans", h.handleStartScan)
	mux.HandleFunc("GET /api/library/comics/paths", h.handleListComicLibraryPaths)
	mux.HandleFunc("GET /api/library/comics/paths/storage-status", h.handleGetComicLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/comics/paths/storage-status/check", h.handleCheckComicLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/comics/paths", localLibraryPathManagement(h.handleAddComicLibraryPath))
	mux.HandleFunc("PATCH /api/library/comics/paths/{id}", localLibraryPathManagement(h.handlePatchComicLibraryPath))
	mux.HandleFunc("DELETE /api/library/comics/paths/{id}", localLibraryPathManagement(h.handleDeleteComicLibraryPath))
	mux.HandleFunc("GET /api/library/photos/paths", h.handleListPhotoLibraryPaths)
	mux.HandleFunc("GET /api/library/photos/paths/storage-status", h.handleGetPhotoLibraryPathStorageStatus)
	mux.HandleFunc("POST /api/library/photos/paths/storage-status/check", h.handleCheckPhotoLibraryPathStorageStatus)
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
	mux.HandleFunc("POST /api/ai/provider/models", localServerManagement(h.handleAIModels))
	mux.HandleFunc("POST /api/ai/provider/test", localServerManagement(h.handleAIProviderTest))
	mux.HandleFunc("POST /api/ai/actions/{name}", h.handleAIAction)
	mux.HandleFunc("POST /api/ai/confirm", h.handleAIConfirm)
	mux.HandleFunc("GET /api/ai/settings", h.handleAIGovernance)
	mux.HandleFunc("PATCH /api/ai/settings", localServerManagement(h.handleAIGovernance))
	mux.HandleFunc("GET /api/ai/usage", localServerManagement(h.handleAIReport))
	mux.HandleFunc("GET /api/ai/audit", localServerManagement(h.handleAIAudit))
	mux.HandleFunc("POST /api/ai/cleanup", localServerManagement(h.handleAICleanup))
	mux.HandleFunc("GET /api/agent-selections", h.handleAgentSelections)
	mux.HandleFunc("POST /api/agent-selections", h.handleAgentSelections)
	mux.HandleFunc("GET /api/agent-selections/{code}", h.handleAgentSelections)
	mux.HandleFunc("DELETE /api/agent-selections/{code}", h.handleAgentSelections)
	mux.HandleFunc("GET /api/ai/mcp/settings", h.handleMCPSettings)
	mux.HandleFunc("PATCH /api/ai/mcp/settings", localServerManagement(h.handleMCPSettings))
	mux.HandleFunc("POST /api/ai/mcp/token/rotate", localServerManagement(h.handleMCPRotateToken))
	mux.HandleFunc("DELETE /api/ai/mcp/token", localServerManagement(h.handleMCPRevokeToken))
	mux.HandleFunc("GET /api/ai/mcp/snapshots", h.handleMCPListSnapshots)
	mux.HandleFunc("GET /api/ai/mcp/snapshots/{batchId}", h.handleMCPGetSnapshotDetail)
	mux.HandleFunc("POST /api/ai/mcp/snapshots/{batchId}/revert", localServerManagement(h.handleMCPRevertSnapshotBatch))
	mux.HandleFunc("POST /api/ai/mcp/snapshots/entries/{entryId}/revert", localServerManagement(h.handleMCPRevertSnapshotEntry))
	mux.HandleFunc("/api/mcp", h.handleMCPProtocol)

	return WithAccessLog(h.logger, withClientTracking(h.withRequestSecurity(clearLegacyAuthCookie(withMovieFileSelection(mux))), h.clientTracker))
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
