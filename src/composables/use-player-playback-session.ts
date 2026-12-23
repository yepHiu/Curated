import { nextTick, ref, watch, type ComputedRef, type Ref } from "vue"
import type { RouteLocationNormalizedLoaded, Router } from "vue-router"
import { moviePlaybackAbsoluteUrl, resolveMoviePlaybackSourceUrl } from "@/api/playback-url"
import type { PlaybackDescriptorDTO } from "@/api/types"
import {
  clearActivePlaybackSession,
  updateActivePlaybackSession,
  type ActivePlaybackStatus,
} from "@/composables/use-active-playback-session"
import { pushAppToast } from "@/composables/use-app-toast"
import type { Movie } from "@/domain/movie/types"
import {
  buildHlsPlaybackConfig,
  canPlayHlsNatively,
  loadHlsLibrary,
  startHlsLoadingAtSessionOrigin,
  type HlsInstance,
} from "@/lib/hls-player"
import { resolvePlaybackCapabilities } from "@/lib/playback-capabilities"
import { getProgress, parseResumeSecondsFromQuery, saveProgress } from "@/lib/playback-progress-storage"
import {
  descriptorMatchesRequestedPlaybackTarget,
  isNearPlaybackEnd,
  resolveDescriptorPlaybackTargetSec,
  resolveHlsLocalSeekTargetSec,
  resolvePreferredPlaybackTargetSec,
} from "@/lib/playback-targets"
import type { createPlaybackWatchTimeTracker } from "@/lib/playback-watch-time-tracker"
import { recordMoviePlayed } from "@/lib/played-movies-storage"
import { canDirectPlaySource, createHlsRecoveryPolicy } from "@/lib/player-hls-recovery"
import {
  getMediaWrittenEndSec,
  hlsSeekReuseLeadSec,
  hlsStartupBufferOptions,
  isPrematureHlsEndedEvent,
  shouldReuseHlsSessionForSeek,
  waitForMediaWrittenEnd,
  waitForPlaybackBuffer,
} from "@/lib/player-hls-seek"
import {
  resetVideoElementPlaybackPipeline,
  shouldDeferPlaybackStartUntilCurrentData,
  shouldResetVideoElementBeforeModeAttach,
} from "@/lib/player-media-source"
import { shouldEnterSeekWaitingState } from "@/lib/player-playback-clock"
import {
  clampAbsolutePlaybackTarget as clampPlaybackTarget,
  getAbsolutePlaybackTimeSec,
  getPlaybackTimelineOffsetSec,
} from "@/lib/player-playback-timeline"
import type { LibraryService } from "@/services/contracts/library-service"

export type SessionPlaybackMode = "direct" | "hls"

type WatchTimeTracker = ReturnType<typeof createPlaybackWatchTimeTracker>

export interface UsePlayerPlaybackSessionOptions {
  libraryService: Pick<LibraryService, "getMoviePlayback" | "createPlaybackSession" | "deletePlaybackSession">
  route: RouteLocationNormalizedLoaded
  router: Router
  t: (key: string, params?: Record<string, unknown>) => string
  movie: ComputedRef<Movie>
  autoplay: ComputedRef<boolean>
  foreground: ComputedRef<boolean>
  selectedFileId: ComputedRef<string | undefined>
  videoRef: Ref<HTMLVideoElement | null>
  playbackSrc: Ref<string | null>
  playbackDescriptor: Ref<PlaybackDescriptorDTO | null>
  playbackError: Ref<string>
  isResolvingPlayback: Ref<boolean>
  isSwitchingPlaybackSession: Ref<boolean>
  isPlaybackWaiting: Ref<boolean>
  isPlaying: Ref<boolean>
  currentTime: Ref<number>
  playbackRate: Ref<number>
  watchTimeTracker: WatchTimeTracker
  formatClientError: (err: unknown, fallback: string) => string
  // Progress clock bridge
  duration: Ref<number>
  bufferedUntilSec: Ref<number>
  progressSliderValue: Ref<number[]>
  isScrubbingProgress: Ref<boolean>
  scrubPreviewTimeSec: Ref<number | null>
  optimisticSeekTargetSec: Ref<number | null>
  totalDurationSec: ComputedRef<number>
  resolveTotalDurationSec: (descriptor?: PlaybackDescriptorDTO | null, mediaDurationSec?: number) => number
  stopPlaybackClockSyncLoop: () => void
  resetPlaybackClockSyncSample: () => void
  syncBufferedRangeFromVideo: () => void
  clearOptimisticSeekIfSettled: (absoluteTimeSec?: number) => void
  markPlaybackReady: () => void
  // Stats & diagnostics bridge
  getEncoderSpeed: () => string
  markHlsSeekKind: (kind: "reuse" | "swap") => void
  detachHlsStats: () => void
  bindHlsStats: (
    player: HlsInstance,
    events?: Record<string, string>,
    bindOptions?: { onManifestParsed?: () => void },
  ) => void
  resetPlaybackStats: () => void
  refreshPlaybackStatsFromVideo: () => void
  startFpsTracking: () => void
  stopFpsTracking: () => void
  invalidateSessionDiagnosticsPoll: () => void
  hideDetailedStats: () => void
  // UI / feature bridges
  videoAspectRatio: Ref<number | undefined>
  syncVideoAspectRatio: () => void
  applyAudioToVideo: (video: HTMLVideoElement) => void
  closePlayerContextMenu: () => void
  clearIdleHideTimer: () => void
  showChrome: () => void
  showPlaybackFeedbackIfChromeHidden: (action: "play" | "pause") => void
  requestExitPictureInPictureFor: (video: HTMLVideoElement) => void
  setPipActive: (active: boolean) => void
  syncPipActiveFromDocument: () => void
  resetFrameStepper: () => void
  interruptFrameStepper: () => void
  resetCuratedForSourceChange: () => void
  loadCuratedFrameMarkers: () => Promise<void>
  cancelCuratedPress: () => void
  finishClipRecordingIfActive: () => void
  // Playlist auto-advance bridge
  playlistAutoAdvance: Ref<boolean>
  playlistActive: ComputedRef<boolean>
  playlistNextId: ComputedRef<string | undefined>
  openMoviePart: (fileId: string) => Promise<void> | void
  openPlaylistMovie: (movieId: string) => Promise<void> | void
}

const PROGRESS_SAVE_INTERVAL_MS = 4000
const AUTO_ADVANCE_MIN_ELAPSED_MS = 2000

