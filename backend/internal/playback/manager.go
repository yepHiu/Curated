// Package playback manages HLS stream push sessions for video playback,
// including remux and hardware-accelerated transcode profiles via ffmpeg.
package playback

import (
	"context"
	"crypto/rand"
	"curated-backend/internal/contracts"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/executil"
)

var (
	// ErrSessionNotFound is returned when a playback session ID is not found in the active registry or recent snapshots.
	ErrSessionNotFound = errors.New("playback session not found")
	// ErrStreamPushDisabled is returned when stream push is not enabled in the manager configuration.
	ErrStreamPushDisabled = errors.New("stream push is disabled")
)

const (
	hlsInitialSegmentSeconds       = "2"
	hlsTargetSegmentSeconds        = "2"
	hlsStartupTranscodeLeadTimeout = 12 * time.Second
	hlsSegmentPattern              = "segment-%05d.m4s"
	hlsInitFilename                = "init.mp4"
	hlsFirstSegmentName            = "segment-00000.m4s"
	hlsSecondSegmentName           = "segment-00001.m4s"
	hlsFourthSegmentName           = "segment-00003.m4s"
	hlsReadinessPollInterval       = 50 * time.Millisecond
	// Remux (stream-copy) can run tens of times realtime, so it stays capped at
	// 2.5x. Hardware transcode follows the client with pause/resume. Software
	// libx264 is CPU-bound, so it keeps a modest readrate ceiling. The initial
	// burst is only added when FFmpeg is 6.1 or newer.
	inputReadRateRemux        = "2.5"
	inputReadRateSoftware     = "1.5"
	inputReadRateInitialBurst = "4"
)

// Config holds playback stream push settings including ffmpeg invocation and session lifecycle.
type Config struct {
	Enabled                bool
	HardwareDecode         bool
	HardwareEncoder        string
	FFmpegCommand          string
	SessionRoot            string
	SessionIdleTimeout     time.Duration
	SessionJanitorInterval time.Duration
	MaxConcurrentStarts    int
	MaxSessions            int
}

// Session represents an active HLS playback session with its on-disk playlist and segment files.
type Session struct {
	ID               string
	MovieID          string
	PlaylistPath     string
	Directory        string
	StartPositionSec float64
	ProfileName      string
	Kind             string
	StartedAt        time.Time
}

type sessionState struct {
	sourcePath          string
	mu                  sync.RWMutex
	session             Session
	cancel              context.CancelFunc
	cmd                 *exec.Cmd
	waitCh              chan error
	done                chan struct{}
	lastAccessedAt      time.Time
	finishedAt          time.Time
	lastError           string
	encoderSpeed        string
	writtenDurationSec  float64
	lastSeekKind        string
	stdin               io.WriteCloser
	throttlePaused      bool
	throttleUnavailable bool
	stopping            bool
	lastRequestedSec    float64
	releaseSlot         func()
}

type transcodeProfile struct {
	Name              string
	AlternateArgs     [][]string
	SessionKind       string
	Args              []string
	TimelineOriginSec float64
}

// StartHLSSessionOptions controls HLS startup behavior including seek position and remux preference.
type StartHLSSessionOptions struct {
	StartPositionSec float64
	PreferRemux      bool
	SourceVideoCodec string
	SourceAudioCodec string
	SourceContainer  string
}

type buildProfileOptions struct {
	PreferredProfile string
	StartPositionSec float64
	// RemuxInputSeekSec enables the stream-copy remux profile when non-nil; the
	// pointed value is the keyframe-aligned input seek for that session.
	RemuxInputSeekSec *float64
	SourceVideoCodec  string
	SourceAudioCodec  string
	SourceContainer   string
	SourcePath        string
	// EncoderAvailability filters hardware encoder profiles; nil keeps every
	// candidate so capability-unknown setups keep the try-and-fail chain.
	EncoderAvailability map[string]bool
}

// Manager governs HLS stream push sessions, including lifecycle, file resolution, and diagnostics.
type Manager struct {
	cfg                   Config
	lastSuccessfulProfile string
	startSlots            chan struct{}
	sessionSlots          chan struct{}
	startWG               sync.WaitGroup
	closed                bool
	lifetime              context.Context
	cancelLifetime        context.CancelFunc
	mu                    sync.RWMutex
	sessions              map[string]*sessionState
	// recentSnapshots keeps a bounded in-memory history after sessions leave the
	// active registry, so status/recent APIs can still explain what just happened.
	recentSnapshots []SessionSnapshot
	janitorCancel   context.CancelFunc
	janitorDone     chan struct{}
	// encoderProbes caches per-command hardware encoder capability results so
	// session startup can skip encoders that cannot run instead of timing out
	// through the readiness chain once per profile.
	encoderProbeMu sync.Mutex
	encoderProbes  map[string]*encoderProbeState
	probeEncoder   func(context.Context, string, hwEncoderProfileSpec) bool
}

// SessionSnapshot is a point-in-time view of a session for diagnostics endpoints.
type SessionSnapshot struct {
	Session        Session
	LastAccessedAt time.Time
	ExpiresAt      time.Time
	FinishedAt     time.Time
	// State is a coarse lifecycle label exposed to diagnostics endpoints.
	State              string
	LastError          string
	EncoderSpeed       string
	WrittenDurationSec float64
	LastSeekKind       string
}

const recentSessionHistoryLimit = 32

