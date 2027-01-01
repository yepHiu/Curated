// Package app is the application container that wires services together, manages lifecycle, and provides runtime controls.
package app

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/assets"
	"curated-backend/internal/comicwatch"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/devmetrics"
	"curated-backend/internal/library"
	"curated-backend/internal/librarywatch"
	"curated-backend/internal/photowatch"
	"curated-backend/internal/playback"
	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scanner"
	"curated-backend/internal/scraper"
	"curated-backend/internal/scraper/metatube"
	"curated-backend/internal/server"
	"curated-backend/internal/storage"
	"curated-backend/internal/storagehealth"
	"curated-backend/internal/subtitles"
	"curated-backend/internal/tasks"
	"curated-backend/internal/webui"
)

// App is the application container that wires all services, manages settings, and runs background loops.
type App struct {
	desktopServices
	cfg           config.Config
	logger        *zap.Logger
	store         *storage.SQLiteStore
	library       *library.Service
	scanner       *scanner.Service
	scraper       scraper.Service
	assets        *assets.Service
	tasks         *tasks.Manager
	streams       *playback.Manager
	devCPUSampler devmetrics.CPUSampler
	storageHealth *storagehealth.Checker

	// proxyMu guards the persisted proxy configuration exposed to settings and AI clients.
	proxyMu sync.RWMutex

	// organizeLibrary is toggled via Settings UI / PATCH and persisted to library-config.cfg.
	organizeLibrary bool
	organizeMu      sync.RWMutex
	// autoLibraryWatch gates fsnotify-driven scan enqueue; persisted to library-config.cfg.
	autoLibraryWatch   bool
	autoLibraryWatchMu sync.RWMutex
	// autoActorProfileScrape gates missing actor profile scrape enqueue; persisted to library-config.cfg.
	autoActorProfileScrape   bool
	autoActorProfileScrapeMu sync.RWMutex
	// autoDownloadUpdates allows startup update checks to auto-download and verify installers; persisted to library-config.cfg.
	autoDownloadUpdates   bool
	autoDownloadUpdatesMu sync.RWMutex
	// launchAtLogin persists whether Curated should register Windows login autostart via the current-user Run key.
	launchAtLogin   bool
	launchAtLoginMu sync.RWMutex
	// browserPluginEnabled controls plugin integration without a restart.
	browserPluginEnabled bool
	browserPluginMu      sync.RWMutex
	// lanEnabled changes the HTTP bind after the next process start.
	discoveryEnabled bool
	lanEnabled       bool
	lanEnabledMu     sync.RWMutex
	// curatedFrameExportFormat controls curated-frame export output format via Settings.
	curatedFrameExportFormat   string
	curatedFrameExportFormatMu sync.RWMutex
	// curatedFrameExportMode controls the default curated-frame export action.
	curatedFrameExportMode   string
	curatedFrameExportModeMu sync.RWMutex
	// defaultImportLibraryPathID controls where top-bar movie imports are copied.
	defaultImportLibraryPathID   string
	defaultImportLibraryPathIDMu sync.RWMutex
	// backupDirectory is the remembered destination for timestamped backup packages.
	backupDirectory   string
	backupDirectoryMu sync.RWMutex
	// comicLibraryEnabled gates the optional, independent comic library domain.
	comicLibraryEnabled   bool
	comicLibraryEnabledMu sync.RWMutex
	// autoComicLibraryWatch gates fsnotify-driven comic scan enqueue; persisted to library-config.cfg.
	autoComicLibraryWatch   bool
	autoComicLibraryWatchMu sync.RWMutex
	// defaultComicImportLibraryPathID controls where top-bar comic imports are copied.
	defaultComicImportLibraryPathID   string
	defaultComicImportLibraryPathIDMu sync.RWMutex
	// comicSettingsMu protects cfg.ComicReader and cfg.ComicCache.
	comicSettingsMu sync.RWMutex
	// photoLibraryEnabled gates the optional, independent photo book library domain.
	photoLibraryEnabled   bool
	photoLibraryEnabledMu sync.RWMutex
	// autoPhotoLibraryWatch gates future fsnotify-driven photo scan enqueue; persisted to library-config.cfg.
	autoPhotoLibraryWatch   bool
	autoPhotoLibraryWatchMu sync.RWMutex
	// defaultPhotoImportLibraryPathID controls where top-bar photo imports are copied.
	defaultPhotoImportLibraryPathID   string
	defaultPhotoImportLibraryPathIDMu sync.RWMutex
	// photoSettingsMu protects cfg.PhotoViewer and cfg.PhotoCache.
	photoSettingsMu sync.RWMutex
	// autoActorProfileScrapePending dedupes auto-enqueued actor scrapes while they are in flight.
	autoActorProfileScrapePending   map[string]struct{}
	autoActorProfileScrapeAttempted map[string]time.Time
	autoActorProfileScrapePendingMu sync.Mutex
	autoActorProfileSweepMu         sync.Mutex
	// playerSettingsMu protects cfg.Player and live playback-runtime updates.
	playerSettingsMu sync.RWMutex
	// aiProviderMu protects cfg.AIProvider (library-config.cfg) for the experimental agent.
	aiProviderMu sync.RWMutex
	subtitles    *subtitles.Service
	aiRT         aiRuntime
	tagRT        tagOrganizationRuntime
	// metadataMovieMu protects cfg.MetadataMovieProvider/ProviderChain (library-config.cfg) during concurrent scrapes.
	metadataMovieMu            sync.RWMutex
	metadataMovieProviderChain []string // ordered list of providers to try in sequence
	librarySettingsPath        string   // JSON file under config/ (organizeLibrary, future keys)

	selectionCancel  context.CancelFunc
	wishlistCancel   context.CancelFunc
	wishlistDone     chan struct{}
	appCtx           context.Context
	writeMu          sync.Mutex
	scanning         atomic.Bool
	transfers        transferRuntime
	importQueue      importScanQueue
	importWatch      importWatch
	httpHandlerOnce  sync.Once
	httpHandler      http.Handler
	waitMovieCommits func()
	stopMigrations   func()

	// scrapeSem limits concurrent scrape.movie / scrape.actor pipelines (network + DB).
	scrapeSem      chan struct{}
	scrapeActivity scrapeActivity
	scrapeWg       sync.WaitGroup
	// scrapeMovieInflight dedupes in-flight movie scrapes by movieId -> taskId.
	scrapeMovieMu       sync.Mutex
	scrapeMovieInflight map[string]string
	fileMetaProbeFailed sync.Map

	watchScanMu           sync.Mutex
	watchScanPending      map[string]struct{}
	watchScanDrainMu      sync.Mutex
	comicScanning         atomic.Bool
	comicWatchScanMu      sync.Mutex
	comicWatchScanPending map[string]struct{}
	comicWatchScanDrainMu sync.Mutex
	photoScanning         atomic.Bool
	photoWatchScanMu      sync.Mutex
	photoWatchScanPending map[string]struct{}
	photoWatchScanDrainMu sync.Mutex
	libWatchMu            sync.Mutex
	libWatch              *librarywatch.Watcher
	watchLoopCancel       context.CancelFunc
	watchLoopSession      uint64 // bumped on each Start/Stop; goroutine clears cancel only if still current
	comicWatchMu          sync.Mutex
	comicWatch            *comicwatch.Watcher
	comicWatchLoopCancel  context.CancelFunc
	comicWatchLoopSession uint64
	photoWatchMu          sync.Mutex
	photoWatch            *photowatch.Watcher
	photoWatchLoopCancel  context.CancelFunc
	photoWatchLoopSession uint64
}