export function usePlayerPlaybackSession(options: UsePlayerPlaybackSessionOptions) {
  /** 每条片源只尝试一次入口自动播放，避免 canplay 重复触发 */
  const autoplayConsumedForMovieId = ref<string | null>(null)
  /** 每条片源只应用一次 URL / 本地续播 seek，避免重复跳转 */
  const resumeAppliedForMovieId = ref<string | null>(null)

  let hlsInstance: HlsInstance | null = null
  let lastProgressSaveAt = 0
  let moviePlaybackStartedAtMs = 0
  let restartedFromNearEnd = false
  let playbackLoadSeq = 0
  let playbackRequest: AbortController | null = null
  let playbackDisposed = false
  let sourceAttachSeq = 0
  let hlsWindowWaitGeneration = 0
  let hlsDirectFallbackInFlight = false
  const hlsRecovery = createHlsRecoveryPolicy()
  let hlsRecoveryInFlight = false
  let hlsRecoveryTimer: ReturnType<typeof setTimeout> | undefined
  let sessionUnavailable = false
  let playbackFallbackNoticeKey = ""
  const playbackSessionCleanupIds = new Set<string>()
  let playbackRollback: { descriptor: PlaybackDescriptorDTO; position: number; resume: boolean } | null = null
  let resumePlaybackWhenReady = false
  let hlsStartupBufferPending = false
  let lastAppliedPlaybackMode: SessionPlaybackMode | undefined
  let suppressPlaybackPublication = false

  function beginPlaybackRequest() {
    playbackRequest?.abort()
    playbackRequest = new AbortController()
    return { seq: ++playbackLoadSeq, signal: playbackRequest.signal }
  }

  function playbackTimelineOffsetSec(
    descriptor: PlaybackDescriptorDTO | null = options.playbackDescriptor.value,
  ): number {
    return getPlaybackTimelineOffsetSec(descriptor)
  }

  function getAbsolutePlaybackTime(
    localTimeSec: number = Number(options.videoRef.value?.currentTime ?? 0),
    descriptor: PlaybackDescriptorDTO | null = options.playbackDescriptor.value,
  ): number {
    return getAbsolutePlaybackTimeSec(localTimeSec, descriptor)
  }

  function clampAbsolutePlaybackTarget(targetSec: number): number {
    return clampPlaybackTarget(targetSec, options.totalDurationSec.value)
  }

  async function releasePlaybackSession(sessionId?: string) {
    const id = sessionId?.trim()
    if (!id) return
    try {
      await options.libraryService.deletePlaybackSession(id)
    } catch {
      // ignore session cleanup failures
    }
  }

  function schedulePlaybackSessionCleanup(sessionId?: string) {
    const id = sessionId?.trim()
    if (!id) return
    playbackSessionCleanupIds.add(id)
  }

  function flushScheduledPlaybackSessionCleanup() {
    for (const id of playbackSessionCleanupIds) void releasePlaybackSession(id)
    playbackSessionCleanupIds.clear()
  }

  function resolveActivePlaybackStatus(statusOverride?: ActivePlaybackStatus): ActivePlaybackStatus {
    if (statusOverride) return statusOverride
    if (options.playbackError.value) return "error"
    if (options.isPlaybackWaiting.value) return "waiting"
    return options.isPlaying.value ? "playing" : "paused"
  }

  /** 发布可续播进度；宿主已停止后不得用卸载事件重新生成入口。 */
  function publishActivePlaybackSession(statusOverride?: ActivePlaybackStatus) {
    if (suppressPlaybackPublication) return
    const movie = options.movie.value
    const movieId = movie.id.trim()
    if (!movieId || !options.playbackSrc.value) return
    updateActivePlaybackSession({
      movieId,
      title: movie.title || movie.code || movieId,
      positionSec: options.currentTime.value,
      durationSec: options.resolveTotalDurationSec(options.playbackDescriptor.value, options.duration.value),
      status: resolveActivePlaybackStatus(statusOverride),
      routeQuery: {
        ...options.route.query,
        ...(options.selectedFileId.value ? { fileId: options.selectedFileId.value } : {}),
      },
      routeHash: options.route.hash,
      posterUrl: movie.thumbUrl ?? movie.coverUrl,
    })
  }

  function stopCurrentVideoPlaybackPipeline(): boolean {
    const v = options.videoRef.value
    if (!v) return false
    resetVideoElementPlaybackPipeline(v)
    options.requestExitPictureInPictureFor(v)
    options.setPipActive(false)
    return true
  }

  async function destroyHlsInstance() {
    options.detachHlsStats()
    if (hlsInstance) {
      hlsInstance.destroy()
      hlsInstance = null
    }
  }

  function applyPlaybackRateToVideo() {
    const v = options.videoRef.value
    if (!v) return
    const nextRate =
      Number.isFinite(options.playbackRate.value) && options.playbackRate.value > 0
        ? options.playbackRate.value
        : 1
    v.defaultPlaybackRate = nextRate
    v.playbackRate = nextRate
  }

  function stripAutoplayFromRoute() {
    if (!options.foreground.value) return
    if (options.route.query.autoplay !== "1") return
    const nextQuery = { ...options.route.query }
    delete nextQuery.autoplay
    void options.router.replace({
      name: "player",
      params: { id: options.movie.value.id },
      query: nextQuery,
      hash: options.route.hash,
    })
  }

  /** 清除已消费的续播参数，后台完成加载不能把用户导航回播放器。 */
  function stripTFromRoute() {
    if (!options.foreground.value) return
    if (options.route.query.t === undefined || options.route.query.t === null || options.route.query.t === "") {
      return
    }
    const nextQuery = { ...options.route.query }
    delete nextQuery.t
    void options.router.replace({
      name: "player",
      params: { id: options.movie.value.id },
      query: nextQuery,
      hash: options.route.hash,
    })
  }

  /** 将实际播放位置保存到当前文件，并刷新作品历史。 */
  function flushPlaybackProgress() {
    const v = options.videoRef.value
    if (!v || !options.playbackSrc.value) return
    const durRaw = options.resolveTotalDurationSec(
      options.playbackDescriptor.value,
      Number.isFinite(v.duration) ? v.duration : 0,
    )
    const dur = Number.isFinite(durRaw) && durRaw > 0 ? durRaw : 0
    const pos = getAbsolutePlaybackTime()
    if (!Number.isFinite(pos) || pos < 0) return
    saveProgress(options.movie.value.id, pos, dur, options.selectedFileId.value)
    recordMoviePlayed(options.movie.value.id)
    void options.watchTimeTracker.flush(pos).catch(() => {
      // Best effort: progress save should not be blocked by analytics sync.
    })
    publishActivePlaybackSession()
  }

  /** 按自动播放或换流恢复请求起播，使用实际编码档选择有界的连续缓冲等待。 */
  async function tryStartPlaybackIfRequested(): Promise<boolean> {
    const v = options.videoRef.value
    if (!v || !options.playbackSrc.value) return false

    const movieId = options.movie.value.id
    const shouldHandleRouteAutoplay =
      options.autoplay.value && autoplayConsumedForMovieId.value !== movieId
    const shouldResumePlayback = resumePlaybackWhenReady
    if (!shouldHandleRouteAutoplay && !shouldResumePlayback) {
      return false
    }

    const playbackMode: SessionPlaybackMode = options.playbackDescriptor.value?.mode === "hls" ? "hls" : "direct"
    if (
      shouldDeferPlaybackStartUntilCurrentData({
        readyState: v.readyState,
        haveCurrentData: HTMLMediaElement.HAVE_CURRENT_DATA,
        playbackMode,
        resumeRequested: shouldResumePlayback,
      })
    ) {
      options.isPlaybackWaiting.value = true
      return false
    }

    if (shouldHandleRouteAutoplay) {
      autoplayConsumedForMovieId.value = movieId
    }
    resumePlaybackWhenReady = false
    options.playbackError.value = ""

    if (playbackMode === "hls" && hlsStartupBufferPending) {
      const waitGen = hlsWindowWaitGeneration
      options.isPlaybackWaiting.value = true
      const startupBuffer = hlsStartupBufferOptions(options.playbackDescriptor.value?.transcodeProfile)
      await waitForPlaybackBuffer(v, startupBuffer.seconds, {
        timeoutMs: startupBuffer.timeoutMs,
        remainingSec: Math.max(0, options.totalDurationSec.value - getAbsolutePlaybackTime()),
        // 换片、换流或卸载后丢弃本轮缓冲等待，避免旧请求触发起播。
        isAborted: () => waitGen !== hlsWindowWaitGeneration || options.videoRef.value !== v,
      })
      if (waitGen !== hlsWindowWaitGeneration || options.videoRef.value !== v || !options.playbackSrc.value) {
        resumePlaybackWhenReady = shouldResumePlayback
        if (shouldHandleRouteAutoplay) {
          autoplayConsumedForMovieId.value = null
        }
        return false
      }
      hlsStartupBufferPending = false
    }

    try {
      await v.play()
      if (shouldHandleRouteAutoplay) {
        stripAutoplayFromRoute()
      }
      return true
    } catch {
      if (shouldResumePlayback) {
        resumePlaybackWhenReady = true
      }
      if (shouldHandleRouteAutoplay) {
        autoplayConsumedForMovieId.value = null
      }
      if (v.readyState < HTMLMediaElement.HAVE_FUTURE_DATA) {
        options.isPlaybackWaiting.value = true
        return false
      }
      options.playbackError.value = shouldHandleRouteAutoplay
        ? options.t("player.autoplayBlocked")
        : options.t("player.playStartError")
      return false
    }
  }

  /** 为相同文件回退直连，释放旧 HLS 资源。 */
  async function fallbackHlsToDirect(reason?: string) {
    if (hlsDirectFallbackInFlight) return
    const current = options.playbackDescriptor.value
    const movieId = options.movie.value.id.trim()
    if (!current || current.mode !== "hls" || !movieId) return
    if (
      !canDirectPlaySource(current, resolvePlaybackCapabilities().mp4VideoCodecs) ||
      current.reasonCode === "source_timestamps_unstable"
    ) {
      options.isPlaybackWaiting.value = false
      options.playbackError.value = options.t("player.decodeError")
      return
    }

    hlsDirectFallbackInFlight = true
    try {
      options.bufferedUntilSec.value = 0
      options.markPlaybackReady()
      const absolutePositionSec = getAbsolutePlaybackTime()
      const shouldResumePlayback = options.isPlaying.value && !options.videoRef.value?.paused
      const fallbackUrl = moviePlaybackAbsoluteUrl(movieId, options.selectedFileId.value)
      await destroyHlsInstance()
      schedulePlaybackSessionCleanup(current.sessionId)
      resumeAppliedForMovieId.value = null
      if (shouldResumePlayback) {
        resumePlaybackWhenReady = true
      }
      options.playbackDescriptor.value = {
        ...current,
        mode: "direct",
        sessionId: undefined,
        url: fallbackUrl,
        mimeType: current.fileName?.toLowerCase().endsWith(".webm") ? "video/webm" : "video/mp4",
        startPositionSec: undefined,
        resumePositionSec: absolutePositionSec,
        canDirectPlay: true,
        reason: reason?.trim() || "hls fallback to direct playback",
      }
      options.playbackSrc.value = fallbackUrl
      options.currentTime.value = absolutePositionSec
      options.playbackError.value = ""
      pushAppToast(reason?.trim() || options.t("player.hlsFallbackToDirect"), {
        variant: "warning",
        durationMs: 5200,
      })
    } finally {
      hlsDirectFallbackInFlight = false
    }
  }

  function restorePreviousPlayback(): boolean {
    const previous = playbackRollback
    if (!previous || playbackDisposed) return false
    playbackRollback = null
    clearTimeout(hlsRecoveryTimer)
    beginPlaybackRequest()
    hlsWindowWaitGeneration += 1
    const failedId = options.playbackDescriptor.value?.sessionId
    if (previous.descriptor.sessionId) playbackSessionCleanupIds.delete(previous.descriptor.sessionId)
    options.playbackDescriptor.value = { ...previous.descriptor, resumePositionSec: previous.position }
    options.playbackSrc.value = resolveMoviePlaybackSourceUrl(options.movie.value.id, previous.descriptor.url)
    resumeAppliedForMovieId.value = null
    resumePlaybackWhenReady = previous.resume
    options.currentTime.value = previous.position
    options.optimisticSeekTargetSec.value = null
    options.isResolvingPlayback.value = false
    options.isSwitchingPlaybackSession.value = false
    options.playbackError.value = ""
    if (failedId !== previous.descriptor.sessionId) void releasePlaybackSession(failedId)
    pushAppToast(options.t("player.errGeneric"), { variant: "warning" })
    return true
  }

  async function seekToAbsolutePlaybackTime(
    targetSec: number,
    seekOptions: {
      forceSessionSwap?: boolean
      resumeAfterSwap?: boolean
      previousDisplayedTimeSec?: number
    } = {},
  ) {
    const v = options.videoRef.value
    const descriptor = options.playbackDescriptor.value
    if (!v || !descriptor || !options.playbackSrc.value) return

    const { seq, signal } = beginPlaybackRequest()
    options.isResolvingPlayback.value = false
    options.isSwitchingPlaybackSession.value = false

    const clampedTarget = clampAbsolutePlaybackTarget(targetSec)
    options.isPlaybackWaiting.value = shouldEnterSeekWaitingState(descriptor.mode)
    if (descriptor.mode !== "hls") {
      v.currentTime = clampedTarget
      options.currentTime.value = clampedTarget
      if (seekOptions.resumeAfterSwap) {
        resumePlaybackWhenReady = true
        void tryStartPlaybackIfRequested()
      }
      return
    }

    const localTarget = clampedTarget - playbackTimelineOffsetSec(descriptor)
    const writtenEnd = getMediaWrittenEndSec(v)
    const waitGen = ++hlsWindowWaitGeneration
    const shouldResumePlayback =
      seekOptions.resumeAfterSwap || resumePlaybackWhenReady || (options.isPlaying.value && !v.paused)
    if (
      shouldReuseHlsSessionForSeek({
        forceSessionSwap: seekOptions.forceSessionSwap,
        localTargetSec: localTarget,
        writtenEndSec: writtenEnd,
        reuseLeadSec: hlsSeekReuseLeadSec(descriptor.sessionKind),
        encoderSpeed: options.getEncoderSpeed(),
      })
    ) {
      if (localTarget > writtenEnd + 0.25) {
        if (shouldResumePlayback) {
          resumePlaybackWhenReady = true
          v.pause()
        }
        const caughtUp = await waitForMediaWrittenEnd(v, localTarget, {
          isAborted: () => waitGen !== hlsWindowWaitGeneration,
        })
        if (waitGen !== hlsWindowWaitGeneration) return
        if (caughtUp && options.videoRef.value === v) {
          v.currentTime = localTarget
          options.currentTime.value = clampedTarget
          options.markHlsSeekKind("reuse")
          if (shouldResumePlayback) {
            resumePlaybackWhenReady = true
            void tryStartPlaybackIfRequested()
          }
          return
        }
      } else {
        v.currentTime = localTarget
        options.currentTime.value = clampedTarget
        options.markHlsSeekKind("reuse")
        return
      }
    }

    const movieId = options.movie.value.id.trim()
    if (!movieId) return
    const previousSessionId = descriptor.sessionId
    options.isResolvingPlayback.value = true
    options.isSwitchingPlaybackSession.value = true
    options.playbackError.value = ""

    try {
      options.markHlsSeekKind("swap")
      const nextDescriptor = await options.libraryService.createPlaybackSession(
        movieId,
        "hls",
        clampedTarget,
        signal,
        options.selectedFileId.value,
      )
      if (!nextDescriptor) return
      if (movieId !== options.movie.value.id.trim() || seq !== playbackLoadSeq) {
        if (nextDescriptor.sessionId) {
          await releasePlaybackSession(nextDescriptor.sessionId)
        }
        return
      }

      if (shouldResumePlayback) {
        resumePlaybackWhenReady = true
      }
      resumeAppliedForMovieId.value = null
      playbackRollback = {
        descriptor,
        position: seekOptions.previousDisplayedTimeSec ?? getAbsolutePlaybackTime(),
        resume: Boolean(shouldResumePlayback),
      }
      schedulePlaybackSessionCleanup(previousSessionId)
      options.playbackDescriptor.value = nextDescriptor
      options.playbackSrc.value = resolveMoviePlaybackSourceUrl(movieId, nextDescriptor.url)
      options.currentTime.value = clampedTarget
      options.progressSliderValue.value = [clampedTarget]
    } catch (err) {
      if (seq === playbackLoadSeq) {
        options.optimisticSeekTargetSec.value = null
        options.isPlaybackWaiting.value = false
        if (seekOptions.previousDisplayedTimeSec != null && Number.isFinite(seekOptions.previousDisplayedTimeSec)) {
          options.currentTime.value = clampAbsolutePlaybackTarget(seekOptions.previousDisplayedTimeSec)
          options.progressSliderValue.value = [options.currentTime.value]
        }
        pushAppToast(options.formatClientError(err, options.t("player.errGeneric")), {
          variant: "destructive",
        })
      }
    } finally {
      if (seq === playbackLoadSeq) {
        options.isResolvingPlayback.value = false
        options.isSwitchingPlaybackSession.value = false
      }
    }
  }

  async function recoverHlsPlayback(type: string) {
    const descriptor = options.playbackDescriptor.value
    const v = options.videoRef.value
    if (playbackDisposed || hlsRecoveryInFlight || descriptor?.mode !== "hls" || !v) return
    const action = hlsRecovery.next(type)
    clearTimeout(hlsRecoveryTimer)
    if (action === "failed") {
      options.isPlaybackWaiting.value = false
      options.playbackError.value = options.t("player.playStartError")
      resumePlaybackWhenReady = false
      v.pause()
      return
    }
    hlsRecoveryInFlight = true
    const movieId = options.movie.value.id
    const shouldResume = resumePlaybackWhenReady || options.isPlaying.value || !v.paused
    options.playbackError.value = ""
    options.isPlaybackWaiting.value = true
    resumePlaybackWhenReady = shouldResume
    try {
      if (action === "network" && hlsInstance?.startLoad) {
        hlsInstance.startLoad(v.currentTime)
      } else if (action === "media" && hlsInstance?.recoverMediaError) {
        hlsInstance.recoverMediaError()
      } else {
        if (action !== "session") hlsRecovery.next("session")
        const pending = seekToAbsolutePlaybackTime(getAbsolutePlaybackTime(), {
          forceSessionSwap: true,
          resumeAfterSwap: shouldResume,
        })
        const requestSeq = playbackLoadSeq
        await pending
        if (playbackDisposed || movieId !== options.movie.value.id || requestSeq !== playbackLoadSeq) return
        if (options.playbackDescriptor.value?.sessionId === descriptor.sessionId) {
          options.playbackError.value = options.t("player.playStartError")
          options.isPlaybackWaiting.value = false
          return
        }
        // An expired session cannot be used for rollback.
        playbackRollback = null
        sessionUnavailable = false
      }
      const sessionId = options.playbackDescriptor.value?.sessionId
      hlsRecoveryTimer = setTimeout(() => {
        if (!playbackDisposed && options.playbackDescriptor.value?.sessionId === sessionId) {
          void recoverHlsPlayback("session")
        }
      }, 8000)
    } catch {
      if (!playbackDisposed && movieId === options.movie.value.id) {
        options.playbackError.value = options.t("player.playStartError")
        options.isPlaybackWaiting.value = false
      }
    } finally {
      hlsRecoveryInFlight = false
    }
  }

  async function syncVideoSource() {
    const attachSeq = ++sourceAttachSeq
    const src = options.playbackSrc.value?.trim() ?? ""
    const mode = options.playbackDescriptor.value?.mode ?? "direct"
    const previousMode = lastAppliedPlaybackMode
    if (!src) {
      stopCurrentVideoPlaybackPipeline()
      await destroyHlsInstance()
      lastAppliedPlaybackMode = undefined
      return
    }
    await destroyHlsInstance()
    await nextTick()
    if (playbackDisposed || attachSeq !== sourceAttachSeq) return
    const v = options.videoRef.value
    if (!v) return
    if (mode === "direct" && options.playbackDescriptor.value?.canDirectPlay === false) {
      options.playbackError.value = options.t("player.decodeError")
    }
    if (mode === "hls") {
      hlsStartupBufferPending = true
      if (shouldResetVideoElementBeforeModeAttach(previousMode, "hls")) {
        resetVideoElementPlaybackPipeline(v)
      }
      if (canPlayHlsNatively(v)) {
        v.src = src
        applyPlaybackRateToVideo()
        lastAppliedPlaybackMode = "hls"
        options.refreshPlaybackStatsFromVideo()
        void tryStartPlaybackIfRequested()
        return
      }
      try {
        const Hls = await loadHlsLibrary()
        if (
          playbackDisposed ||
          attachSeq !== sourceAttachSeq ||
          options.playbackSrc.value !== src ||
          options.videoRef.value !== v ||
          options.playbackDescriptor.value?.mode !== "hls"
        ) {
          return
        }
        if (!Hls.isSupported()) {
          await fallbackHlsToDirect("hls.js unsupported in this browser")
          return
        }
        const player = new Hls(buildHlsPlaybackConfig())
        options.bindHlsStats(player, Hls.Events, {
          onManifestParsed: () => {
            if (options.videoRef.value !== v || options.playbackDescriptor.value?.mode !== "hls") return
            startHlsLoadingAtSessionOrigin(player)
            void tryStartPlaybackIfRequested()
          },
        })
        player.loadSource(src)
        player.attachMedia(v)
        hlsInstance = player
        lastAppliedPlaybackMode = "hls"
        return
      } catch {
        await fallbackHlsToDirect("failed to initialize hls.js")
        return
      }
    }
    v.src = src
    applyPlaybackRateToVideo()
    lastAppliedPlaybackMode = "direct"
    options.refreshPlaybackStatsFromVideo()
  }

  /** 解析当前文件并恢复其进度，忽略被替换的播放请求。 */
  async function loadPlayback() {
    const { seq, signal } = beginPlaybackRequest()
    hlsWindowWaitGeneration += 1
    const movieId = options.movie.value.id.trim()
    if (!movieId) {
      if (seq === playbackLoadSeq) {
        options.isResolvingPlayback.value = false
      }
      options.playbackDescriptor.value = null
      options.playbackSrc.value = null
      return
    }
    try {
      const requestedStartSec = parseResumeSecondsFromQuery(options.route.query.t)
      let descriptor = await options.libraryService.getMoviePlayback(movieId, {
        fileId: options.selectedFileId.value,
        startPositionSec: requestedStartSec,
        signal,
      })
      if (playbackDisposed || seq !== playbackLoadSeq) {
        await releasePlaybackSession(descriptor?.sessionId)
        return
      }
      const storedProgress = getProgress(movieId, descriptor?.fileId ?? options.selectedFileId.value)
      const durationHint = descriptor?.durationSec ?? storedProgress?.durationSec ?? 0
      const preferredStartSec = resolvePreferredPlaybackTargetSec(
        requestedStartSec,
        descriptor,
        storedProgress?.positionSec,
        durationHint,
      )
      if (descriptor?.mode === "hls") {
        const descriptorTarget = resolveDescriptorPlaybackTargetSec(descriptor)
        const wantsStartSec = preferredStartSec ?? 0
        const needsReseek =
          preferredStartSec !== undefined
            ? !descriptorMatchesRequestedPlaybackTarget(preferredStartSec, descriptor)
            : isNearPlaybackEnd(descriptorTarget, durationHint)
        if (needsReseek) {
          const reseekedDescriptor = await options.libraryService.createPlaybackSession(
            movieId,
            "hls",
            Math.max(0, wantsStartSec),
            signal,
            descriptor?.fileId ?? options.selectedFileId.value,
          )
          if (descriptor.sessionId) {
            await releasePlaybackSession(descriptor.sessionId)
          }
          descriptor = reseekedDescriptor
        }
      }
      if (movieId !== options.movie.value.id.trim() || seq !== playbackLoadSeq) {
        if (descriptor?.sessionId) {
          await releasePlaybackSession(descriptor.sessionId)
        }
        return
      }
      options.playbackDescriptor.value = descriptor
      void options.loadCuratedFrameMarkers()
      options.playbackSrc.value = descriptor ? resolveMoviePlaybackSourceUrl(movieId, descriptor.url) : null
      options.duration.value = options.resolveTotalDurationSec(descriptor, 0)
      options.currentTime.value = playbackTimelineOffsetSec(descriptor)
      publishActivePlaybackSession("paused")
      const fallbackReason = descriptor?.reason?.trim() || ""
      const fallbackKey = `${movieId}:${descriptor?.mode ?? ""}:${fallbackReason}`
      if (
        fallbackReason &&
        descriptor?.mode === "direct" &&
        fallbackReason.toLowerCase().includes("fell back to direct playback") &&
        playbackFallbackNoticeKey !== fallbackKey
      ) {
        playbackFallbackNoticeKey = fallbackKey
        pushAppToast(fallbackReason, { variant: "warning", durationMs: 5200 })
      }
    } catch {
      if (movieId !== options.movie.value.id.trim() || seq !== playbackLoadSeq) {
        return
      }
      options.playbackDescriptor.value = null
      options.playbackSrc.value = null
      options.playbackError.value = options.t("player.errGeneric")
    } finally {
      if (seq === playbackLoadSeq) {
        options.isResolvingPlayback.value = false
      }
    }
  }

  function syncSrc() {
    clearTimeout(hlsRecoveryTimer)
    hlsRecovery.reset()
    hlsRecoveryInFlight = false
    sessionUnavailable = false
    playbackRollback = null
    options.stopPlaybackClockSyncLoop()
    options.resetPlaybackClockSyncSample()
    flushScheduledPlaybackSessionCleanup()
    void releasePlaybackSession(options.playbackDescriptor.value?.sessionId)
    options.playbackError.value = ""
    options.isResolvingPlayback.value = true
    options.isPlaybackWaiting.value = false
    options.optimisticSeekTargetSec.value = null
    options.currentTime.value = 0
    options.duration.value = 0
    options.bufferedUntilSec.value = 0
    options.progressSliderValue.value = [0]
    options.isScrubbingProgress.value = false
    options.scrubPreviewTimeSec.value = null
    options.playbackDescriptor.value = null
    options.playbackSrc.value = null
    void loadPlayback()
  }

  async function terminateActiveHlsPlaybackSession(reason?: string) {
    const descriptor = options.playbackDescriptor.value
    const sessionId = descriptor?.sessionId?.trim()
    if (!descriptor || descriptor.mode !== "hls" || !sessionId) return

    await destroyHlsInstance()
    options.markPlaybackReady()
    if (options.playbackDescriptor.value?.sessionId === sessionId) {
      options.playbackDescriptor.value = {
        ...options.playbackDescriptor.value,
        sessionId: undefined,
        reason: reason?.trim() || options.playbackDescriptor.value.reason,
      }
    }
    await releasePlaybackSession(sessionId)
  }

  async function resumeHlsAfterWindowExhaustion() {
    const v = options.videoRef.value
    if (!v || options.playbackDescriptor.value?.mode !== "hls") return
    const waitGen = ++hlsWindowWaitGeneration
    const catchUpTarget = getMediaWrittenEndSec(v) + 0.6
    const caughtUp = await waitForMediaWrittenEnd(v, catchUpTarget, {
      isAborted: () => waitGen !== hlsWindowWaitGeneration,
    })
    if (waitGen !== hlsWindowWaitGeneration || options.videoRef.value !== v) return
    if (!caughtUp) {
      void recoverHlsPlayback("session")
      return
    }
    resumePlaybackWhenReady = true
    void tryStartPlaybackIfRequested()
  }

  function onTimeUpdate() {
    const v = options.videoRef.value
    if (!v) return
    if (!v.paused && v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) clearTimeout(hlsRecoveryTimer)
    options.currentTime.value = getAbsolutePlaybackTime(v.currentTime)
    options.watchTimeTracker.onTimeUpdate(options.currentTime.value)
    options.syncBufferedRangeFromVideo()
    options.clearOptimisticSeekIfSettled(options.currentTime.value)
    if (v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) {
      options.isPlaybackWaiting.value = false
    }
    publishActivePlaybackSession()
    const now = Date.now()
    if (now - lastProgressSaveAt < PROGRESS_SAVE_INTERVAL_MS) return
    lastProgressSaveAt = now
    flushPlaybackProgress()
  }

  /** 媒体就绪后按当前文件进度和显式目标定位。 */
  function onLoadedMetadata() {
    options.syncVideoAspectRatio()
    const v = options.videoRef.value
    if (!v) return
    applyPlaybackRateToVideo()
    options.markPlaybackReady()
    const videoDuration = Number.isFinite(v.duration) ? v.duration : 0
    options.duration.value = options.resolveTotalDurationSec(options.playbackDescriptor.value, videoDuration)
    options.refreshPlaybackStatsFromVideo()
    options.startFpsTracking()
    options.applyAudioToVideo(v)
    options.syncBufferedRangeFromVideo()
    publishActivePlaybackSession()

    const movieId = options.movie.value.id
    const fromQuery = parseResumeSecondsFromQuery(options.route.query.t)
    const targetSec = resolvePreferredPlaybackTargetSec(
      fromQuery,
      options.playbackDescriptor.value,
      getProgress(movieId, options.selectedFileId.value)?.positionSec,
      options.totalDurationSec.value,
    )

    if (options.playbackDescriptor.value?.mode === "hls") {
      if (resumeAppliedForMovieId.value !== movieId && targetSec !== undefined) {
        const localSeekTarget = resolveHlsLocalSeekTargetSec(
          targetSec,
          options.playbackDescriptor.value?.startPositionSec,
        )
        if (
          localSeekTarget !== undefined &&
          Math.abs((Number.isFinite(v.currentTime) ? v.currentTime : 0) - localSeekTarget) > 0.25
        ) {
          v.currentTime = localSeekTarget
        }
        options.currentTime.value = getAbsolutePlaybackTime(localSeekTarget ?? v.currentTime)
        resumeAppliedForMovieId.value = movieId
      } else {
        options.currentTime.value = getAbsolutePlaybackTime(v.currentTime)
        resumeAppliedForMovieId.value = movieId
      }
      if (fromQuery !== undefined) {
        stripTFromRoute()
      }
      void tryStartPlaybackIfRequested()
      return
    }

    const dur = options.totalDurationSec.value
    if (resumeAppliedForMovieId.value === movieId) return
    if (dur <= 0) return

    if (targetSec === undefined) {
      resumeAppliedForMovieId.value = movieId
      if (fromQuery !== undefined) {
        stripTFromRoute()
      }
      void tryStartPlaybackIfRequested()
      return
    }

    const clamped = Math.min(Math.max(0, targetSec), Math.max(0, dur - 0.25))
    v.currentTime = clamped
    options.currentTime.value = clamped
    resumeAppliedForMovieId.value = movieId
    stripTFromRoute()
    void tryStartPlaybackIfRequested()
  }

  /** 从详情/资料库点「播放」进入本页时，在可播后自动 play；成功后去掉 ?autoplay=1 */
  async function onCanPlayForAutoplay() {
    clearTimeout(hlsRecoveryTimer)
    options.markPlaybackReady()
    options.syncBufferedRangeFromVideo()
    void tryStartPlaybackIfRequested()
  }

  function onPlay() {
    options.isPlaying.value = true
    if (moviePlaybackStartedAtMs === 0) {
      moviePlaybackStartedAtMs = Date.now()
    }
    options.watchTimeTracker.onPlay(getAbsolutePlaybackTime())
    options.markPlaybackReady()
    options.startFpsTracking()
    publishActivePlaybackSession("playing")
  }

  function onPause() {
    options.finishClipRecordingIfActive()
    options.interruptFrameStepper()
    options.watchTimeTracker.onPause(getAbsolutePlaybackTime())
    options.isPlaying.value = false
    flushPlaybackProgress()
    publishActivePlaybackSession("paused")
  }

  /** 前台自动连播先进入同番号下一片，再继续作品队列。 */
  function onVideoEnded() {
    if (
      options.playbackDescriptor.value?.mode === "hls" &&
      isPrematureHlsEndedEvent({
        absoluteTimeSec: getAbsolutePlaybackTime(),
        totalDurationSec: options.totalDurationSec.value,
      })
    ) {
      options.isPlaybackWaiting.value = true
      publishActivePlaybackSession("waiting")
      void resumeHlsAfterWindowExhaustion()
      return
    }
    options.watchTimeTracker.onPause(getAbsolutePlaybackTime())
    flushPlaybackProgress()
    options.isPlaying.value = false
    options.markPlaybackReady()
    clearActivePlaybackSession(options.movie.value.id)
    void terminateActiveHlsPlaybackSession("HLS session closed after playback ended")
    const elapsedMs = moviePlaybackStartedAtMs === 0 ? 0 : Date.now() - moviePlaybackStartedAtMs
    if (!restartedFromNearEnd && elapsedMs < AUTO_ADVANCE_MIN_ELAPSED_MS) {
      restartedFromNearEnd = true
      moviePlaybackStartedAtMs = 0
      void seekToAbsolutePlaybackTime(0, {
        forceSessionSwap: options.playbackDescriptor.value?.mode === "hls",
        resumeAfterSwap: true,
      })
      return
    }
    // 自动连播优先同番号的下一分片，最后一片才进入下一作品。
    if (options.foreground.value && options.playlistAutoAdvance.value) {
      const files = options.movie.value.files ?? []
      const index = files.findIndex((file) => file.id === options.selectedFileId.value)
      const nextFile = index >= 0 ? files[index + 1] : undefined
      if (nextFile) {
        void options.openMoviePart(nextFile.id)
        return
      }
    }
    // 后台结束保持当前浏览页面，不让播放列表自动导航打断浏览。
    if (
      options.foreground.value &&
      options.playlistActive.value &&
      options.playlistAutoAdvance.value &&
      options.playlistNextId.value
    ) {
      void options.openPlaylistMovie(options.playlistNextId.value)
    }
  }

  function onVideoError() {
    options.stopFpsTracking()
    options.optimisticSeekTargetSec.value = null
    options.isPlaybackWaiting.value = false
    clearActivePlaybackSession(options.movie.value.id)
    const v = options.videoRef.value
    if (restorePreviousPlayback()) return
    if (options.playbackDescriptor.value?.mode === "hls") {
      void recoverHlsPlayback("mediaError")
      return
    }
    const code = v?.error?.code
    if (code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) {
      options.playbackError.value = options.t("player.decodeError")
    } else if (code != null) {
      options.playbackError.value = options.t("player.errFileMissing")
    } else {
      options.playbackError.value = options.t("player.errGeneric")
    }
  }

  async function togglePlayPause() {
    const v = options.videoRef.value
    const descriptor = options.playbackDescriptor.value
    if (!v || !options.playbackSrc.value || !descriptor) return
    try {
      if (v.paused) {
        if (descriptor.mode === "hls" && (options.playbackError.value || sessionUnavailable)) {
          hlsRecovery.reset()
          resumePlaybackWhenReady = true
          void recoverHlsPlayback("session")
          return
        }
        if (descriptor.mode === "direct" && descriptor.canDirectPlay === false) {
          options.playbackError.value = options.t("player.decodeError")
          return
        }
        if (
          descriptor.mode === "hls" &&
          (!descriptor.sessionId || isNearPlaybackEnd(options.currentTime.value, options.totalDurationSec.value))
        ) {
          const restartAtSec = isNearPlaybackEnd(options.currentTime.value, options.totalDurationSec.value)
            ? 0
            : options.currentTime.value
          void seekToAbsolutePlaybackTime(restartAtSec, {
            forceSessionSwap: true,
            resumeAfterSwap: true,
          })
          options.showPlaybackFeedbackIfChromeHidden("play")
          return
        }
        if (isNearPlaybackEnd(options.currentTime.value, options.totalDurationSec.value)) {
          v.currentTime = 0
          options.currentTime.value = 0
          options.progressSliderValue.value = [0]
        }
        autoplayConsumedForMovieId.value = options.movie.value.id
        resumePlaybackWhenReady = true
        const started = await tryStartPlaybackIfRequested()
        if (started) {
          options.showPlaybackFeedbackIfChromeHidden("play")
        }
        if (!started && resumePlaybackWhenReady) {
          options.isPlaybackWaiting.value = true
        }
      } else {
        v.pause()
        options.showPlaybackFeedbackIfChromeHidden("pause")
      }
    } catch {
      options.playbackError.value = options.t("player.playStartError")
    }
  }

  function onVideoWaiting() {
    if (!options.playbackSrc.value) return
    options.watchTimeTracker.onSeeking(getAbsolutePlaybackTime())
    options.isPlaybackWaiting.value = true
    publishActivePlaybackSession("waiting")
  }

  function onVideoSeeking() {
    options.cancelCuratedPress()
    options.interruptFrameStepper()
    if (!options.playbackSrc.value) return
    options.watchTimeTracker.onSeeking(getAbsolutePlaybackTime())
    options.isPlaybackWaiting.value = true
    publishActivePlaybackSession("waiting")
  }

  function onVideoSeeked() {
    options.interruptFrameStepper()
    options.currentTime.value = getAbsolutePlaybackTime()
    options.watchTimeTracker.onSeeking(options.currentTime.value)
    options.syncBufferedRangeFromVideo()
    options.markPlaybackReady()
    publishActivePlaybackSession()
  }

  function onVideoLoadedData() {
    playbackRollback = null
    flushScheduledPlaybackSessionCleanup()
    clearTimeout(hlsRecoveryTimer)
    options.syncBufferedRangeFromVideo()
    options.markPlaybackReady()
    publishActivePlaybackSession()
    void tryStartPlaybackIfRequested()
  }

  function onVideoProgress() {
    options.syncBufferedRangeFromVideo()
  }

  /** 在相同文件与时间目标上切换播放模式。 */
  async function switchPlaybackMode(nextMode: SessionPlaybackMode) {
    const currentDescriptor = options.playbackDescriptor.value
    const movieId = options.movie.value.id.trim()
    if (!currentDescriptor || !options.playbackSrc.value || !movieId || options.isSwitchingPlaybackSession.value) {
      return
    }

    const currentMode: SessionPlaybackMode = currentDescriptor.mode === "hls" ? "hls" : "direct"
    if (nextMode === currentMode) return

    const targetSec = clampAbsolutePlaybackTarget(getAbsolutePlaybackTime())
    const previousSessionId = currentDescriptor.sessionId
    const shouldResumePlayback = options.isPlaying.value && !options.videoRef.value?.paused
    const { seq, signal } = beginPlaybackRequest()
    hlsWindowWaitGeneration += 1
    options.isResolvingPlayback.value = true
    options.isSwitchingPlaybackSession.value = true
    options.isPlaybackWaiting.value = shouldEnterSeekWaitingState(nextMode)
    options.playbackError.value = ""

    try {
      const nextDescriptor = await options.libraryService.createPlaybackSession(
        movieId,
        nextMode,
        targetSec,
        signal,
        options.selectedFileId.value,
      )
      if (!nextDescriptor) return

      if (nextDescriptor.mode !== nextMode) {
        await releasePlaybackSession(nextDescriptor.sessionId)
        throw new Error(options.t("player.errGeneric"))
      }

      if (movieId !== options.movie.value.id.trim() || seq !== playbackLoadSeq) {
        if (nextDescriptor.sessionId) {
          await releasePlaybackSession(nextDescriptor.sessionId)
        }
        return
      }

      const normalizedDescriptor: PlaybackDescriptorDTO =
        nextMode === "direct"
          ? {
              ...nextDescriptor,
              mode: "direct",
              startPositionSec: undefined,
              resumePositionSec: targetSec,
            }
          : {
              ...nextDescriptor,
              mode: "hls",
              resumePositionSec: targetSec,
            }

      if (shouldResumePlayback) {
        resumePlaybackWhenReady = true
      }

      resumeAppliedForMovieId.value = null
      playbackRollback = { descriptor: currentDescriptor, position: targetSec, resume: shouldResumePlayback }
      schedulePlaybackSessionCleanup(previousSessionId)
      options.playbackDescriptor.value = normalizedDescriptor
      options.playbackSrc.value = resolveMoviePlaybackSourceUrl(movieId, normalizedDescriptor.url)
      options.currentTime.value = targetSec
      options.progressSliderValue.value = [targetSec]
    } catch (err) {
      if (seq === playbackLoadSeq) {
        options.isPlaybackWaiting.value = false
        pushAppToast(options.formatClientError(err, options.t("player.errGeneric")), {
          variant: "destructive",
        })
      }
    } finally {
      if (seq === playbackLoadSeq) {
        options.isResolvingPlayback.value = false
        options.isSwitchingPlaybackSession.value = false
      }
    }
  }

  /** 宿主停止入口先提交媒体时间，再暂停；最终资源由卸载钩子释放。 */
  function stopHostedPlayback() {
    flushPlaybackProgress()
    options.videoRef.value?.pause()
    suppressPlaybackPublication = true
  }

  /** 同片显式时间链接复用活动实例，并沿用完整的 HLS 绝对时间寻址路径。 */
  async function seekHostedPlayback(seconds: number, resume: boolean) {
    stripTFromRoute()
    await seekToAbsolutePlaybackTime(seconds, { resumeAfterSwap: resume })
    if (!playbackDisposed && resume) {
      resumePlaybackWhenReady = true
      void tryStartPlaybackIfRequested()
    }
  }

  function handleSessionUnavailable(unavailable: boolean) {
    sessionUnavailable = unavailable
    if (sessionUnavailable && options.isPlaying.value && !hlsRecoveryInFlight) {
      void recoverHlsPlayback("session")
    }
  }

  function getHlsInstance() {
    return hlsInstance
  }

  function isPlaybackDisposed() {
    return playbackDisposed
  }

  function getPlaybackLoadSeq() {
    return playbackLoadSeq
  }

  function startWatchers() {
    watch(
      options.playbackSrc,
      async (src) => {
        options.resetFrameStepper()
        options.closePlayerContextMenu()
        if (!src) {
          options.videoAspectRatio.value = undefined
          options.hideDetailedStats()
          options.resetPlaybackStats()
        }
        await syncVideoSource()
        if (!src) {
          options.clearIdleHideTimer()
          options.showChrome()
          options.setPipActive(false)
          return
        }
        await nextTick()
        options.syncPipActiveFromDocument()
      },
      { immediate: true },
    )

    watch(
      [options.videoRef, options.playbackRate, options.playbackSrc],
      () => {
        applyPlaybackRateToVideo()
      },
      { immediate: true },
    )

    watch(
      () => options.movie.value.id,
      () => {
        options.playbackRate.value = 1
      },
    )

    watch(
      () => options.movie.value.id,
      async () => {
        options.resetCuratedForSourceChange()
        const mediaTimeSec = options.videoRef.value
          ? getAbsolutePlaybackTime(options.videoRef.value.currentTime)
          : options.currentTime.value
        void options.watchTimeTracker.reset(options.movie.value.id, mediaTimeSec).catch(() => {})
        autoplayConsumedForMovieId.value = null
        resumeAppliedForMovieId.value = null
        lastProgressSaveAt = 0
        moviePlaybackStartedAtMs = 0
        restartedFromNearEnd = false
        syncSrc()
        await nextTick()
        await syncVideoSource()
        options.videoRef.value?.load()
      },
      { immediate: true },
    )
  }

  function disposeBeforeUnmount() {
    clearTimeout(hlsRecoveryTimer)
    playbackDisposed = true
    playbackLoadSeq += 1
    sourceAttachSeq += 1
    playbackRequest?.abort()
    options.invalidateSessionDiagnosticsPoll()
    hlsWindowWaitGeneration += 1
    flushPlaybackProgress()
    stopCurrentVideoPlaybackPipeline()
  }

  function disposeOnUnmounted() {
    flushPlaybackProgress()
    flushScheduledPlaybackSessionCleanup()
    void releasePlaybackSession(options.playbackDescriptor.value?.sessionId)
    void destroyHlsInstance()
  }

  return {
    getHlsInstance,
    isPlaybackDisposed,
    getPlaybackLoadSeq,
    handleSessionUnavailable,
    restorePreviousPlayback,
    recoverHlsPlayback,
    terminateActiveHlsPlaybackSession,
    getAbsolutePlaybackTime,
    clampAbsolutePlaybackTarget,
    seekToAbsolutePlaybackTime,
    flushPlaybackProgress,
    onTimeUpdate,
    onLoadedMetadata,
    onCanPlayForAutoplay,
    onPlay,
    onPause,
    onVideoEnded,
    onVideoError,
    onVideoWaiting,
    onVideoSeeking,
    onVideoSeeked,
    onVideoLoadedData,
    onVideoProgress,
    togglePlayPause,
    switchPlaybackMode,
    stopHostedPlayback,
    seekHostedPlayback,
    startWatchers,
    disposeBeforeUnmount,
    disposeOnUnmounted,
  }
}