// New creates a playback Manager and starts its idle-session janitor loop.
func New(cfg Config) *Manager {
	starts, sessions := cfg.MaxConcurrentStarts, cfg.MaxSessions
	if starts <= 0 {
		starts = 2
	}
	if sessions <= 0 {
		sessions = 8
	}
	lifetime, cancel := context.WithCancel(context.Background())
	manager := &Manager{
		probeEncoder:    probeEncoderRuntime,
		startSlots:      make(chan struct{}, starts),
		sessionSlots:    make(chan struct{}, sessions),
		lifetime:        lifetime,
		cancelLifetime:  cancel,
		cfg:             cfg,
		sessions:        make(map[string]*sessionState),
		recentSnapshots: make([]SessionSnapshot, 0, recentSessionHistoryLimit),
		janitorDone:     make(chan struct{}),
	}
	manager.startJanitorLoop()
	if useHardware(cfg) {
		manager.warmEncoderProbe(resolveFFmpegCommand(cfg.FFmpegCommand))
	}
	return manager
}

// Enabled reports whether stream push is enabled, safe to call on a nil receiver.
func (m *Manager) Enabled() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Enabled
}

// SetConfig replaces the playback configuration, safe to call on a nil receiver.
func (m *Manager) SetConfig(cfg Config) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	old := m.cfg
	m.cfg = cfg
	changed := old.FFmpegCommand != cfg.FFmpegCommand || useHardware(old) != useHardware(cfg)
	if changed {
		m.lastSuccessfulProfile = ""
		m.encoderProbeMu.Lock()
		for _, state := range m.encoderProbes {
			state.cancel()
		}
		m.encoderProbes = nil
		m.encoderProbeMu.Unlock()
		if useHardware(cfg) {
			m.warmEncoderProbe(resolveFFmpegCommand(cfg.FFmpegCommand))
		}
	}
}

// StartHLSSession launches a new HLS stream push session, preferring remux and falling back through transcode profiles.
func (m *Manager) StartHLSSession(ctx context.Context, movieID string, sourcePath string, options StartHLSSessionOptions) (Session, error) {
	if m == nil {
		return Session{}, ErrStreamPushDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Session{}, context.Canceled
	}
	m.startWG.Add(1)
	m.mu.Unlock()
	defer m.startWG.Done()
	stopCancel := context.AfterFunc(m.lifetime, cancel)
	defer stopCancel()
	queueStarted := time.Now()
	if err := acquireSessionSlot(ctx, m.sessionSlots); err != nil {
		return Session{}, err
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { <-m.sessionSlots }) }
	keepSlot := false
	defer func() {
		if !keepSlot {
			release()
		}
	}()
	if err := acquireSessionSlot(ctx, m.startSlots); err != nil {
		return Session{}, err
	}
	defer func() { <-m.startSlots }()
	contracts.RecordPlaybackTiming(ctx, "queue", queueStarted)

	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()
	if !cfg.Enabled {
		return Session{}, ErrStreamPushDisabled
	}
	root := strings.TrimSpace(cfg.SessionRoot)
	if root == "" {
		return Session{}, fmt.Errorf("stream session root is empty")
	}
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) {
		absRoot, err := filepath.Abs(root)
		if err != nil {
			return Session{}, err
		}
		root = absRoot
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Session{}, err
	}

	sessionID, err := newSessionID()
	if err != nil {
		return Session{}, err
	}
	dir := filepath.Join(root, sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Session{}, err
	}

	playlistPath := filepath.Join(dir, "index.m3u8")
	segmentPattern := hlsSegmentPattern

	cmdName := resolveFFmpegCommand(cfg.FFmpegCommand)
	preferredProfile := ""
	m.mu.RLock()
	preferredProfile = m.lastSuccessfulProfile
	m.mu.RUnlock()
	if options.StartPositionSec < 0 {
		options.StartPositionSec = 0
	}
	keyframe := probeRemuxStartKeyframe(ctx, cfg, sourcePath, options)
	var available map[string]bool
	if useHardware(cfg) {
		available = m.encoderAvailabilitySnapshot(cmdName, 2*time.Second)
	}
	profiles := buildTranscodeProfiles(cfg, sourcePath, segmentPattern, "index.m3u8", buildProfileOptions{
		PreferredProfile:    preferredProfile,
		StartPositionSec:    options.StartPositionSec,
		RemuxInputSeekSec:   remuxSeekFromKeyframe(options, keyframe),
		SourceVideoCodec:    options.SourceVideoCodec,
		SourceAudioCodec:    options.SourceAudioCodec,
		SourceContainer:     options.SourceContainer,
		SourcePath:          sourcePath,
		EncoderAvailability: available,
	})

	var lastErr error
	for index, profile := range expandEncoderAttempts(profiles) {
		if err := ctx.Err(); err != nil {
			lastErr = err
			break
		}
		if index > 0 {
			_ = os.RemoveAll(dir)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return Session{}, err
			}
		}

		// Reserve part of the shared startup budget for software, including
		// when a driver hangs instead of rejecting an unsupported input.
		attemptCtx := ctx
		var cancelAttempt context.CancelFunc
		if deadline, ok := ctx.Deadline(); ok && (profile.Name == "h264_qsv" || profile.Name == "h264_vaapi") {
			budget := min(6*time.Second, time.Until(deadline)-8*time.Second)
			if budget <= 0 {
				continue
			}
			attemptCtx, cancelAttempt = context.WithTimeout(ctx, budget)
		}
		state, err := startTranscodeSession(attemptCtx, cmdName, movieID, sessionID, dir, playlistPath, profile)
		if cancelAttempt != nil {
			cancelAttempt()
		}
		if err == nil {
			if err = ctx.Err(); err != nil {
				stopSessionState(state)
				lastErr = err
				break
			}
			state.sourcePath = sourcePath
			state.releaseSlot = release
			keepSlot = true
			staleStates := m.replaceSession(sessionID, state, profile.Name)
			for _, stale := range staleStates {
				stopSessionState(stale)
			}
			return state.session, nil
		}
		lastErr = err
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("unable to start playback session")
	}
	_ = os.RemoveAll(dir)
	return Session{}, lastErr
}

