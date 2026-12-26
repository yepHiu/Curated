package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/app"
	"curated-backend/internal/config"
	"curated-backend/internal/discovery"
	"curated-backend/internal/logging"
	"curated-backend/internal/maintenance"
	"curated-backend/internal/portable"
	"curated-backend/internal/processlock"
	"curated-backend/internal/server"
	"curated-backend/internal/serveridentity"
	"curated-backend/internal/storage"
	"curated-backend/internal/upgrade"
	"curated-backend/internal/version"
)

var protocolOutput = os.Stdout

type bootstrap struct {
	cfg        config.Config
	logger     *zap.Logger
	store      *storage.SQLiteStore
	dataLock   *processlock.Lock
	backendApp *app.App
	cleanup    func()
}

func main() {
	configPath := flag.String("config", "", "Path to backend config file")
	options := registerModeFlags()
	maintenanceAction := flag.String("maintenance", "", "Maintenance action: backup-create, backup-verify, backup-preflight, backup-restore, path-migrate-plan, path-migrate-apply, migration-<action>, chat-export, or chat-clear")
	migrationRequest := flag.String("migration-request", "", "JSON request file for a migration-* maintenance action")
	backupPath := flag.String("backup-path", "", "Path to a .curated-backup package for maintenance actions")
	chatPath := flag.String("chat-path", "", "New JSON Lines file for offline conversation export")
	confirmChatClear := flag.Bool("confirm-chat-clear", false, "Confirm clearing archived conversations after a verified backup")
	confirmRestore := flag.Bool("confirm-restore", false, "Required confirmation for the destructive backup-restore action")
	pathFrom := flag.String("path-from", "", "Absolute source path prefix for path migration")
	pathTo := flag.String("path-to", "", "Absolute target path prefix for path migration")
	allowMissingPaths := flag.Bool("allow-missing-paths", false, "Allow path migration when mapped targets are missing or cannot be checked on this OS")
	confirmPathMigration := flag.Bool("confirm-path-migration", false, "Required confirmation for path-migrate-apply")
	flag.Parse()
	// The SDK constructs its own loggers on os.Stdout. Reserve the original stream
	// for protocol records before starting any workers or initializing the engine.
	if *options.mode == "stdio" || *options.mode == "both" {
		os.Stdout = os.Stderr
	}

	options.prepare(configPath)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if strings.TrimSpace(*maintenanceAction) != "" {
		cfg, err := config.Load(*configPath)
		if err != nil {
			exitWithInitError("failed to load maintenance config", err)
		}
		if action, ok := strings.CutPrefix(*maintenanceAction, "migration-"); ok {
			if err = runPortable(ctx, cfg, action, *migrationRequest, protocolOutput); err != nil {
				exitWithInitError("library migration failed", err)
			}
			return
		}
		if action, ok := strings.CutPrefix(*maintenanceAction, "upgrade-"); ok {
			if err = runUpgradeMaintenance(ctx, cfg, action, protocolOutput); err != nil {
				exitWithInitError("upgrade maintenance failed", err)
			}
			return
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
			ChatPath:             *chatPath,
			ConfirmChatClear:     *confirmChatClear,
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

	options.run(ctx, cancel, boot)
}

func initialize(ctx context.Context, configPath string) (*bootstrap, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	base, err := filepath.Abs(cfg.DatabasePath)
	if err != nil {
		return nil, err
	}
	cfg.PortableBasePath = base
	lock, err := processlock.Acquire(base + ".runtime.lock")
	if err != nil {
		return nil, fmt.Errorf("acquire database runtime lock: %w", err)
	}
	state, err := portable.Status(base)
	if err != nil {
		lock.Release()
		return nil, err
	}
	hostSettings := config.DefaultLibrarySettingsPath()
	if state.Pending != "" {
		err = portable.PrepareSwitch(ctx, base, hostSettings, state)
		if err == nil {
			var next *bootstrap
			next, err = startLibrary(ctx, cfg, lock, hostSettings, state.Pending)
			if err == nil {
				if e := portable.Finish(base, state, nil); e != nil {
					next.cleanup()
					return nil, e
				}
				return next, nil
			}
		}
		if e := portable.Finish(base, state, err); e != nil {
			lock.Release()
			return nil, e
		}
	}
	boot, err := startLibrary(ctx, cfg, lock, hostSettings, state.Active)
	if err != nil {
		lock.Release()
	}
	return boot, err
}

// startLibrary opens an already selected catalog while the installation lock stays held.
func startLibrary(ctx context.Context, cfg config.Config, dataLock *processlock.Lock, hostSettings, id string) (*bootstrap, error) {
	_, librarySettingsPath := portable.Paths(cfg.PortableBasePath, hostSettings, id)
	portable.Configure(&cfg, id)
	if id != portable.Original {
		if _, err := os.Stat(cfg.DatabasePath); err != nil {
			return nil, err
		}
	}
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
	cfg.ServerID, err = serveridentity.LoadOrCreate(cfg.PortableBasePath)
	if err != nil {
		_ = logger.Sync()
		return nil, fmt.Errorf("initialize server identity: %w", err)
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

	// Run copy-based, reconciled upgrade when an existing DB has pending SQL migrations (REQ-0068).
	upgradeRes, upgErr := upgrade.RunIfPending(ctx, upgrade.Options{
		DatabasePath: cfg.DatabasePath,
		ConfigPaths:  []string{librarySettingsPath},
	})
	if upgErr != nil {
		_ = logger.Sync()
		return nil, fmt.Errorf("safe database upgrade failed: %w", upgErr)
	}
	if upgradeRes.Action == "upgraded" {
		logger.Info("db.upgrade.completed",
			zap.String("generationId", upgradeRes.GenerationID),
			zap.Int("appliedMigrations", len(upgradeRes.AppliedMigrations)),
			zap.Int("tablesChecked", upgradeRes.Report.TablesChecked),
			zap.Int("rowsChecked", upgradeRes.Report.RowsChecked),
		)
	}

	store, err := storage.NewSQLiteStoreWithLogger(cfg.DatabasePath, logger)
	if err != nil {
		_ = logger.Sync()
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	if err := store.MigrateForStartup(ctx); err != nil {
		_ = store.Close()
		_ = logger.Sync()
		return nil, fmt.Errorf("run sqlite migrations: %w", err)
	}
	if err := store.ApplyAuthStartupPolicy(ctx); err != nil {
		_ = store.Close()
		_ = logger.Sync()
		return nil, fmt.Errorf("apply auth startup policy: %w", err)
	}
	if err := store.ReconcileLegacyAITranslationOwnership(ctx); err != nil {
		_ = store.Close()
		_ = logger.Sync()
		return nil, fmt.Errorf("reconcile legacy ai translation ownership: %w", err)
	}
	if err := store.SeedLibraryPathsIfEmpty(ctx, cfg.LibraryPaths); err != nil {
		_ = store.Close()
		_ = logger.Sync()
		return nil, fmt.Errorf("seed library paths: %w", err)
	}

	backendApp, err := app.New(ctx, cfg, logger, store, librarySettingsPath)
	if err != nil {
		_ = store.Close()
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
		reportListening(boot, addr)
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

func exitWithInitError(message string, err error) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %v\n", message, err)
	os.Exit(1)
}
