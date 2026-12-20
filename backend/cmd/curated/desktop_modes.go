//go:build !headless

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/desktop"
	"curated-backend/internal/launchprofile"
	"curated-backend/internal/logging"
	"curated-backend/internal/serveridentity"
	"curated-backend/internal/shellopen"
	"curated-backend/internal/version"
)

type trayModeOptions struct {
	silentInitialBrowser bool
}

var (
	acquireSingleInstanceFn = desktop.AcquireSingleInstance
	runHTTPFn               = runHTTP
	waitForServerOrExitFn   = waitForServerOrExit
	runTrayFn               = desktop.RunTray
	openURLFn               = shellopen.OpenURL
)

type modeFlags struct {
	mode      *string
	autostart *bool
}

func registerModeFlags() modeFlags {
	defaultMode := "http"
	if runtime.GOOS == "windows" && version.Channel == "release" {
		defaultMode = "tray"
	}

	mode := flag.String("mode", defaultMode, "Run mode: http, stdio, both, or tray")
	autostart := flag.Bool("autostart", false, "Internal flag for silent login autostart")
	return modeFlags{mode, autostart}
}

func (modeFlags) prepare(configPath *string) {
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
}

func (opts modeFlags) run(ctx context.Context, cancel context.CancelFunc, boot *bootstrap) {
	switch *opts.mode {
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
		if err := runTrayMode(ctx, cancel, boot, trayModeOptions{silentInitialBrowser: *opts.autostart}); err != nil && !errors.Is(err, context.Canceled) {
			desktop.ShowErrorDialog("Curated startup failed", err.Error())
			boot.logger.Fatal("tray mode error", logging.Error(err))
		}
	default:
		exitWithInitError("unknown mode", fmt.Errorf("%q (expected http, stdio, both, or tray)", *opts.mode))
	}
}

func reportListening(boot *bootstrap, addr string) {
	if version.Channel == "release" {
		if err := serveridentity.WriteConnectionHint(addr); err != nil {
			boot.logger.Warn("write local connection hint failed", zap.Error(err))
		}
	}
	if report := serverListeningReporter(); report != nil {
		report(addr)
	}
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