// ResolveFile maps a session-relative filename to an absolute path, serving HLS segments and playlists.
func (m *Manager) ResolveFile(sessionID string, name string) (string, error) {
	if m == nil {
		return "", ErrSessionNotFound
	}
	m.mu.RLock()
	state, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok {
		return "", ErrSessionNotFound
	}
	touchSession(state)
	cleanName := filepath.Clean(strings.TrimSpace(name))
	if cleanName == "." || cleanName == "" || strings.Contains(cleanName, "..") {
		return "", ErrSessionNotFound
	}
	if strings.HasSuffix(strings.ToLower(cleanName), ".tmp") {
		return "", ErrSessionNotFound
	}
	abs := filepath.Join(state.session.Directory, cleanName)
	rel, err := filepath.Rel(state.session.Directory, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", ErrSessionNotFound
	}
	if _, err := os.Stat(abs); err != nil {
		if os.IsNotExist(err) {
			return "", ErrSessionNotFound
		}
		return "", err
	}
	noteRequestedHLSFile(state, cleanName)
	state.maybeThrottle()
	return abs, nil
}

// DeleteSession stops and removes a playback session, archiving its terminal snapshot.
func (m *Manager) DeleteSession(sessionID string) error {
	if m == nil {
		return ErrSessionNotFound
	}
	m.mu.Lock()
	state, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
		m.archiveSessionStateLocked(state, "stopped", time.Now().UTC())
	}
	m.mu.Unlock()
	if !ok {
		return ErrSessionNotFound
	}
	stopSessionState(state)
	return nil
}

// GetSessionSnapshot returns a diagnostic snapshot for the given session, checking both active and recent archives.
func (m *Manager) GetSessionSnapshot(sessionID string) (SessionSnapshot, error) {
	if m == nil {
		return SessionSnapshot{}, ErrSessionNotFound
	}
	m.mu.RLock()
	state, ok := m.sessions[sessionID]
	cfg := m.cfg
	recentSnapshots := append([]SessionSnapshot(nil), m.recentSnapshots...)
	m.mu.RUnlock()
	if !ok {
		for _, snapshot := range recentSnapshots {
			if snapshot.Session.ID == sessionID {
				return snapshot, nil
			}
		}
		return SessionSnapshot{}, ErrSessionNotFound
	}
	return buildSessionSnapshot(state, sessionIdleTimeout(cfg)), nil
}

// ListSessionSnapshots returns combined active and recent session snapshots sorted by start time, with active entries overriding archived ones.
func (m *Manager) ListSessionSnapshots(limit int) []SessionSnapshot {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	cfg := m.cfg
	states := make([]*sessionState, 0, len(m.sessions))
	for _, state := range m.sessions {
		states = append(states, state)
	}
	recentSnapshots := append([]SessionSnapshot(nil), m.recentSnapshots...)
	m.mu.RUnlock()

	snapshots := make([]SessionSnapshot, 0, len(states)+len(recentSnapshots))
	timeout := sessionIdleTimeout(cfg)
	for _, state := range states {
		snapshots = append(snapshots, buildSessionSnapshot(state, timeout))
	}
	snapshots = append(snapshots, recentSnapshots...)
	slices.SortFunc(snapshots, func(a, b SessionSnapshot) int {
		switch {
		case a.Session.StartedAt.After(b.Session.StartedAt):
			return -1
		case a.Session.StartedAt.Before(b.Session.StartedAt):
			return 1
		default:
			return 0
		}
	})
	// Active snapshots win over archived ones with the same session ID.
	snapshots = compactSessionSnapshotsByID(snapshots)
	if limit > 0 && len(snapshots) > limit {
		return snapshots[:limit]
	}
	return snapshots
}

// Close stops the janitor loop and all active sessions.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.cancelLifetime()
	m.mu.Unlock()
	if m.janitorCancel != nil {
		m.janitorCancel()
		<-m.janitorDone
	}
	m.startWG.Wait()
	staleStates := m.takeAllSessionsLocked()
	for _, stale := range staleStates {
		stopSessionState(stale)
	}
}

func newSessionID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// errPlaybackProcessExited 表示转码进程在输出就绪前结束，且没有额外错误。
var errPlaybackProcessExited = errors.New("playback process exited")

// pollPlaybackReady 在短间隔、取消或转码进程退出之间等待。waitCh 为空时只看上下文。
func pollPlaybackReady(ctx context.Context, waitCh <-chan error) error {
	timer := time.NewTimer(hlsReadinessPollInterval)
	defer timer.Stop()
	var done <-chan struct{}
	if ctx != nil {
		done = ctx.Done()
	}
	select {
	case err := <-waitCh:
		if err == nil {
			return errPlaybackProcessExited
		}
		return err
	case <-done:
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func waitForFile(ctx context.Context, path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for stream output")
		}
		if err := pollPlaybackReady(ctx, nil); err != nil {
			return err
		}
	}
}

// waitForRequiredOutput 在进程正常退出后复查最后一次写入，避免短视频在两次轮询间完成时误报失败。
func waitForRequiredOutput(ctx context.Context, waitCh <-chan error, timeout time.Duration, ready func() bool, missing, timedOut string) error {
	deadline := time.Now().Add(timeout)
	for !ready() {
		if time.Now().After(deadline) {
			return errors.New(timedOut)
		}
		if err := pollPlaybackReady(ctx, waitCh); err != nil {
			if !errors.Is(err, errPlaybackProcessExited) {
				return err
			}
			if !ready() {
				return errors.New(missing)
			}
			return nil
		}
	}
	return nil
}

// waitForFileOrProcessExit 等待播放列表写入。
func waitForFileOrProcessExit(ctx context.Context, path string, waitCh <-chan error, timeout time.Duration) error {
	// 播放列表还须由后续步骤校验首片引用。
	ready := func() bool { _, err := os.Stat(path); return err == nil }
	return waitForRequiredOutput(ctx, waitCh, timeout, ready, "transcoder exited before playlist was ready", "timed out waiting for stream output")
}

