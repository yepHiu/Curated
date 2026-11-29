package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/playback"
	"curated-backend/internal/storage"
)

// ResolvePlayback builds a playback descriptor deciding between direct, HLS, and native playback.
// clientVideoCodecs optionally carries browser-reported decodable mp4-family video codecs
// (the `clientVideoCodecs` query parameter); nil keeps the static whitelist.
func (a *App) ResolvePlayback(ctx context.Context, movieID string, clientVideoCodecs []string, startPositionSec *float64) (contracts.PlaybackDescriptorDTO, error) {
	return a.resolvePlayback(ctx, movieID, clientVideoCodecs, startPositionSec, false)
}

// resolvePlayback 选择已校验的作品文件，恢复其进度并构建播放描述。
func (a *App) resolvePlayback(ctx context.Context, movieID string, clientVideoCodecs []string, requestedStart *float64, forceDirect bool) (contracts.PlaybackDescriptorDTO, error) {
	detail, err := a.store.GetMoviePlaybackDetail(ctx, movieID)
	if err != nil {
		return contracts.PlaybackDescriptorDTO{}, err
	}
	progress, err := a.store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, detail.SelectedFileID), movieID)
	if err != nil && a.logger != nil {
		a.logger.Warn("get playback progress failed", zap.Error(err), zap.String("movieId", movieID))
	}

	location := strings.TrimSpace(detail.Location)
	nativeChoice, nativeRequest := ctx.Value(nativePlaybackKey{}).(nativePlaybackChoice)
	mediaInfo := nativeChoice.info
	if !nativeRequest {
		mediaInfo = a.resolvePlaybackMediaInfo(ctx, location)
	}
	durationSec := a.resolvePlaybackDurationSec(ctx, location, detail, progress, mediaInfo)
	var nativeDirect *bool
	if nativeRequest {
		nativeDirect = &nativeChoice.direct
	}
	decision := buildPlaybackDecision(playbackDecisionInput{
		Location:          location,
		MediaInfo:         mediaInfo,
		StreamPushEnabled: !forceDirect && a.streams != nil && a.streams.Enabled(),
		ForceStreamPush:   a.cfg.Player.ForceStreamPush,
		ClientVideoCodecs: clientVideoCodecs,
		NativeDirect:      nativeDirect,
		ForceTranscode:    nativeChoice.forceTranscode,
	})
	if nativeRequest && !decision.CanDirectPlay && decision.Mode != contracts.PlaybackModeHLS {
		return contracts.PlaybackDescriptorDTO{}, playback.ErrStreamPushDisabled
	}
	descriptor := buildDirectPlaybackDescriptor(movieID, detail, progress, durationSec, decision)
	startPositionSec := normalizePlaybackStart(requestedStart, descriptor.ResumePositionSec, durationSec)
	descriptor.ResumePositionSec = startPositionSec
	if decision.Mode == contracts.PlaybackModeHLS {
		session, err := a.streams.StartHLSSession(ctx, movieID, location, playback.StartHLSSessionOptions{
			StartPositionSec: startPositionSec,
			PreferRemux:      decision.PreferRemux,
			SourceVideoCodec: decision.SourceVideoCodec,
			SourceAudioCodec: decision.SourceAudioCodec,
			SourceContainer:  decision.SourceContainer,
		})
		if err != nil {
			if nativeRequest || ctx.Err() != nil {
				return contracts.PlaybackDescriptorDTO{}, err
			}
			if a.logger != nil {
				a.logger.Warn("failed to start HLS playback session; falling back to direct", zap.Error(err), zap.String("movieId", movieID))
			}
			descriptor.ReasonCode = "hls_session_start_failed"
			descriptor.ReasonMessage = "HLS session startup failed; fell back to direct playback."
			descriptor.Reason = descriptor.ReasonMessage + " " + strings.TrimSpace(err.Error())
			return descriptor, nil
		}
		descriptor.Mode = contracts.PlaybackModeHLS
		descriptor.SessionID = session.ID
		descriptor.URL = "/api/playback/sessions/" + session.ID + "/hls/index.m3u8"
		descriptor.MimeType = "application/vnd.apple.mpegurl"
		descriptor.StartPositionSec = session.StartPositionSec
		descriptor.TranscodeProfile = session.ProfileName
		descriptor.SessionKind = session.Kind
		descriptor.CanDirectPlay = false
		descriptor.ReasonCode = decision.ReasonCode
		descriptor.ReasonMessage = decision.ReasonMessage
		descriptor.Reason = decision.ReasonMessage
	}
	return descriptor, nil
}

