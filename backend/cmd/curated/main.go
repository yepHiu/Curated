package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/app"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/desktop"
	"curated-backend/internal/discovery"
	"curated-backend/internal/launchprofile"
	"curated-backend/internal/logging"
	"curated-backend/internal/maintenance"
	"curated-backend/internal/processlock"
	"curated-backend/internal/server"
	"curated-backend/internal/serveridentity"
	"curated-backend/internal/shellopen"
	"curated-backend/internal/storage"
	"curated-backend/internal/version"
)

type trayModeOptions struct {
	silentInitialBrowser bool
}

var (
	protocolOutput          = os.Stdout
	acquireSingleInstanceFn = desktop.AcquireSingleInstance
	runHTTPFn               = runHTTP
	waitForServerOrExitFn   = waitForServerOrExit
	runTrayFn               = desktop.RunTray
	openURLFn               = shellopen.OpenURL
)

type bootstrap struct {
	cfg        config.Config
	logger     *zap.Logger
	store      *storage.SQLiteStore
	dataLock   *processlock.Lock
	backendApp *app.App
	cleanup    func()
}

func main() {
	defaultMode := "http"
	if runtime.GOOS == "windows" && version.Channel == "release" {
		defaultMode = "tray"
	}

	configPath := flag.String("config", "", "Path to backend config file")
	mode := flag.String("mode", defaultMode, "Run mode: http, stdio, both, or tray")
	autostart := flag.Bool("autostart", false, "Internal flag for silent login autostart")
	maintenanceAction := flag.String("maintenance", "", "Maintenance action: backup-create, backup-verify, backup-preflight, backup-restore, path-migrate-plan, or path-migrate-apply")
	backupPath := flag.String("backup-path", "", "Path to a .curated-backup package for maintenance actions")
	confirmRestore := flag.Bool("confirm-restore", false, "Required confirmation for the destructive backup-restore action")
	pathFrom := flag.String("path-from", "", "Absolute source path prefix for path migration")
	pathTo := flag.String("path-to", "", "Absolute target path prefix for path migration")
	allowMissingPaths := flag.Bool("allow-missing-paths", false, "Allow path migration when mapped targets are missing or cannot be checked on this OS")
	confirmPathMigration := flag.Bool("confirm-path-migration", false, "Required confirmation for path-migrate-apply")
	flag.Parse()
	// The SDK constructs its own loggers on os.Stdout. Reserve the original stream
	// for protocol records before starting any workers or initializing the engine.
	if *mode == "stdio" || *mode == "both" {
		os.Stdout = os.Stderr
	}

	if runtime.GOOS == "windows" && version.Channel == "release" && version.Distribution == "server" {
		profile, err := launchprofile.Resolve(launchprofile.Path(os.Getenv("LOCALAPPDATA")), *configPath, os.Getenv("CURATED_DATA_DIR"))
		if err != nil {
			exitWithInitError("failed to load migrated Server startup profile", err)
		}
		if profile != nil {
			if err := os.Setenv("CURATED_DATA_DIR", profile.DataRoot); err != nil {
				exitWithInitError("failed to select migrated data directory", err)
			}
			*configPath = profile.ConfigPath
			cfg, err := config.Load(*configPath)
			if err != nil {
				exitWithInitError("failed to load migrated configuration", err)
			}
			if cfg.DatabasePath != profile.DatabasePath {
				exitWithInitError("migrated database location changed", fmt.Errorf("use an explicit -config to select a different database"))
			}
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if strings.TrimSpace(*maintenanceAction) != "" {
		cfg, err := config.Load(*configPath)
		if err != nil {
			exitWithInitError("failed to load maintenance config", err)
		}
		// A broken settings file or unavailable log directory must not block recovery.
		logCfg := cfg
		if err := config.MergeLibrarySettingsFile(&logCfg, config.DefaultLibrarySettingsPath()); err != nil {
			logCfg = cfg
		}
		logger, logErr := logging.NewCLI(logCfg.LogLevel, logging.FileSink{
			LogDir: logCfg.LogDir, FilePrefix: logCfg.LogFilePrefix, MaxAgeDays: logCfg.LogMaxAgeDays,
		})
		if logErr != nil {
			fmt.Fprintln(os.Stderr, "Maintenance log unavailable, continuing with stderr")
			logger, _ = logging.NewCLI("info", logging.FileSink{})
		}
		runErr := maintenance.Run(ctx, maintenance.Options{
			Logger:               logger,
			Action:               *maintenanceAction,
			BackupPath:           *backupPath,
			DatabasePath:         cfg.DatabasePath,
			LibraryConfigPath:    config.DefaultLibrarySettingsPath(),
			AppVersion:           version.PackageVersion(),
			AppChannel:           version.Channel,
			ConfirmRestore:       *confirmRestore,
			PathFrom:             *pathFrom,
			PathTo:               *pathTo,
			AllowMissingPaths:    *allowMissingPaths,
			ConfirmPathMigration: *confirmPathMigration,
		}, protocolOutput)
		_ = logger.Sync()
		if runErr != nil {
			exitWithInitError("maintenance action failed", runErr)
		}
		return
	}

	boot, err := initialize(ctx, *configPath)
	if err != nil {
		exitWithInitError("failed to initialize backend", err)
	}
	defer boot.cleanup()

	switch *mode {
	case "http":
		if err := runHTTP(ctx, boot); err != nil {
			boot.logger.Fatal("HTTP server error", logging.Error(err))
		}
	case "stdio":
		startLibraryWatchesDelayed(ctx, boot, 2*time.Second)
		if err := boot.backendApp.Run(ctx, os.Stdin, protocolOutput); err != nil && !errors.Is(err, context.Canceled) {
			boot.logger.Fatal("backend exited with error", logging.Error(err))
		}
	case "both":
		go func() {
			if err := runHTTP(ctx, boot); err != nil && !errors.Is(err, context.Canceled) {
				boot.logger.Fatal("HTTP server error", logging.Error(err))
			}
		}()
		if err := boot.backendApp.Run(ctx, os.Stdin, protocolOutput); err != nil && !errors.Is(err, context.Canceled) {
			boot.logger.Fatal("backend exited with error", logging.Error(err))
		}
	case "tray":
		if err := runTrayMode(ctx, cancel, boot, trayModeOptions{silentInitialBrowser: *autostart}); err != nil && !errors.Is(err, context.Canceled) {
			desktop.ShowErrorDialog("Curated startup failed", err.Error())
			boot.logger.Fatal("tray mode error", logging.Error(err))
		}
	default:
		exitWithInitError("unknown mode", fmt.Errorf("%q (expected http, stdio, both, or tray)", *mode))
	}
}

func initialize(ctx context.Context, configPath string) (*bootstrap, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	librarySettingsPath := config.DefaultLibrarySettingsPath()
	if err := config.MergeLibrarySettingsFile(&cfg, librarySettingsPath); err != nil {
		return nil, fmt.Errorf("merge library settings file: %w", err)
	}
	cfg.HttpAddr = cfg.ResolveListenAddr()

	logger, err := logging.New(cfg.LogLevel, logging.FileSink{
		LogDir:     cfg.LogDir,
		FilePrefix: cfg.LogFilePrefix,
		MaxAgeDays: cfg.LogMaxAgeDays,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize logger: %w", err)
	}
	dataLock, err := processlock.Acquire(cfg.DatabasePath + ".runtime.lock")
	if err != nil {
		_ = logger.Sync()
		return nil, fmt.Errorf("acquire database runtime lock: %w", err)
	}

	if err := storage.CheckStartupSource(cfg.DatabasePath); err != nil {
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("check database source: %w", err)
	}

	cfg.ServerID, err = serveridentity.Existing(cfg.DatabasePath)
	if err != nil {
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("validate server identity: %w", err)
	}
	startupFields := []zap.Field{
		zap.String("version", version.ProductVersion()),
		zap.String("buildStamp", version.Stamp()),
		zap.String("channel", version.Channel),
		zap.String("httpAddr", cfg.HttpAddr),
		zap.Bool("lanEnabled", cfg.LANEnabled),
		zap.String("databasePath", cfg.DatabasePath),
		zap.Int("libraryPathsConfigured", len(cfg.LibraryPaths)),
		zap.Bool("libraryWatchEnabled", cfg.LibraryWatchOn()),
		zap.Int("autoScanIntervalSeconds", cfg.AutoScanIntervalSeconds),
	}
	if strings.TrimSpace(cfg.LogDir) != "" {
		startupFields = append(startupFields, zap.String("logDir", cfg.LogDir))
	}
	startupFields = append(startupFields, zap.String("proxyMode", cfg.Proxy.EffectiveMode()))
	if cfg.Proxy.EffectiveMode() == config.ProxyModeManual && strings.TrimSpace(cfg.Proxy.URL) != "" {
		if u, perr := url.Parse(strings.TrimSpace(cfg.Proxy.URL)); perr == nil {
			startupFields = append(startupFields, zap.String("proxyURL", u.Redacted()))
		} else {
			startupFields = append(startupFields, zap.Bool("proxyEnabled", true))
		}
	} else {
		startupFields = append(startupFields, zap.Bool("proxyEnabled", cfg.Proxy.EffectiveMode() != config.ProxyModeDirect))
	}
	logger.Info("Curated backend starting", startupFields...)

	store, err := storage.NewSQLiteStoreWithLogger(cfg.DatabasePath, logger)
	if err != nil {
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	if err := store.MigrateWithRecovery(ctx, storage.RecoveryFiles{Config: configPath, LibrarySettings: librarySettingsPath, Identity: cfg.DatabasePath + ".server-id"}); err != nil {
		_ = store.Close()
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("run sqlite migrations: %w", err)
	}
	if cfg.ServerID == "" {
		cfg.ServerID, err = serveridentity.LoadOrCreate(cfg.DatabasePath)
	}
	if err != nil {
		_ = store.Close()
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("initialize server identity: %w", err)
	}

	if err := store.ApplyAuthStartupPolicy(ctx); err != nil {
		_ = store.Close()
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("apply auth startup policy: %w", err)
	}
	if err := store.SeedLibraryPathsIfEmpty(ctx, cfg.LibraryPaths); err != nil {
		_ = store.Close()
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("seed library paths: %w", err)
	}

	backendApp, err := app.New(ctx, cfg, logger, store, librarySettingsPath)
	if err != nil {
		_ = store.Close()
		_ = dataLock.Release()
		_ = logger.Sync()
		return nil, fmt.Errorf("initialize backend app: %w", err)
	}

	backendApp.StartAutoScanLoop(ctx)
	backendApp.StartTaskJanitor(ctx)
	backendApp.StartAutoActorProfileScrapeLoop(ctx)

	return &bootstrap{
		cfg:        cfg,
		logger:     logger,
		store:      store,
		dataLock:   dataLock,
		backendApp: backendApp,
		cleanup: func() {
			if backendApp != nil {
				backendApp.Close()
			}
			_ = store.Close()
			_ = dataLock.Release()
			_ = logger.Sync()
		},
	}, nil
}

// runHTTP 校验当前监听策略后启动 HTTP 服务。
func runHTTP(ctx context.Context, boot *bootstrap) error {
	if err := boot.cfg.ValidateHTTPExposure(); err != nil {
		return err
	}
	var stopDiscovery func()
	ready := func(addr string) {
		if version.Channel == "release" {
			if err := serveridentity.WriteConnectionHint(addr); err != nil {
				boot.logger.Warn("write local connection hint failed", zap.Error(err))
			}
		}
		if report := serverListeningReporter(); report != nil {
			report(addr)
		}
		if boot.cfg.LANEnabled && boot.cfg.DiscoveryOn() && !config.HTTPAddrIsLoopback(addr) {
			stopDiscovery = discovery.Start(ctx, discovery.Options{ID: boot.cfg.ServerID, HTTPAddr: addr, Logger: boot.logger})
		}
		// HTTP 就绪后错峰启动目录监听，避免冷启动期间与数据库和首屏请求争抢磁盘 I/O。
		startLibraryWatchesDelayed(ctx, boot, 2*time.Second)
	}
	defer func() {
		if stopDiscovery != nil {
			stopDiscovery()
		}
	}()
	return server.ListenAndServeWithReady(ctx, boot.cfg.HttpAddr, boot.backendApp.HTTPHandler(), boot.logger, ready)
}

func startLibraryWatchesDelayed(ctx context.Context, boot *bootstrap, delay time.Duration) {
	if boot == nil || boot.backendApp == nil || !boot.cfg.LibraryWatchOn() {
		return
	}
	go func() {
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		if err := boot.backendApp.EnsureLibraryWatchRunning(); err != nil && boot.logger != nil {
			boot.logger.Warn("init library fsnotify watcher failed", zap.Error(err))
		}
		if err := boot.backendApp.EnsureComicLibraryWatchRunning(); err != nil && boot.logger != nil {
			boot.logger.Warn("init comic library fsnotify watcher failed", zap.Error(err))
		}
		if err := boot.backendApp.EnsurePhotoLibraryWatchRunning(); err != nil && boot.logger != nil {
			boot.logger.Warn("init photo library fsnotify watcher failed", zap.Error(err))
		}
	}()
}

func serverListeningReporter() func(string) {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("CURATED_HOSTED_BY")), "electron") &&
		strings.TrimSpace(os.Getenv("CURATED_ELECTRON_READY_EVENT")) != "1" {
		return nil
	}
	return func(addr string) {
		_ = json.NewEncoder(protocolOutput).Encode(map[string]any{
			"kind": "event",
			"type": "server.listening",
			"payload": map[string]string{
				"addr": addr,
			},
		})
	}
}

func runTrayMode(parentCtx context.Context, cancel context.CancelFunc, boot *bootstrap, opts trayModeOptions) error {
	lock, primary, err := acquireSingleInstanceFn(version.TrayMutexName())
	if err != nil {
		return fmt.Errorf("single instance: %w", err)
	}
	defer func() {
		_ = lock.Release()
	}()

	baseURL := desktop.ResolveBaseURL(boot.cfg.HttpAddr)
	if !primary {
		return openURLFn(context.Background(), baseURL)
	}

	serverCtx, serverCancel := context.WithCancel(parentCtx)
	defer serverCancel()

	serverErrCh := make(chan error, 1)
	go func() {
		serverErrCh <- runHTTPFn(serverCtx, boot)
	}()

	readyCtx, readyCancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer readyCancel()
	if err := waitForServerOrExitFn(readyCtx, serverErrCh, baseURL); err != nil {
		serverCancel()
		return err
	}

	if err := runTrayFn(parentCtx, desktop.TrayOptions{
		Logger:      boot.logger,
		Config:      boot.cfg,
		OpenURL:     baseURL,
		SettingsURL: strings.TrimRight(baseURL, "/") + "/#/settings",
		LogDir:      desktop.ResolveDefaultLogDir(boot.cfg),
		Cancel: func() {
			serverCancel()
			cancel()
		},
	}); err != nil {
		serverCancel()
		return err
	}

	if !opts.silentInitialBrowser {
		if err := openURLFn(context.Background(), baseURL); err != nil && boot.logger != nil {
			boot.logger.Warn("tray: initial browser launch failed", zap.Error(err))
		}
	}

	select {
	case err := <-serverErrCh:
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
		return nil
	case <-parentCtx.Done():
		serverCancel()
		err := <-serverErrCh
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
		return parentCtx.Err()
	}
}

func waitForServerOrExit(ctx context.Context, serverErrCh <-chan error, baseURL string) error {
	readyCh := make(chan error, 1)
	go func() {
		readyCh <- desktop.WaitForServerReady(ctx, baseURL)
	}()

	select {
	case err := <-serverErrCh:
		if err == nil {
			return nil
		}
		if isAddrInUseError(err) {
			if ok := isExistingCuratedServer(ctx, baseURL); ok {
				if openErr := openURLFn(context.Background(), baseURL); openErr != nil {
					return openErr
				}
				return nil
			}
			return fmt.Errorf("Curated could not start because %s is already in use by another application. Close the conflicting process or change Curated's httpAddr and try again", baseURL)
		}
		return err
	case err := <-readyCh:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isAddrInUseError(err error) bool {
	if err == nil {
		return false
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return strings.Contains(strings.ToLower(opErr.Err.Error()), "only one usage of each socket address") ||
			strings.Contains(strings.ToLower(opErr.Err.Error()), "address already in use")
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "only one usage of each socket address") ||
		strings.Contains(text, "address already in use")
}

func isExistingCuratedServer(ctx context.Context, baseURL string) bool {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/health", nil)
	if err != nil {
		return false
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}

	var health contracts.HealthDTO
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(health.Name), version.BackendName())
}

func exitWithInitError(message string, err error) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %v\n", message, err)
	os.Exit(1)
}