// waitForNonEmptyFileOrProcessExit 拒绝空的初始化文件或媒体片段。
func waitForNonEmptyFileOrProcessExit(ctx context.Context, path string, waitCh <-chan error, timeout time.Duration) error {
	// 文件已生成且有可读数据才可继续。
	ready := func() bool { info, err := os.Stat(path); return err == nil && info.Size() > 0 }
	return waitForRequiredOutput(ctx, waitCh, timeout, ready, "transcoder exited before stream file was populated", "timed out waiting for populated stream output")
}

// waitForPlaylistSegmentReference 确保首片已发布到播放列表。
func waitForPlaylistSegmentReference(ctx context.Context, playlistPath string, segmentName string, waitCh <-chan error, timeout time.Duration) error {
	// 每次重读原子替换后的列表。
	ready := func() bool { return playlistReferencesSegment(playlistPath, segmentName) }
	return waitForRequiredOutput(ctx, waitCh, timeout, ready, "transcoder exited before playlist referenced a segment", "timed out waiting for playlist segment reference")
}

func waitForPlaylistSegmentReferenceOptional(ctx context.Context, playlistPath string, segmentName string, waitCh <-chan error, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		if playlistReferencesSegment(playlistPath, segmentName) {
			return true, nil
		}
		select {
		case err := <-waitCh:
			if err == nil {
				return false, nil
			}
			return false, err
		default:
		}
		if ctx != nil {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			default:
			}
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		if err := pollPlaybackReady(ctx, waitCh); err != nil {
			if errors.Is(err, errPlaybackProcessExited) {
				return false, nil
			}
			return false, err
		}
	}
}

func playlistReferencesSegment(playlistPath string, segmentName string) bool {
	raw, err := os.ReadFile(playlistPath)
	if err != nil {
		return false
	}
	playlist := string(raw)
	return strings.Contains(playlist, "#EXTINF:") && strings.Contains(playlist, segmentName)
}

// startTranscodeSession 等待完整首片后交付硬编会话，让下载与后续编码并行；
// CPU 软件转码再等第二片，减少低吞吐机器起播后的缓冲耗尽。
func startTranscodeSession(
	ctx context.Context,
	cmdName string,
	movieID string,
	sessionID string,
	dir string,
	playlistPath string,
	profile transcodeProfile,
) (*sessionState, error) {
	runCtx, cancel := context.WithCancel(context.Background())
	cmd := executil.CommandContext(runCtx, cmdName, profile.Args...)
	cmd.Dir = dir
	stdout, stdoutErr := cmd.StdoutPipe()
	if stdoutErr != nil {
		cmd.Stdout = io.Discard
	}
	stdin, stdinErr := cmd.StdinPipe()
	var stderr lockedTailBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("%s start failed: %w", profile.Name, err)
	}

	state := &sessionState{
		session: Session{
			ID:               sessionID,
			MovieID:          movieID,
			PlaylistPath:     playlistPath,
			Directory:        dir,
			StartPositionSec: profile.TimelineOriginSec,
			ProfileName:      profile.Name,
			Kind:             profile.SessionKind,
			StartedAt:        time.Now().UTC(),
		},
		cancel:         cancel,
		cmd:            cmd,
		waitCh:         make(chan error, 1),
		done:           make(chan struct{}),
		lastAccessedAt: time.Now().UTC(),
		lastSeekKind:   sessionSeekKindForOrigin(profile.TimelineOriginSec),
	}
	if stdinErr == nil {
		state.stdin = stdin
	}
	ready := false
	defer func() {
		if !ready {
			stopSessionState(state)
		}
	}()
	if stdoutErr == nil {
		go consumeFFmpegProgress(stdout, func(parsed ffmpegProgress) {
			state.applyProgress(parsed)
			state.maybeThrottle()
		})
	}

	go func() {
		err := cmd.Wait()
		markSessionFinished(state, err)
		state.waitCh <- err
		// 后续首片和可选预缓冲检查也能观察到进程已经退出。
		close(state.waitCh)
		close(state.done)
	}()

	firstSegmentStarted := time.Now()
	if err := waitForFileOrProcessExit(ctx, playlistPath, state.waitCh, 12*time.Second); err != nil {
		cancel()
		stderrText := strings.TrimSpace(stderr.String())
		return nil, fmt.Errorf("%s session failed: %w: %s", profile.Name, err, stderrText)
	}
	initPath := filepath.Join(dir, hlsInitFilename)
	if err := waitForNonEmptyFileOrProcessExit(ctx, initPath, state.waitCh, 8*time.Second); err != nil {
		cancel()
		stderrText := strings.TrimSpace(stderr.String())
		return nil, fmt.Errorf("%s fMP4 init failed: %w: %s", profile.Name, err, stderrText)
	}
	firstSegmentPath := filepath.Join(dir, hlsFirstSegmentName)
	if err := waitForNonEmptyFileOrProcessExit(ctx, firstSegmentPath, state.waitCh, 8*time.Second); err != nil {
		cancel()
		stderrText := strings.TrimSpace(stderr.String())
		return nil, fmt.Errorf("%s first segment failed: %w: %s", profile.Name, err, stderrText)
	}
	if err := waitForPlaylistSegmentReference(ctx, playlistPath, filepath.Base(firstSegmentPath), state.waitCh, 8*time.Second); err != nil {
		cancel()
		stderrText := strings.TrimSpace(stderr.String())
		return nil, fmt.Errorf("%s playlist readiness failed: %w: %s", profile.Name, err, stderrText)
	}
	contracts.RecordPlaybackTiming(ctx, "first_segment", firstSegmentStarted)
	bufferStarted := time.Now()
	if profile.SessionKind == "transcode-hls" && profile.Name == "libx264" {
		if _, err := waitForPlaylistSegmentReferenceOptional(ctx, playlistPath, hlsSecondSegmentName, state.waitCh, hlsStartupTranscodeLeadTimeout); err != nil {
			cancel()
			stderrText := strings.TrimSpace(stderr.String())
			return nil, fmt.Errorf("%s startup buffer failed: %w: %s", profile.Name, err, stderrText)
		}
	}

	contracts.RecordPlaybackTiming(ctx, "prebuffer", bufferStarted)
	ready = true
	return state, nil
}