// CreatePlaybackSession explicitly creates an HLS playback session and returns its descriptor.
func (a *App) CreatePlaybackSession(ctx context.Context, movieID string, mode contracts.PlaybackMode, startPositionSec float64) (contracts.PlaybackDescriptorDTO, error) {
	if mode == "" || mode == contracts.PlaybackModeDirect {
		return a.resolvePlayback(ctx, movieID, nil, &startPositionSec, true)
	}
	detail, err := a.store.GetMoviePlaybackDetail(ctx, movieID)
	if err != nil {
		return contracts.PlaybackDescriptorDTO{}, err
	}
	progress, err := a.store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, detail.SelectedFileID), movieID)
	if err != nil && a.logger != nil {
		a.logger.Warn("get playback progress failed", zap.Error(err), zap.String("movieId", movieID))
	}
	location := strings.TrimSpace(detail.Location)
	mediaInfo := a.resolvePlaybackMediaInfo(ctx, location)
	durationSec := a.resolvePlaybackDurationSec(ctx, location, detail, progress, mediaInfo)
	decision := buildPlaybackDecision(playbackDecisionInput{
		Location:          location,
		MediaInfo:         mediaInfo,
		StreamPushEnabled: a.streams != nil && a.streams.Enabled(),
		ForceStreamPush:   a.cfg.Player.ForceStreamPush,
	})
	switch mode {
	case contracts.PlaybackModeHLS:
		if startPositionSec < 0 {
			startPositionSec = 0
		}
		if durationSec > 0 && startPositionSec > durationSec {
			startPositionSec = durationSec
		}
		session, err := a.streams.StartHLSSession(ctx, movieID, location, playback.StartHLSSessionOptions{
			StartPositionSec: startPositionSec,
			PreferRemux:      decision.PreferRemux,
			SourceVideoCodec: decision.SourceVideoCodec,
			SourceAudioCodec: decision.SourceAudioCodec,
			SourceContainer:  decision.SourceContainer,
		})
		if err != nil {
			return contracts.PlaybackDescriptorDTO{}, err
		}
		dto := buildDirectPlaybackDescriptor(movieID, detail, progress, durationSec, decision)
		dto.Mode = contracts.PlaybackModeHLS
		dto.SessionID = session.ID
		dto.URL = "/api/playback/sessions/" + session.ID + "/hls/index.m3u8"
		dto.MimeType = "application/vnd.apple.mpegurl"
		dto.StartPositionSec = session.StartPositionSec
		dto.ResumePositionSec = startPositionSec
		dto.TranscodeProfile = session.ProfileName
		dto.SessionKind = session.Kind
		dto.CanDirectPlay = false
		dto.ReasonCode = decision.ReasonCode
		dto.ReasonMessage = "Explicit HLS playback session created from the current playback plan."
		dto.Reason = dto.ReasonMessage
		return dto, nil
	default:
		return contracts.PlaybackDescriptorDTO{}, fmt.Errorf("unsupported playback mode %q", mode)
	}
}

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

// ResolvePlaybackSessionFile resolves a file path inside a playback session (e.g. HLS segments).
func (a *App) ResolvePlaybackSessionFile(sessionID string, name string) (string, error) {
	return a.streams.ResolveFile(sessionID, name)
}

// DeletePlaybackSession stops and removes a playback session by its ID.
func (a *App) DeletePlaybackSession(sessionID string) error {
	return a.streams.DeleteSession(sessionID)
}

// GetPlaybackSession returns a status snapshot for a playback session.
func (a *App) GetPlaybackSession(ctx context.Context, sessionID string) (contracts.PlaybackSessionStatusDTO, error) {
	_ = ctx
	snapshot, err := a.streams.GetSessionSnapshot(sessionID)
	if err != nil {
		return contracts.PlaybackSessionStatusDTO{}, err
	}
	return playbackSessionStatusDTO(snapshot), nil
}

// ListRecentPlaybackSessions lists active and recently archived playback sessions for diagnostics.
func (a *App) ListRecentPlaybackSessions(ctx context.Context, limit int) (contracts.PlaybackSessionListDTO, error) {
	_ = ctx
	snapshots := a.streams.ListSessionSnapshots(limit)
	items := make([]contracts.PlaybackSessionStatusDTO, 0, len(snapshots))
	for _, snapshot := range snapshots {
		items = append(items, playbackSessionStatusDTO(snapshot))
	}
	return contracts.PlaybackSessionListDTO{Items: items}, nil
}