// New 构造并返回可运行的后端 App（依赖注入入口），由 cmd/curated 在加载配置、合并 library-config.cfg、
// 打开数据库并完成迁移后调用。
//
// 参数说明：
//   - ctx：应用生命周期 context，用于取消与超时，存入 App.appCtx。
//   - cfg：已合并主配置与库设置文件的 config.Config（含 OrganizeLibrary、CacheDir、各类超时等）。
//   - logger / store：日志与 SQLite 存储。
//   - librarySettingsPath：持久化库行为开关的 JSON 文件路径（如 config/library-config.cfg），
//     供 SetOrganizeLibrary 原子写回；可为空字符串但此时 PATCH 整理库开关会失败。
//
// 若 Metatube 刮削服务初始化失败，返回 (nil, err)。
func New(ctx context.Context, cfg config.Config, logger *zap.Logger, store *storage.SQLiteStore, librarySettingsPath string) (*App, error) {
	normalizedProxy, err := config.NormalizeProxy(cfg.Proxy)
	if err != nil {
		return nil, err
	}
	cfg.Proxy = normalizedProxy
	proxyenv.Sync(cfg.Proxy, logger)
	if err := proxyenv.StartLegacyBridge(); err != nil {
		return nil, err
	}

	scraperService, err := metatube.NewService(logger, time.Duration(cfg.Scraper.RequestTimeoutSeconds)*time.Second)
	if err != nil {
		return nil, err
	}

	scrapeConc := cfg.Scraper.MaxConcurrent
	if scrapeConc <= 0 {
		scrapeConc = 4
	}

	app := &App{
		cfg:     cfg,
		logger:  logger,
		store:   store,
		library: library.NewService(),
		scanner: scanner.NewService(logger),
		scraper: scraperService,
		assets: assets.NewService(
			logger,
			cfg.CacheDir,
			time.Duration(cfg.Assets.RequestTimeoutSeconds)*time.Second,
			cfg.Assets.MaxConcurrentDownloads,
			cfg.Assets.MaxResponseBodyMB,
		),
		tasks: tasks.NewManagerWithLogger(logger),
		streams: playback.New(playback.Config{
			Enabled:         cfg.Player.StreamPushEnabled,
			HardwareDecode:  cfg.Player.HardwareDecode,
			HardwareEncoder: cfg.Player.HardwareEncoder,
			FFmpegCommand:   cfg.Player.FFmpegCommand,
			SessionRoot:     cfg.Player.StreamSessionRoot,
		}),
		devCPUSampler:                   devmetrics.NewCPUSampler(),
		storageHealth:                   storagehealth.NewChecker(storagehealth.NewDefaultProbe(), store),
		organizeLibrary:                 cfg.OrganizeLibrary,
		autoLibraryWatch:                cfg.AutoLibraryWatch,
		autoActorProfileScrape:          cfg.AutoActorProfileScrape,
		autoDownloadUpdates:             cfg.AutoDownloadUpdates,
		launchAtLogin:                   cfg.LaunchAtLogin,
		lanEnabled:                      cfg.LANEnabled,
		discoveryEnabled:                cfg.DiscoveryOn(),
		browserPluginEnabled:            cfg.BrowserPluginEnabled,
		curatedFrameExportFormat:        config.NormalizeCuratedFrameExportFormat(cfg.CuratedFrameExportFormat),
		curatedFrameExportMode:          config.NormalizeCuratedFrameExportMode(cfg.CuratedFrameExportMode),
		defaultImportLibraryPathID:      strings.TrimSpace(cfg.DefaultImportLibraryPathID),
		backupDirectory:                 strings.TrimSpace(cfg.BackupDirectory),
		autoActorProfileScrapePending:   make(map[string]struct{}),
		autoActorProfileScrapeAttempted: make(map[string]time.Time),
		scrapeMovieInflight:             make(map[string]string),
		comicLibraryEnabled:             cfg.ComicLibraryEnabled,
		autoComicLibraryWatch:           cfg.AutoComicLibraryWatch,
		defaultComicImportLibraryPathID: strings.TrimSpace(cfg.DefaultComicImportLibraryPathID),
		photoLibraryEnabled:             cfg.PhotoLibraryEnabled,
		autoPhotoLibraryWatch:           cfg.AutoPhotoLibraryWatch,
		defaultPhotoImportLibraryPathID: strings.TrimSpace(cfg.DefaultPhotoImportLibraryPathID),
		metadataMovieProviderChain:      cfg.MetadataMovieProviderChain,
		librarySettingsPath:             strings.TrimSpace(librarySettingsPath),
		appCtx:                          ctx,
		scrapeSem:                       make(chan struct{}, scrapeConc),
		watchScanPending:                make(map[string]struct{}),
		comicWatchScanPending:           make(map[string]struct{}),
		photoWatchScanPending:           make(map[string]struct{}),
	}
	app.initDesktopServices()

	app.startSubtitles()
	app.startWishlistWorker()
	cleanupCtx, cancel := context.WithCancel(ctx)
	app.selectionCancel = cancel
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := store.CleanSelections(cleanupCtx, time.Now()); err != nil && cleanupCtx.Err() == nil {
				logger.Warn("agent selections cleanup failed", zap.Error(err))
			}
			select {
			case <-cleanupCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	app.restoreImportScans()
	// 无待恢复任务时不创建常驻整理 goroutine；首次显式请求再启动。
	if jobs, err := store.ListTagOrganizations(ctx, true); err == nil && len(jobs) > 0 {
		app.startTagOrganizationWorker()
	}
	return app, nil
}

// Close drains in-flight scrape goroutines and stops library watch loops.
func (a *App) Close() {
	if a == nil {
		return
	}
	a.transfers.shutdown()
	// Queued manifests survive shutdown. Finish current publications and scans
	// before shutting down the services and database they use.
	a.importQueue.mu.Lock()
	a.importQueue.stopped = true
	a.importQueue.mu.Unlock()
	if a.stopMigrations != nil {
		a.stopMigrations()
	}
	if a.waitMovieCommits != nil {
		a.waitMovieCommits()
	}
	a.importQueue.workers.Wait()
	if a.subtitles != nil {
		a.subtitles.Close()
	}
	if a.tagRT.cancel != nil {
		a.tagRT.cancel()
		<-a.tagRT.done
	}
	if a.selectionCancel != nil {
		a.selectionCancel()
	}
	if a.wishlistCancel != nil {
		a.wishlistCancel()
		<-a.wishlistDone
	}
	a.StopLibraryWatchLoop()
	a.StopComicLibraryWatchLoop()
	a.StopPhotoLibraryWatchLoop()
	if a.streams != nil {
		a.streams.Close()
	}
	// Drain in-flight scrape goroutines so they don't access the closed store.
	done := make(chan struct{})
	go func() {
		a.scrapeWg.Wait()
		close(done)
	}()
	const scrapeDrainTimeout = 10 * time.Second
	select {
	case <-done:
	case <-time.After(scrapeDrainTimeout):
		a.logger.Warn("timed out waiting for scrape goroutines to finish",
			zap.Duration("timeout", scrapeDrainTimeout))
	}
}

// HTTPHandler builds the HTTP request multiplexer for the web API server.
func (a *App) HTTPHandler() http.Handler {
	a.httpHandlerOnce.Do(func() {
		apiHandler := server.NewHandler(server.Deps{
			RuntimeContext:                   a.appCtx,
			Subtitles:                        a.subtitles,
			SubtitleSettingsCtl:              a,
			Cfg:                              a.cfg,
			Logger:                           a.logger,
			Store:                            a.store,
			Tasks:                            a.tasks,
			ScrapeQueue:                      a.scrapeQueueSnapshot,
			ScanStarter:                      a,
			DirectoryRepairer:                     a,
			MovieTransfer:                         a,
			ImportScanner:                    a,
			OrganizeLibraryCtl:               a,
			AutoLibraryWatchCtl:              a,
			AutoActorProfileScrapeCtl:        a,
			AutoDownloadUpdatesCtl:           a,
			LaunchAtLoginCtl:                 a,
			LANAccessCtl:                     a,
			DiscoveryCtl:                     a,
			BrowserPluginCtl:                 a,
			CuratedFrameExportFormatCtl:      a,
			CuratedFrameExportModeCtl:        a,
			DefaultImportLibraryPathCtl:      a,
			BackupDirectoryCtl:               a,
			MetadataScrapeCtl:                a,
			ProviderHealthChecker:            a.scraper,
			ProxyCtl:                         a,
			BackendLogCtl:                    a,
			PlayerSettingsCtl:                a,
			AISettingsCtl:                    a,
			AIActionProvider:                 a,
			AIGovernance:                     a,
			BookOrganization:                 a,
			MCP:                              a,
			MovieMetadataRefresher:           a,
			ActorProfileRefresher:            a,
			LibraryWatchReloader:             a,
			DevPerformanceProvider:           a,
			PlaybackResolver:                 a,
			MovieFileMetadataEnricher:        a,
			NativePlaybackLauncher:           a.nativeLauncher(),
			TopicOrganization:                a,
			HomepageRecommendations:          a,
			HomepageRecommendationFeedback:   a,
			ActorMergeProvider:               a,
			PersonalInsightsProvider:         a,
			AppUpdateProvider:                a.updateProvider(),
			BackupProvider:                   a,
			LibraryPathStorageStatusProvider:      a,
			ComicLibraryPathStorageStatusProvider: a,
			PhotoLibraryPathStorageStatusProvider: a,
			ComicScanStarter:                 a,
			PhotoScanStarter:                 a,
			ComicSettingsCtl:                 a,
			PhotoSettingsCtl:                 a,
			ComicLibraryWatchReloader:        a,
			PhotoLibraryWatchReloader:        a,
		})
		a.stopMigrations = apiHandler.StopMigrations
		a.waitMovieCommits = apiHandler.WaitForMovieCommits
		a.httpHandler = webui.WrapHandler(apiHandler.Routes())
	})
	return a.httpHandler
}

// GetDevPerformanceSummary samples CPU usage for the dev-only performance monitor bar.
func (a *App) GetDevPerformanceSummary(ctx context.Context) contracts.DevPerformanceSummaryDTO {
	if a == nil || a.devCPUSampler == nil {
		return contracts.DevPerformanceSummaryDTO{Supported: false}
	}
	snapshot := a.devCPUSampler.Snapshot(ctx)
	return contracts.DevPerformanceSummaryDTO{
		Supported:         snapshot.Supported,
		SampledAt:         snapshot.SampledAt,
		SystemCPUPercent:  snapshot.SystemCPUPercent,
		BackendCPUPercent: snapshot.BackendCPUPercent,
	}
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}