func buildTranscodeProfiles(cfg Config, sourcePath string, segmentPattern string, playlistPath string, options buildProfileOptions) []transcodeProfile {
	var specs []hwEncoderProfileSpec
	if cfg.HardwareDecode && normalizeHardwareEncoderProfileName(cfg.HardwareEncoder) != "libx264" {
		specs = hardwareEncoderSpecs()
	}
	return buildProfilesWithEncoders(cfg, sourcePath, segmentPattern, playlistPath, options, specs)
}

func buildProfilesWithEncoders(cfg Config, sourcePath, segmentPattern, playlistPath string, options buildProfileOptions, specs []hwEncoderProfileSpec) []transcodeProfile {
	allowBurst := ffmpegSupportsInitialBurst(cfg.FFmpegCommand)
	remuxInputPrefix := buildHLSInputPrefix(inputReadRateRemux, allowBurst)
	// Even if OS process control is unavailable, never leave a hardware encoder
	// unpaced. Suspension handles the client-relative high/low watermarks.
	transcodeInputPrefix := buildHLSInputPrefix(inputReadRateRemux, allowBurst)
	seekPlan := buildTranscodeSeekPlan(options)
	inputSeekArgs, accurateSeekArgs := seekPlan.InputArgs, seekPlan.AccurateArgs
	configuredPreference := normalizeHardwareEncoderProfileName(cfg.HardwareEncoder)

	hlsMuxerArgs := []string{
		"-f", "hls",
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", hlsInitFilename,
		"-hls_init_time", hlsInitialSegmentSeconds,
		"-hls_time", hlsTargetSegmentSeconds,
		"-hls_list_size", "0",
		"-hls_allow_cache", "0",
		"-hls_flags", "independent_segments+temp_file",
		"-hls_playlist_type", "event",
		"-start_number", "0",
		"-hls_segment_filename", segmentPattern,
		playlistPath,
	}
	transcodeHLSArgs := append([]string{
		"-fps_mode", "cfr",
		"-c:a", "aac",
		"-ac", "2",
		"-force_key_frames", "expr:gte(t,n_forced*2)",
	}, hlsMuxerArgs...)
	remuxHLSArgs := append([]string{
		"-c:v", "copy",
		"-c:a", "copy",
		// Mid-stream stream-copy starts keep their original timestamps, so force
		// the segment media timeline to begin at zero (= TimelineOriginSec).
		"-avoid_negative_ts", "make_zero",
		"-fflags", "+genpts",
		"-muxdelay", "0",
		"-muxpreload", "0",
	}, hlsMuxerArgs...)
	remuxInputPrefix = append(remuxInputPrefix, "-ignore_editlist", "1")

	remuxTimelineOrigin := 0.0
	remuxInputSeekArgs := []string(nil)
	if options.RemuxInputSeekSec != nil {
		remuxTimelineOrigin = *options.RemuxInputSeekSec
		if remuxTimelineOrigin > 0.001 {
			remuxInputSeekArgs = []string{"-ss", formatSeekOffset(remuxTimelineOrigin)}
		}
	}

	profiles := make([]transcodeProfile, 0, 4)
	if options.RemuxInputSeekSec != nil {
		profiles = append(profiles, transcodeProfile{
			Name:              "remux_copy",
			SessionKind:       "remux-hls",
			TimelineOriginSec: remuxTimelineOrigin,
			Args:              buildProfileArgs(remuxInputPrefix, remuxInputSeekArgs, sourcePath, nil, nil, remuxHLSArgs),
		})
	}
	if cfg.HardwareDecode && configuredPreference != "libx264" {
		for _, spec := range specs {
			if !encoderAllowed(options.EncoderAvailability, spec.Name) {
				continue
			}
			makeArgs := func(input, encoder []string) []string {
				prefix := append(append([]string{}, transcodeInputPrefix...), spec.DeviceArgs...)
				prefix = append(prefix, input...)
				return buildProfileArgs(prefix, inputSeekArgs, sourcePath, accurateSeekArgs, encoder, transcodeHLSArgs)
			}
			enc := append([]string{}, spec.EncoderArgs...)
			if spec.HardwareFilter != "" {
				enc = append(enc, "-vf", spec.HardwareFilter)
			} else {
				enc = append(enc, "-pix_fmt", "yuv420p")
			}
			profile := transcodeProfile{
				Name:              spec.Name,
				SessionKind:       "transcode-hls",
				TimelineOriginSec: seekPlan.TimelineOriginSec,
				Args:              makeArgs(spec.InputArgs, enc),
			}
			if spec.UploadFilter != "" {
				// Some Intel drivers support decoding and encoding but lack VPP. Let
				// FFmpeg transfer the decoded frames for NV12 conversion in that case.
				upload := append(append([]string{}, spec.EncoderArgs...), "-vf", spec.UploadFilter)
				if spec.TransferArgs != nil {
					profile.AlternateArgs = append(profile.AlternateArgs, makeArgs(spec.TransferArgs, upload))
				}
				// A codec unsupported by the GPU can still use its H.264 encoder.
				profile.AlternateArgs = append(profile.AlternateArgs, makeArgs(nil, upload))
			}
			profiles = append(profiles, profile)
		}
	}
	if configuredPreference != "" {
		options.PreferredProfile = configuredPreference
	}
	profiles = preferHardwareTranscodeProfile(profiles, options.PreferredProfile)

	softwarePrefix := buildHLSInputPrefix(inputReadRateSoftware, allowBurst)
	profiles = append(profiles, transcodeProfile{
		Name:              "libx264",
		SessionKind:       "transcode-hls",
		TimelineOriginSec: seekPlan.TimelineOriginSec,
		Args: buildProfileArgs(softwarePrefix, inputSeekArgs, sourcePath, accurateSeekArgs,
			[]string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-pix_fmt", "yuv420p"}, transcodeHLSArgs),
	})
	if configuredPreference == "libx264" {
		return []transcodeProfile{profiles[len(profiles)-1]}
	}
	return profiles
}

func preferHardwareTranscodeProfile(profiles []transcodeProfile, name string) []transcodeProfile {
	name = strings.TrimSpace(name)
	if name == "" || name == "libx264" || name == "remux_copy" {
		return profiles
	}
	start := 0
	if len(profiles) > 0 && profiles[0].SessionKind == "remux-hls" {
		start = 1
	}
	for idx := start; idx < len(profiles); idx++ {
		if profiles[idx].Name != name {
			continue
		}
		if idx > start {
			profiles[start], profiles[idx] = profiles[idx], profiles[start]
		}
		break
	}
	return profiles
}

// buildHLSInputPrefix 组装读取限速。6.1 及以上才附加初始突发，避免旧版 FFmpeg 拒绝参数。
func buildHLSInputPrefix(readRate string, allowInitialBurst bool) []string {
	prefix := []string{"-y", "-progress", "pipe:1"}
	if strings.TrimSpace(readRate) == "" {
		return prefix
	}
	prefix = append(prefix, "-readrate", readRate)
	if allowInitialBurst {
		prefix = append(prefix, "-readrate_initial_burst", inputReadRateInitialBurst)
	}
	return prefix
}

// buildProfileArgs assembles one ffmpeg command line shared by every profile:
// global+input options, input seek, the source, output-side precise seek,
// encoder options, and the HLS muxer options.
func buildProfileArgs(inputPrefix []string, inputSeekArgs []string, sourcePath string, accurateSeekArgs []string, encoderArgs []string, hlsArgs []string) []string {
	args := make([]string, 0, len(inputPrefix)+len(inputSeekArgs)+2+len(accurateSeekArgs)+len(encoderArgs)+len(hlsArgs))
	args = append(args, inputPrefix...)
	args = append(args, inputSeekArgs...)
	args = append(args, "-i", sourcePath)
	args = append(args, accurateSeekArgs...)
	args = append(args, encoderArgs...)
	args = append(args, hlsArgs...)
	return args
}

// probeRemuxStartKeyframe 只在可能无损复制的中段起播时探测关键帧。转码直接使用输入侧 -ss。
func probeRemuxStartKeyframe(ctx context.Context, cfg Config, sourcePath string, options StartHLSSessionOptions) *float64 {
	if !remuxCanUseProbedKeyframe(options) {
		return nil
	}
	return probeStartKeyframe(ctx, cfg, sourcePath, options.StartPositionSec)
}

// remuxCanUseProbedKeyframe 判断这次起播是否需要为 remux 找关键帧。
func remuxCanUseProbedKeyframe(options StartHLSSessionOptions) bool {
	if options.StartPositionSec <= 0.001 || !options.PreferRemux {
		return false
	}
	return canStreamCopyCodecsForHLS(options.SourceVideoCodec, options.SourceAudioCodec)
}

func probeStartKeyframe(ctx context.Context, cfg Config, sourcePath string, startPositionSec float64) *float64 {
	if startPositionSec <= 0.001 {
		return nil
	}
	keyframeSec, ok := probeKeyframeAtOrBeforeFunc(ctx, sourcePath, cfg.FFmpegCommand, startPositionSec, keyframeProbeWindowSec)
	if !ok {
		return nil
	}
	return &keyframeSec
}

func remuxSeekFromKeyframe(options StartHLSSessionOptions, keyframe *float64) *float64 {
	if !options.PreferRemux {
		return nil
	}
	if !canStreamCopyCodecsForHLS(options.SourceVideoCodec, options.SourceAudioCodec) {
		return nil
	}
	if options.StartPositionSec <= 0.001 {
		zero := 0.0
		return &zero
	}
	return keyframe
}

// resolveRemuxInputSeek decides whether a stream-copy session can serve this
// start request. Start-at-zero always can; mid-stream starts must align to the
// last keyframe at or before the requested position, otherwise transcode remains
// the fallback.
func resolveRemuxInputSeek(ctx context.Context, cfg Config, sourcePath string, options StartHLSSessionOptions) *float64 {
	return remuxSeekFromKeyframe(options, probeRemuxStartKeyframe(ctx, cfg, sourcePath, options))
}

func formatSeekOffset(startPositionSec float64) string {
	if startPositionSec <= 0 {
		return "0"
	}
	return fmt.Sprintf("%.3f", startPositionSec)
}

type seekPlan struct {
	RequestedStartSec float64
	TimelineOriginSec float64
	InputSeekSec      float64
	AccurateSeekSec   float64
	InputArgs         []string
	AccurateArgs      []string
}

func needsSlowTranscodeSeek(container string, sourcePath string) bool {
	name := strings.ToLower(strings.TrimSpace(container))
	if name == "" {
		name = strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(sourcePath))), ".")
	}
	switch name {
	case "avi", "wmv", "asf":
		return true
	default:
		return false
	}
}