func (a *App) shouldPreferHLS(location string) bool {
	decision := buildPlaybackDecision(playbackDecisionInput{
		Location:          location,
		StreamPushEnabled: a.streams != nil && a.streams.Enabled(),
		ForceStreamPush:   a.cfg.Player.ForceStreamPush,
	})
	return decision.Mode == contracts.PlaybackModeHLS
}

func (a *App) resolvePlaybackDurationSec(
	ctx context.Context,
	location string,
	detail contracts.MovieDetailDTO,
	progress *storage.PlaybackProgressRow,
	mediaInfo playback.MediaInfo,
) float64 {
	runtimeDurationSec := 0.0
	if detail.RuntimeMinutes > 0 {
		runtimeDurationSec = float64(detail.RuntimeMinutes) * 60
	}
	progressDurationSec := 0.0
	if progress != nil && progress.DurationSec > 0 {
		progressDurationSec = progress.DurationSec
	}
	probedDurationSec := mediaInfo.DurationSec
	if probedDurationSec <= 0 && strings.TrimSpace(location) != "" {
		duration, err := playback.ProbeMediaDuration(ctx, location, a.cfg.Player.FFmpegCommand)
		if err == nil {
			probedDurationSec = duration
		} else if a.logger != nil {
			a.logger.Debug("playback duration probe failed", zap.Error(err), zap.String("location", location))
		}
	}
	return choosePlaybackDurationSec(probedDurationSec, runtimeDurationSec, progressDurationSec)
}

func choosePlaybackDurationSec(probedDurationSec float64, runtimeDurationSec float64, progressDurationSec float64) float64 {
	if probedDurationSec > 0 {
		return probedDurationSec
	}
	if runtimeDurationSec > 0 && progressDurationSec > 0 {
		if runtimeDurationSec >= progressDurationSec {
			return runtimeDurationSec
		}
		return progressDurationSec
	}
	if runtimeDurationSec > 0 {
		return runtimeDurationSec
	}
	if progressDurationSec > 0 {
		return progressDurationSec
	}
	return 0
}

// buildDirectPlaybackDescriptor 构建携带实际文件 ID 的直连播放描述。
func buildDirectPlaybackDescriptor(
	movieID string,
	detail contracts.MovieDetailDTO,
	progress *storage.PlaybackProgressRow,
	durationSec float64,
	decision playbackDecision,
) contracts.PlaybackDescriptorDTO {
	fileName := filepath.Base(strings.TrimSpace(detail.Location))
	mimeType, canDirectPlay := resolveDirectPlaybackMimeType(fileName)
	if decision.ReasonCode != "" {
		canDirectPlay = decision.CanDirectPlay
	}

	dto := contracts.PlaybackDescriptorDTO{
		FileID:           detail.SelectedFileID,
		MovieID:          movieID,
		Mode:             contracts.PlaybackModeDirect,
		URL:              "/api/library/movies/" + url.PathEscape(movieID) + "/stream",
		MimeType:         mimeType,
		FileName:         fileName,
		DurationSec:      durationSec,
		CanDirectPlay:    canDirectPlay,
		SessionKind:      decision.SessionKind,
		ReasonCode:       decision.ReasonCode,
		ReasonMessage:    decision.ReasonMessage,
		Reason:           decision.ReasonMessage,
		SourceContainer:  decision.SourceContainer,
		SourceVideoCodec: decision.SourceVideoCodec,
		SourceAudioCodec: decision.SourceAudioCodec,
		AudioTracks:      []contracts.PlaybackAudioTrackDTO{},
		SubtitleTracks:   []contracts.PlaybackSubtitleTrackDTO{},
	}
	if progress != nil && progress.PositionSec > 0 {
		dto.ResumePositionSec = progress.PositionSec
		if durationSec > 0 && dto.ResumePositionSec > durationSec {
			dto.ResumePositionSec = durationSec
		}
	}
	if detail.SelectedFileID != "" {
		dto.URL += "?fileId=" + url.QueryEscape(detail.SelectedFileID)
	}
	return dto
}

