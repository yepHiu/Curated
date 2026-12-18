//go:build !headless

package app

import (
	"context"
	"strings"

	"curated-backend/internal/appupdate"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/desktop"
	"curated-backend/internal/nativeplayer"
	"curated-backend/internal/server"
)

const desktopAvailable = true

var (
	launchAtLoginSupportedFn = desktop.LaunchAtLoginSupported
	syncLaunchAtLoginFn      = desktop.SyncLaunchAtLogin
)

type desktopServices struct {
	player    *nativeplayer.Launcher
	appUpdate *appupdate.Service
}

func (a *App) initDesktopServices() {
	a.player = nativeplayer.New(playerConfig(a.cfg.Player))
	a.appUpdate = appupdate.NewService(a.store, a.logger)
	a.appUpdate.SetCacheDir(a.cfg.CacheDir)
	a.appUpdate.SetTaskManager(a.tasks)
}

func playerConfig(p config.PlayerConfig) nativeplayer.Config {
	return nativeplayer.Config{
		Enabled: p.NativePlayerEnabled,
		Preset:  nativeplayer.NormalizePreset(p.NativePlayerPreset, p.NativePlayerCommand),
		Command: p.NativePlayerCommand,
		Args:    p.NativePlayerArgs,
	}
}

func (a *App) applyNativeSettings(next config.PlayerConfig) {
	if a.player != nil {
		a.player.SetConfig(playerConfig(next))
	}
}

func (a *App) nativeLauncher() server.NativePlaybackLauncher { return a }

func (a *App) updateProvider() server.AppUpdateProvider { return a }

// LaunchNativePlayback launches an external native player for the given movie.
func (a *App) LaunchNativePlayback(ctx context.Context, movieID string, startPositionSec float64) (contracts.NativePlaybackLaunchDTO, error) {
	targetPath, err := a.store.ResolvePrimaryVideoPath(ctx, movieID)
	if err != nil {
		return contracts.NativePlaybackLaunchDTO{}, err
	}
	detail, err := a.store.GetMoviePlaybackDetail(ctx, movieID)
	if err != nil {
		return contracts.NativePlaybackLaunchDTO{}, err
	}
	title := strings.TrimSpace(detail.Code)
	if title == "" {
		title = strings.TrimSpace(detail.Title)
	}
	if err := a.player.Launch(context.Background(), targetPath, startPositionSec, title); err != nil {
		return contracts.NativePlaybackLaunchDTO{}, err
	}
	return contracts.NativePlaybackLaunchDTO{
		OK:        true,
		Command:   a.player.Command(),
		Target:    targetPath,
		Mode:      string(contracts.PlaybackModeNative),
		Message:   "native player launched",
		MovieID:   movieID,
		StartedAt: nowUTC(),
	}, nil
}

// GetAppUpdateStatus returns the cached packaged-app update check result.
func (a *App) GetAppUpdateStatus(ctx context.Context) (contracts.AppUpdateStatusDTO, error) {
	if a == nil || a.appUpdate == nil {
		return contracts.AppUpdateStatusDTO{
			Supported:    false,
			Status:       "unsupported",
			ReleaseURL:   appupdate.DefaultReleasePageURL,
			Source:       "github-releases",
			ErrorMessage: "app update service unavailable",
		}, nil
	}
	return a.appUpdate.GetStatus(ctx)
}

// CheckAppUpdateNow forces a fresh GitHub Release check and returns the result.
func (a *App) CheckAppUpdateNow(ctx context.Context) (contracts.AppUpdateStatusDTO, error) {
	if a == nil || a.appUpdate == nil {
		return contracts.AppUpdateStatusDTO{
			Supported:    false,
			Status:       "unsupported",
			ReleaseURL:   appupdate.DefaultReleasePageURL,
			Source:       "github-releases",
			ErrorMessage: "app update service unavailable",
		}, nil
	}
	return a.appUpdate.CheckNow(ctx)
}

// DownloadAppUpdateInstaller downloads and verifies the latest available installer.
func (a *App) DownloadAppUpdateInstaller(ctx context.Context) (contracts.AppUpdateStatusDTO, error) {
	if a == nil || a.appUpdate == nil {
		return contracts.AppUpdateStatusDTO{
			Supported:    false,
			Status:       "unsupported",
			ReleaseURL:   appupdate.DefaultReleasePageURL,
			Source:       "github-releases",
			ErrorMessage: "app update service unavailable",
		}, nil
	}
	return a.appUpdate.DownloadInstaller(ctx)
}

// InstallAppUpdate launches the verified downloaded installer.
func (a *App) InstallAppUpdate(ctx context.Context, req contracts.AppUpdateInstallRequest) (contracts.AppUpdateStatusDTO, error) {
	if a == nil || a.appUpdate == nil {
		return contracts.AppUpdateStatusDTO{
			Supported:    false,
			Status:       "unsupported",
			ReleaseURL:   appupdate.DefaultReleasePageURL,
			Source:       "github-releases",
			ErrorMessage: "app update service unavailable",
		}, nil
	}
	return a.appUpdate.Install(ctx, req)
}

// ClearDownloadedAppUpdateInstaller removes the cached downloaded installer.
func (a *App) ClearDownloadedAppUpdateInstaller(ctx context.Context) (contracts.AppUpdateStatusDTO, error) {
	if a == nil || a.appUpdate == nil {
		return contracts.AppUpdateStatusDTO{
			Supported:    false,
			Status:       "unsupported",
			ReleaseURL:   appupdate.DefaultReleasePageURL,
			Source:       "github-releases",
			ErrorMessage: "app update service unavailable",
		}, nil
	}
	return a.appUpdate.ClearDownloadedInstaller(ctx)
}