func buildTranscodeSeekPlan(options buildProfileOptions) seekPlan {
	startPositionSec := options.StartPositionSec
	if startPositionSec <= 0 {
		return seekPlan{}
	}
	if needsSlowTranscodeSeek(options.SourceContainer, options.SourcePath) {
		return buildHybridSeekPlan(startPositionSec)
	}
	// 转码不跟随关键帧探测，输入侧 -ss 直接使用请求位置。
	return buildFastInputSeekPlan(startPositionSec, startPositionSec)
}

func buildFastInputSeekPlan(originSec float64, requestedSec float64) seekPlan {
	plan := seekPlan{
		RequestedStartSec: requestedSec,
		TimelineOriginSec: originSec,
	}
	if originSec > 0.001 {
		plan.InputSeekSec = originSec
		plan.InputArgs = []string{"-ss", formatSeekOffset(originSec)}
	}
	return plan
}

func buildHybridSeekPlan(startPositionSec float64) seekPlan {
	plan := seekPlan{}
	if startPositionSec <= 0 {
		return plan
	}

	const preciseSeekWindowSec = 2.0
	plan.RequestedStartSec = startPositionSec
	plan.TimelineOriginSec = startPositionSec
	plan.InputSeekSec = startPositionSec - preciseSeekWindowSec
	if plan.InputSeekSec < 0 {
		plan.InputSeekSec = 0
	}
	plan.AccurateSeekSec = startPositionSec - plan.InputSeekSec
	if plan.AccurateSeekSec < 0 {
		plan.AccurateSeekSec = 0
	}

	plan.InputArgs = []string{"-ss", formatSeekOffset(plan.InputSeekSec)}
	if plan.AccurateSeekSec > 0.001 {
		plan.AccurateArgs = []string{"-ss", formatSeekOffset(plan.AccurateSeekSec)}
	}
	return plan
}