func playbackSessionStatusDTO(snapshot playback.SessionSnapshot) contracts.PlaybackSessionStatusDTO {
	return contracts.PlaybackSessionStatusDTO{
		SessionID:          snapshot.Session.ID,
		MovieID:            snapshot.Session.MovieID,
		SessionKind:        snapshot.Session.Kind,
		TranscodeProfile:   snapshot.Session.ProfileName,
		StartPositionSec:   snapshot.Session.StartPositionSec,
		StartedAt:          formatOptionalPlaybackTime(snapshot.Session.StartedAt),
		LastAccessedAt:     formatOptionalPlaybackTime(snapshot.LastAccessedAt),
		ExpiresAt:          formatOptionalPlaybackTime(snapshot.ExpiresAt),
		FinishedAt:         formatOptionalPlaybackTime(snapshot.FinishedAt),
		State:              snapshot.State,
		LastError:          strings.TrimSpace(snapshot.LastError),
		EncoderSpeed:       strings.TrimSpace(snapshot.EncoderSpeed),
		WrittenDurationSec: snapshot.WrittenDurationSec,
		LastSeekKind:       strings.TrimSpace(snapshot.LastSeekKind),
	}
}

func formatOptionalPlaybackTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func (a *App) resolvePlaybackMediaInfo(ctx context.Context, location string) playback.MediaInfo {
	location = strings.TrimSpace(location)
	if location == "" {
		return playback.MediaInfo{}
	}

	mediaInfo, err := a.probeMediaInfoWithPersistentCache(ctx, location)
	if err != nil {
		if a.logger != nil {
			a.logger.Debug("playback media probe failed", zap.Error(err), zap.String("location", location))
		}
		return playback.MediaInfo{}
	}
	return mediaInfo
}

// probeMediaInfoWithPersistentCache layers the SQLite probe cache under the
// in-memory one inside playback.ProbeMediaInfo, so a backend restart does not
// re-run ffprobe for every movie's first playback descriptor request.
func (a *App) probeMediaInfoWithPersistentCache(ctx context.Context, location string) (playback.MediaInfo, error) {
	cleanPath := filepath.Clean(location)
	info, err := os.Stat(location)
	if err != nil {
		return playback.MediaInfo{}, err
	}

	if a.store != nil {
		cached, cacheErr := a.store.GetMediaProbeCache(ctx, cleanPath)
		if cacheErr == nil && cached != nil &&
			cached.SizeBytes == info.Size() && cached.MtimeUnixNs == info.ModTime().UnixNano() &&
			cached.ProbeSchema >= storage.MediaProbeCacheSchema {
			return playback.MediaInfo{
				Container:           cached.Container,
				VideoCodec:          cached.VideoCodec,
				AudioCodec:          cached.AudioCodec,
				DurationSec:         cached.DurationSec,
				RFrameRate:          cached.RFrameRate,
				AvgFrameRate:        cached.AvgFrameRate,
				HasNegativeVideoPTS: cached.HasNegativeVideoPTS != 0,
			}, nil
		}
	}

	mediaInfo, err := playback.ProbeMediaInfo(ctx, location, a.cfg.Player.FFmpegCommand)
	if err != nil {
		return playback.MediaInfo{}, err
	}

	if a.store != nil {
		// Best effort: cache freshness is guarded by size+modtime, so a failed
		// write only costs the next request one ffprobe run.
		_ = a.store.UpsertMediaProbeCache(ctx, storage.MediaProbeCacheRow{
			Path:                cleanPath,
			SizeBytes:           info.Size(),
			MtimeUnixNs:         info.ModTime().UnixNano(),
			Container:           mediaInfo.Container,
			VideoCodec:          mediaInfo.VideoCodec,
			AudioCodec:          mediaInfo.AudioCodec,
			DurationSec:         mediaInfo.DurationSec,
			RFrameRate:          mediaInfo.RFrameRate,
			AvgFrameRate:        mediaInfo.AvgFrameRate,
			HasNegativeVideoPTS: boolToInt(mediaInfo.HasNegativeVideoPTS),
			ProbeSchema:         storage.MediaProbeCacheSchema,
		})
	}
	return mediaInfo, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func resolveDirectPlaybackMimeType(fileName string) (mimeType string, canDirectPlay bool) {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(fileName))) {
	case ".mp4", ".m4v":
		return "video/mp4", true
	case ".webm":
		return "video/webm", true
	case ".ogv":
		return "video/ogg", true
	case ".m3u8":
		return "application/vnd.apple.mpegurl", true
	default:
		return "application/octet-stream", false
	}
}