func (m *Manager) cleanupExpiredSessions(now time.Time) []*sessionState {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	timeout := sessionIdleTimeout(m.cfg)
	if timeout <= 0 {
		return nil
	}

	staleStates := make([]*sessionState, 0)
	for existingID, state := range m.sessions {
		if now.Sub(state.lastAccessedOrStartedAt()) < timeout {
			continue
		}
		delete(m.sessions, existingID)
		m.archiveSessionStateLocked(state, "expired", now)
		staleStates = append(staleStates, state)
	}
	return staleStates
}

func (m *Manager) replaceSession(sessionID string, state *sessionState, profileName string) []*sessionState {
	m.mu.Lock()
	defer m.mu.Unlock()

	// A movie can be watched by several clients. Only its holder releases a
	// session, after the replacement has become playable (or on disconnect).
	staleStates := make([]*sessionState, 0)
	m.sessions[sessionID] = state
	if state.session.Kind == "transcode-hls" && profileName != "" && profileName != "libx264" {
		m.lastSuccessfulProfile = profileName
	}
	return staleStates
}

func (m *Manager) takeAllSessionsLocked() []*sessionState {
	m.mu.Lock()
	defer m.mu.Unlock()

	staleStates := make([]*sessionState, 0, len(m.sessions))
	for existingID, existingState := range m.sessions {
		delete(m.sessions, existingID)
		m.archiveSessionStateLocked(existingState, "closed", time.Now().UTC())
		staleStates = append(staleStates, existingState)
	}
	return staleStates
}

func stopSessionState(state *sessionState) {
	if state == nil {
		return
	}
	if state.releaseSlot != nil {
		defer state.releaseSlot()
	}
	state.mu.Lock()
	state.stopping = true
	if state.throttlePaused && state.cmd != nil && state.cmd.Process != nil {
		_ = setProcessPaused(state.cmd.Process, false)
		state.throttlePaused = false
	}
	stdin := state.stdin
	state.stdin = nil
	state.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if state.cancel != nil {
		state.cancel()
	}
	if state.waitCh == nil {
		if state.cmd != nil && state.cmd.Process != nil {
			_ = state.cmd.Process.Kill()
		}
		_ = os.RemoveAll(state.session.Directory)
		return
	}
	if state.done != nil {
		<-state.done
		_ = os.RemoveAll(state.session.Directory)
		return
	}
	select {
	case <-state.waitCh:
	case <-time.After(1500 * time.Millisecond):
		if state.cmd != nil && state.cmd.Process != nil {
			_ = state.cmd.Process.Kill()
		}
		select {
		case <-state.waitCh:
		case <-time.After(1500 * time.Millisecond):
		}
	}
	_ = os.RemoveAll(state.session.Directory)
}

func (s *sessionState) touchAt(now time.Time) {
	if s == nil {
		return
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	s.mu.Lock()
	s.lastAccessedAt = now
	s.mu.Unlock()
}

func (s *sessionState) applyProgress(parsed ffmpegProgress) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if parsed.HasSpeed {
		s.encoderSpeed = formatEncoderSpeed(parsed.Speed)
	}
	if parsed.HasOutTime {
		s.writtenDurationSec = parsed.OutTimeSec
	}
}

func noteRequestedHLSFile(state *sessionState, name string) {
	if state == nil {
		return
	}
	raw, err := os.ReadFile(state.session.PlaylistPath)
	if err != nil {
		return
	}
	mediaSec, ok := mediaTimeFromPlaylist(string(raw), name)
	if !ok {
		return
	}
	state.mu.Lock()
	if mediaSec > state.lastRequestedSec {
		state.lastRequestedSec = mediaSec
	}
	state.mu.Unlock()
}

func (s *sessionState) maybeThrottle() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping || !s.finishedAt.IsZero() || s.throttleUnavailable || s.cmd == nil || s.cmd.Process == nil {
		return
	}
	action := nextThrottleAction(s.throttlePaused, s.writtenDurationSec, s.lastRequestedSec, throttlePauseLeadSec, throttleResumeLeadSec)
	if action == throttleNone {
		return
	}
	if err := setProcessPaused(s.cmd.Process, action == throttlePause); err != nil {
		// Keep the known state. Readrate remains the bounded fallback if pause
		// is unsupported; a failed resume is retried on subsequent requests.
		if action == throttlePause {
			s.throttleUnavailable = true
		}
		return
	}
	s.throttlePaused = action == throttlePause
}

func (s *sessionState) markFinishedAt(now time.Time, err error) {
	if s == nil {
		return
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	s.mu.Lock()
	s.finishedAt = now
	if err != nil {
		s.lastError = err.Error()
	}
	s.mu.Unlock()
}

func (s *sessionState) lastAccessedOrStartedAt() time.Time {
	if s == nil {
		return time.Time{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.lastAccessedAt.IsZero() {
		return s.lastAccessedAt
	}
	return s.session.StartedAt
}

func (s *sessionState) snapshot(timeout time.Duration) SessionSnapshot {
	if s == nil {
		return SessionSnapshot{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	lastAccessedAt := s.lastAccessedAt
	if lastAccessedAt.IsZero() {
		lastAccessedAt = s.session.StartedAt
	}
	snapshot := SessionSnapshot{
		Session:            s.session,
		LastAccessedAt:     lastAccessedAt,
		FinishedAt:         s.finishedAt,
		State:              "running",
		LastError:          strings.TrimSpace(s.lastError),
		EncoderSpeed:       s.encoderSpeed,
		WrittenDurationSec: s.writtenDurationSec,
		LastSeekKind:       s.lastSeekKind,
	}
	if timeout > 0 {
		snapshot.ExpiresAt = lastAccessedAt.Add(timeout)
	}
	if !s.finishedAt.IsZero() {
		snapshot.State = "finished"
	}
	if snapshot.LastError != "" {
		snapshot.State = "failed"
	}
	return snapshot
}

func touchSession(state *sessionState) {
	if state == nil {
		return
	}
	state.touchAt(time.Now().UTC())
}

func markSessionFinished(state *sessionState, err error) {
	if state == nil {
		return
	}
	state.markFinishedAt(time.Now().UTC(), err)
}

func buildSessionSnapshot(state *sessionState, timeout time.Duration) SessionSnapshot {
	return state.snapshot(timeout)
}

func (m *Manager) archiveSessionStateLocked(state *sessionState, terminalState string, finishedAt time.Time) {
	if m == nil || state == nil {
		return
	}
	snapshot := buildSessionSnapshot(state, sessionIdleTimeout(m.cfg))
	snapshot = finalizeArchivedSnapshot(snapshot, terminalState, finishedAt)
	m.recentSnapshots = append(m.recentSnapshots, snapshot)
	slices.SortFunc(m.recentSnapshots, func(a, b SessionSnapshot) int {
		switch {
		case a.Session.StartedAt.After(b.Session.StartedAt):
			return -1
		case a.Session.StartedAt.Before(b.Session.StartedAt):
			return 1
		default:
			return 0
		}
	})
	m.recentSnapshots = compactSessionSnapshotsByID(m.recentSnapshots)
	if len(m.recentSnapshots) > recentSessionHistoryLimit {
		m.recentSnapshots = m.recentSnapshots[:recentSessionHistoryLimit]
	}
}

func finalizeArchivedSnapshot(snapshot SessionSnapshot, terminalState string, finishedAt time.Time) SessionSnapshot {
	if snapshot.FinishedAt.IsZero() {
		snapshot.FinishedAt = finishedAt
	}
	if snapshot.State == "failed" || snapshot.State == "finished" {
		return snapshot
	}
	if strings.TrimSpace(terminalState) != "" {
		snapshot.State = terminalState
	}
	return snapshot
}

func compactSessionSnapshotsByID(snapshots []SessionSnapshot) []SessionSnapshot {
	if len(snapshots) == 0 {
		return snapshots
	}
	compacted := make([]SessionSnapshot, 0, len(snapshots))
	seen := make(map[string]struct{}, len(snapshots))
	for _, snapshot := range snapshots {
		sessionID := strings.TrimSpace(snapshot.Session.ID)
		if sessionID == "" {
			continue
		}
		if _, ok := seen[sessionID]; ok {
			continue
		}
		seen[sessionID] = struct{}{}
		compacted = append(compacted, snapshot)
	}
	return compacted
}

func sessionIdleTimeout(cfg Config) time.Duration {
	if cfg.SessionIdleTimeout > 0 {
		return cfg.SessionIdleTimeout
	}
	return 3 * time.Minute
}

func sessionJanitorInterval(cfg Config) time.Duration {
	if cfg.SessionJanitorInterval > 0 {
		return cfg.SessionJanitorInterval
	}
	return 30 * time.Second
}

func (m *Manager) startJanitorLoop() {
	ctx, cancel := context.WithCancel(context.Background())
	m.janitorCancel = cancel
	interval := sessionJanitorInterval(m.cfg)
	go func() {
		defer close(m.janitorDone)
		// The janitor only reaps idle sessions; it does not participate in
		// session startup so playback requests stay on the hot path.
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for _, stale := range m.cleanupExpiredSessions(time.Now().UTC()) {
					stopSessionState(stale)
				}
			}
		}
	}()
}

func normalizeHardwareEncoderProfileName(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return ""
	case "amf", "h264_amf":
		return "h264_amf"
	case "vaapi", "h264_vaapi":
		return "h264_vaapi"
	case "qsv", "h264_qsv":
		return "h264_qsv"
	case "nvenc", "h264_nvenc":
		return "h264_nvenc"
	case "videotoolbox", "vt", "h264_videotoolbox":
		return "h264_videotoolbox"
	case "software", "libx264":
		return "libx264"
	default:
		return ""
	}
}

func canStreamCopyCodecsForHLS(videoCodec string, audioCodec string) bool {
	videoCodec = strings.ToLower(strings.TrimSpace(videoCodec))
	audioCodec = strings.ToLower(strings.TrimSpace(audioCodec))
	return videoCodec == "h264" && (audioCodec == "aac" || audioCodec == "mp3" || audioCodec == "ac3" || audioCodec == "eac3")
}

// UsesMovieSource 只读检查仍在服务的 HLS 会话，已归档快照不占用文件。
func (m *Manager) UsesMovieSource(path string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, state := range m.sessions {
		if state.sourcePath == path {
			return true
		}
	}
	return false
}
