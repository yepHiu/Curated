<script setup lang="ts">
import { provide, computed, nextTick, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { useElementSize, useMediaQuery } from "@vueuse/core"
import PlaybackInfoPanel from "@/components/jav-library/PlaybackInfoPanel.vue"
import { nativePlaybackInfoMessages } from "@/lib/native-playback-info"
import { webPlaybackInfoGroups, playbackInfoText } from "@/lib/web-playback-info"
import PlayerGlassHeader from "./PlayerGlassHeader.vue"
import PlayerControlPanel from "./PlayerControlPanel.vue"
import { useRoute, useRouter } from "vue-router"
import {
  Camera,
  ChevronDown,
  Circle,
  ExternalLink,
  FastForward,
  Film,
  Info,
  Loader2,
  Maximize2,
  Minimize2,
  Pause,
  PictureInPicture2,
  Play,
  Repeat2,
  Rewind,
  SkipBack,
  SkipForward,
  Volume2,
  VolumeX,
} from "lucide-vue-next"
import type { Movie } from "@/domain/movie/types"
import { HttpClientError } from "@/api/http-client"
import { moviePlaybackAbsoluteUrl, resolveMoviePlaybackSourceUrl } from "@/api/playback-url"
import PlayerTransportControls from "@/components/jav-library/PlayerTransportControls.vue"
import PlayerSubtitleMenu from "./PlayerSubtitleMenu.vue"
import { usePlayerSubtitles } from "@/composables/use-player-subtitles"
import PlayerPlaybackSettingsMenu from "@/components/jav-library/PlayerPlaybackSettingsMenu.vue"
import PlayerPlaylistPanel from "@/components/jav-library/PlayerPlaylistPanel.vue"
import PlayerPlaylistRevealTab from "@/components/jav-library/PlayerPlaylistRevealTab.vue"
import PlayerProgressFrameMarkers from "@/components/jav-library/PlayerProgressFrameMarkers.vue"
import Button from "@/components/jav-library/PlayerButton.vue"
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuRadioGroup, DropdownMenuRadioItem } from '@/components/ui/dropdown-menu'
import { Slider } from "@/components/ui/slider"
import {
  clearActivePlaybackSession,
  updateActivePlaybackSession,
  type ActivePlaybackStatus,
} from "@/composables/use-active-playback-session"
import { pushAppToast } from "@/composables/use-app-toast"
import {
  buildHlsPlaybackConfig,
  canPlayHlsNatively,
  loadHlsLibrary,
  preloadHlsLibrary,
  startHlsLoadingAtSessionOrigin,
  type HlsInstance,
  type HlsLevel,
} from "@/lib/hls-player"
import { recordMoviePlayed } from "@/lib/played-movies-storage"
import { useCuratedCaptureQueue, type CaptureJob } from "@/composables/use-curated-capture-queue"
import CaptureReceipt from "@/components/jav-library/CaptureReceipt.vue"
import FrameImageViewer from "@/components/jav-library/FrameImageViewer.vue"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { listCuratedFramesPage } from "@/lib/curated-frames/db"
import {
  getCuratedCaptureFeedbackSoundEnabled,
  getCuratedCaptureKeyCode,
} from "@/lib/curated-frames/settings-storage"
import {
  disposeCuratedCaptureFeedbackAudio,
  playCuratedCaptureTriggerCue,
} from "@/lib/curated-frames/capture-feedback-sound"
import {
  getProgress,
  parseResumeSecondsFromQuery,
  saveProgress,
} from "@/lib/playback-progress-storage"
import { createPlaybackWatchTimeTracker } from "@/lib/playback-watch-time-tracker"
import {
  descriptorMatchesRequestedPlaybackTarget,
  isNearPlaybackEnd,
  resolveDescriptorPlaybackTargetSec,
  resolveHlsLocalSeekTargetSec,
  resolvePreferredPlaybackTargetSec,
} from "@/lib/playback-targets"
import {
  resetVideoElementPlaybackPipeline,
  shouldDeferPlaybackStartUntilCurrentData,
  shouldResetVideoElementBeforeModeAttach,
} from "@/lib/player-media-source"
import type { PlaybackDescriptorDTO } from "@/api/types"
import {
  getPlayerAudioPrefs,
  savePlayerAudioPrefs,
} from "@/lib/player-volume-storage"
import {
  buildNativePlayerLaunchUrl,
  looksLikeBrowserProtocolLaunchTarget,
  normalizeNativePlayerPresetForBrowserLaunch,
  resolveNativePlayerBrowserTemplate,
} from "@/lib/native-player-launch"
import {
  shouldBlurPlaybackSliderAfterCommit,
  shouldIgnoreGlobalPlaybackHotkeysForTarget,
} from "@/lib/player-shortcuts"
import { createPlaybackFrameStepper } from "@/lib/player-frame-step"
import { canDirectPlaySource, createHlsRecoveryPolicy } from "@/lib/player-hls-recovery"
import { resolvePlaybackCapabilities } from "@/lib/playback-capabilities"
import {
  clearOptimisticSeekTargetIfSettled,
  hasAuthoritativeClockMoved,
  shouldEnterSeekWaitingState,
  shouldReconcileDisplayedPlaybackTime,
} from "@/lib/player-playback-clock"
import {
  formatBitrateLabel,
  formatCountLabel,
  formatFpsLabel,
  formatPercentLabel,
  formatReasonLabel,
  formatResolutionLabel,
  formatSessionKindLabel,
  formatSourceFormatLabel,
  formatTimecodeLabel,
  formatTranscodeProfileLabel,
  formatEncoderSpeedLabel,
  formatSeekKindLabel,
} from "@/lib/player-playback-stats-format"
import {
  hlsStartupBufferOptions,
  waitForPlaybackBuffer,
  getMediaWrittenEndSec,
  hlsSeekReuseLeadSec,
  isPrematureHlsEndedEvent,
  shouldReuseHlsSessionForSeek,
  waitForMediaWrittenEnd,
} from "@/lib/player-hls-seek"
import {
  clampAbsolutePlaybackTarget as clampPlaybackTarget,
  formatPlaybackClock as formatClock,
  getAbsolutePlaybackTimeSec,
  getPlaybackTimelineOffsetSec,
  normalizeProgressTargetSec as normalizePlaybackProgressTargetSec,
  resolvePlaybackTotalDurationSec,
} from "@/lib/player-playback-timeline"
import {
  applyHlsBandwidthEstimateToPlaybackStats,
  getHlsLevelFrameRate,
  applyHlsFragmentToPlaybackStats,
  applyHlsLevelToPlaybackStats,
  applyVideoDimensionsToPlaybackStats,
  createEmptyPlaybackStats,
  toFiniteNumber,
  type PlaybackStatsSnapshot,
} from "@/lib/player-playback-stats"
import type { FrameMarkerInput } from "@/lib/player-frame-markers"
import { usePlayerClipCapture } from "@/composables/use-player-clip-capture"
import { getBrowseSourceMode } from "@/lib/library-query"
import {
  buildPlayerRouteFromActorIntent,
  buildPlayerRouteFromBrowseIntent,
} from "@/lib/navigation-intent"
import { usePlayerImmersiveChrome } from "@/lib/player-immersive-chrome"
import { getPlayerPlaylistActorName, resolvePlayerPlaylistSource } from "@/lib/player-playlist"
import { usePictureInPicture } from "@/composables/use-picture-in-picture"
import { usePlayerMediaSession } from "@/composables/use-player-media-session"
import { usePlayerPlaylist } from "@/composables/use-player-playlist"
import { readMobileNativeControlsPref, writeMobileNativeControlsPref } from "@/lib/mobile-playback-prefs"
import {
  computeDragSeekTargetSec,
  MOBILE_DOUBLE_TAP_SEEK_SEC,
  MOBILE_LONG_PRESS_MS,
  MOBILE_LONG_PRESS_RATE,
  resolveDoubleTapZone,
} from "@/lib/player-touch-gestures"
import { isInEdgeBackZone } from "@/lib/touch-gestures"
import { useLibraryService } from "@/services/library-service"

type WebKitHTMLVideoElement = HTMLVideoElement & {
  webkitSupportsFullscreen?: boolean
  webkitDisplayingFullscreen?: boolean
  webkitEnterFullscreen?: () => void
  webkitExitFullscreen?: () => void
}

const props = withDefaults(
  defineProps<{
    movie: Movie
    /** 为 true 时在首帧可播后尝试自动播放（通常由路由 `?autoplay=1` 驱动） */
    autoplay?: boolean
    /** 宿主在普通页面隐藏播放面，此时禁用全局键盘和页面导航副作用。 */
    foreground?: boolean
  }>(),
  { autoplay: false, foreground: true },
)

const emit = defineEmits<{
  "pip-change": [movieId: string, active: boolean, fileId?: string]
  "playing-change": [movieId: string, playing: boolean, fileId?: string]
}>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const hostedFileId = typeof route.query.fileId === "string" ? route.query.fileId : ""
const libraryService = useLibraryService()
const playlistMovieId = computed(() => props.movie.id)
const {
  active: playlistActive,
  items: playlistItems,
  visibleItems: playlistVisibleItems,
  currentIndex: playlistCurrentIndex,
  previous: playlistPrevious,
  next: playlistNext,
  panelOpen: playlistPanelOpen,
  autoAdvance: playlistAutoAdvance,
  hiddenBeforeCount: playlistHiddenBeforeCount,
  hiddenAfterCount: playlistHiddenAfterCount,
  setAutoAdvance: setPlaylistAutoAdvance,
  openPanel: openPlaylistPanel,
  closePanel: closePlaylistPanel,
  slideWindow: slidePlaylistVisibleWindow,
} = usePlayerPlaylist(playlistMovieId)
const playlistTabVisible = ref(false)

watch(playlistPanelOpen, (open) => {
  if (open) {
    playlistTabVisible.value = false
  }
})

/** 按当前来源与类别打开队列作品。 */
async function openPlaylistMovie(movieId: string) {
  const id = movieId.trim()
  if (!id || id === props.movie.id) {
    return
  }
  flushPlaybackProgress()
  const source = resolvePlayerPlaylistSource(route.query)
  if (source === "actor" && route.query.back === "actor") {
    const actor = getPlayerPlaylistActorName(route.query)
    if (!actor) {
      return
    }
    await router.push(buildPlayerRouteFromActorIntent(id, actor, getBrowseSourceMode(route.query)))
    return
  }
  const back = route.query.back === "detail" ? "detail" : "browse"
  await router.push(
    buildPlayerRouteFromBrowseIntent(id, route.query, getBrowseSourceMode(route.query), back),
  )
}

function openPlaylistPrevious() {
  const target = playlistPrevious.value
  if (!target) {
    return
  }
  void openPlaylistMovie(target.id)
}

function openPlaylistNext() {
  const target = playlistNext.value
  if (!target) {
    return
  }
  void openPlaylistMovie(target.id)
}

const watchTimeTracker = createPlaybackWatchTimeTracker({ movieId: props.movie.id })
const playbackSeekBackwardStep = computed(() =>
  Math.max(1, Number(libraryService.playerSettings.value.seekBackwardStepSec ?? 10)),
)
const playbackSeekForwardStep = computed(() =>
  Math.max(1, Number(libraryService.playerSettings.value.seekForwardStepSec ?? 10)),
)

const videoRef = ref<HTMLVideoElement | null>(null)
const videoAspectRatio = ref<number>()

/** 视频元数据可用或流切换分辨率时，按真实画幅收拢页面内的圆角外框。 */
function syncVideoAspectRatio() {
  const video = videoRef.value
  videoAspectRatio.value = video?.videoWidth && video.videoHeight ? video.videoWidth / video.videoHeight : undefined
}

const surfaceRef = ref<HTMLElement | null>(null)
provide("playerTooltipPortal", surfaceRef)
const progressSliderRootRef = ref<HTMLElement | null>(null)
let hlsInstance: HlsInstance | null = null
let detachHlsStatsListeners: (() => void) | null = null

type PlayerContextMenuState = {
  x: number
  y: number
}

type PlaybackStatsState = PlaybackStatsSnapshot

type SessionPlaybackMode = "direct" | "hls"

const playerContextMenu = ref<PlayerContextMenuState | null>(null)
const detailedStatsVisible = ref(false)
const statsExportBusy = ref(false)
const statsExportFeedback = ref("")
const playbackFooterRef = ref<HTMLElement>()
const { height: playbackFooterHeight } = useElementSize(playbackFooterRef, { width: 0, height: 0 }, { box: "border-box" })
const feedbackBottom = computed(() => `${playbackFooterHeight.value + 12}px`)
const statsLabels = computed(() => nativePlaybackInfoMessages[locale.value === "ja" ? "ja" : locale.value === "en" ? "en" : "zh-CN"])

const playbackStats = ref<PlaybackStatsState>({
  audioBitrateKbps: null,
  videoBitrateKbps: null,
  currentBitrateKbps: null,
  bandwidthEstimateKbps: null,
  width: null,
  height: null,
  fps: null,
})
const sessionDiagnostics = ref({
  encoderSpeed: "",
  writtenDurationSec: null as number | null,
  lastSeekKind: "",
})
const SESSION_DIAGNOSTICS_POLL_MS = 1000
let sessionDiagnosticsPollId: number | null = null
let sessionDiagnosticsPollGen = 0
let frameCallbackId: number | null = null
let fallbackFpsTimer: number | null = null
let fpsSampleWindowStartAt = 0
let fpsSampleFrameCount = 0
let fallbackLastDecodedFrames = 0
let fallbackLastDecodedAt = 0
const frameStepper = createPlaybackFrameStepper()

/** 每条片源只尝试一次入口自动播放，避免 canplay 重复触发 */
const autoplayConsumedForMovieId = ref<string | null>(null)
/** 每条片源只应用一次 URL / 本地续播 seek，避免重复跳转 */
const resumeAppliedForMovieId = ref<string | null>(null)

const PROGRESS_SAVE_INTERVAL_MS = 4000
const AUTO_ADVANCE_MIN_ELAPSED_MS = 2000
let lastProgressSaveAt = 0
let moviePlaybackStartedAtMs = 0
let restartedFromNearEnd = false
let playbackLoadSeq = 0
let playbackRequest: AbortController | null = null
let playbackDisposed = false
let sourceAttachSeq = 0

function beginPlaybackRequest() {
  playbackRequest?.abort()
  playbackRequest = new AbortController()
  return { seq: ++playbackLoadSeq, signal: playbackRequest.signal }
}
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

const playbackSrc = ref<string | null>(null)
const playbackDescriptor = ref<PlaybackDescriptorDTO | null>(null)
/** descriptor 返回实际选中分片；未解析前使用路由明确指定的分片。 */
const selectedFileId = computed(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => playbackDescriptor.value?.fileId ?? (typeof route.query.fileId === "string" ? route.query.fileId : undefined))
const captureMovie = computed(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => ({ ...props.movie, playbackFileId: selectedFileId.value }))

/** 切换同番号文件，清除旧时间参数，让新文件恢复自己的进度。 */
async function openMoviePart(fileId: string) {
 if (fileId === selectedFileId.value) return
 flushPlaybackProgress()
 await router.push({ name: "player", params: { id: props.movie.id }, query: { ...route.query, fileId, t: undefined, autoplay: "1" } })
}
const playbackError = ref("")
const isResolvingPlayback = ref(false)
const isSwitchingPlaybackSession = ref(false)
const isPlaybackWaiting = ref(false)
const isPlaying = ref(false)
const currentTime = ref(0)
const playerSubtitles = usePlayerSubtitles(computed(() => props.movie.id), selectedFileId, currentTime)
const duration = ref(0)
const bufferedUntilSec = ref(0)
const progressSliderValue = ref([0])
const isScrubbingProgress = ref(false)
const scrubPreviewTimeSec = ref<number | null>(null)
const optimisticSeekTargetSec = ref<number | null>(null)
const playbackRate = ref(1)
const initialAudio = getPlayerAudioPrefs()
const volume = ref([initialAudio.volumePercent])
/** 与 video.muted 同步，用于 UI 与持久化（音量滑块为 0 时不使用静音标志） */
const playbackMuted = ref(initialAudio.muted)

/** 浏览器原生画中画（Document Picture-in-Picture 除外） */
const {
  supported: pipSupported,
  active: isPipActive,
  pending: pipPending,
  canToggle: canTogglePip,
  sync: syncPipActiveFromDocument,
  toggle: togglePictureInPicture,
  exitFor: requestExitPictureInPictureFor,
} = usePictureInPicture(videoRef, playbackSrc, (failure) => {
  // 原生操作失败给出可执行的本地化反馈，媒体错误不阻塞其它播放操作。
  pushAppToast(t(`player.pipError.${failure}`), { variant: "warning" })
})
let suppressPlaybackPublication = false
const isSurfaceFullscreen = ref(false)
watch(isPipActive, (active) => {
  // 系统关闭小窗时通知宿主，后台实例不继续隐形播放。
  emit("pip-change", props.movie.id, active, hostedFileId)
}, { flush: "sync" })
watch(isPlaying, (playing) => {
  // 后台控制入口显示真实媒体状态。
  emit("playing-change", props.movie.id, playing, hostedFileId)
}, { flush: "sync" })
watch(() => props.foreground, (foreground) => {
  // 隐藏播放面后收起局部菜单，取消采集手势，避免遮挡其它路由。
  if (!foreground) {
    cancelCuratedPress()
    closePlayerContextMenu()
    closePlaylistPanel()
    capturePreviewOpen.value = false
    detailedStatsVisible.value = false
    if (surfaceRef.value && document.fullscreenElement === surfaceRef.value) {
      void document.exitFullscreen().catch(() => { /* 导航与系统退出全屏竞争时不提示。 */ })
    }
  }
})

function resolveActivePlaybackStatus(statusOverride?: ActivePlaybackStatus): ActivePlaybackStatus {
  if (statusOverride) return statusOverride
  if (playbackError.value) return "error"
  if (isPlaybackWaiting.value) return "waiting"
  return isPlaying.value ? "playing" : "paused"
}

/** 发布可续播进度；宿主已停止后不得用卸载事件重新生成入口。 */
function publishActivePlaybackSession(statusOverride?: ActivePlaybackStatus) {
  if (suppressPlaybackPublication) return
  const movieId = props.movie.id.trim()
  if (!movieId || !playbackSrc.value) return
  updateActivePlaybackSession({
    movieId,
    title: props.movie.title || props.movie.code || movieId,
    positionSec: currentTime.value,
    durationSec: resolveTotalDurationSec(playbackDescriptor.value, duration.value),
    status: resolveActivePlaybackStatus(statusOverride),
    routeQuery: { ...route.query, ...(selectedFileId.value ? { fileId: selectedFileId.value } : {}) },
    routeHash: route.hash,
    posterUrl: props.movie.thumbUrl ?? props.movie.coverUrl,
  })
}

function stopCurrentVideoPlaybackPipeline(): boolean {
  const v = videoRef.value
  if (!v) return false
  resetVideoElementPlaybackPipeline(v)
  requestExitPictureInPictureFor(v)
  isPipActive.value = false
  return true
}

const isNativeVideoFullscreen = ref(false)
const isMobilePlaybackViewport = useMediaQuery("(max-width: 1023px)")
const preferNativeBrowserControls = ref(readMobileNativeControlsPref())
const useNativeBrowserControls = computed(
  () => isMobilePlaybackViewport.value && preferNativeBrowserControls.value,
)
const useNativeTrackSubtitles = computed(
  () => Boolean(playerSubtitles.vttUrl.value) && (isNativeVideoFullscreen.value || useNativeBrowserControls.value),
)

function setPreferNativeBrowserControls(next: boolean) {
  preferNativeBrowserControls.value = next
  writeMobileNativeControlsPref(next)
}

function syncSurfaceFullscreenFromDocument() {
  const el = surfaceRef.value
  isSurfaceFullscreen.value = Boolean((el && document.fullscreenElement === el) || isNativeVideoFullscreen.value)
}

function onWebKitBeginFullscreen() {
  isNativeVideoFullscreen.value = true
  syncSurfaceFullscreenFromDocument()
}

function onWebKitEndFullscreen() {
  isNativeVideoFullscreen.value = false
  syncSurfaceFullscreenFromDocument()
}

watch(videoRef, (next, prev) => {
  if (prev) {
    prev.removeEventListener("webkitbeginfullscreen", onWebKitBeginFullscreen)
    prev.removeEventListener("webkitendfullscreen", onWebKitEndFullscreen)
  }
  if (next) {
    next.addEventListener("webkitbeginfullscreen", onWebKitBeginFullscreen)
    next.addEventListener("webkitendfullscreen", onWebKitEndFullscreen)
  }
})

function onDocumentFullscreenChange() {
  syncSurfaceFullscreenFromDocument()
}

const isTouchScrubbing = ref(false)
const touchScrubTargetSec = ref(0)
const touchScrubDeltaSec = ref(0)
const isTouchBoosting = ref(false)
const touchTapSeekLabel = ref("")
let touchStartX = 0
let touchStartY = 0
let touchStartTimeSec = 0
let touchGestureActive = false
let touchMovedBeyondTap = false
let touchLongPressTimer: ReturnType<typeof setTimeout> | null = null
let touchSingleTapTimer: ReturnType<typeof setTimeout> | null = null
let touchTapHudTimer: ReturnType<typeof setTimeout> | null = null
let touchLastTapAt = 0
let touchLastTapX = 0
let touchLastTapY = 0
let touchLastHandledAt = 0
let touchRateBeforeBoost = 1

function isInteractiveTouchTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(target.closest('button, a, input, [role="slider"], [role="menu"], [data-slot="dropdown-menu-content"]'))
}

function clearTouchLongPressTimer() {
  if (touchLongPressTimer !== null) {
    clearTimeout(touchLongPressTimer)
    touchLongPressTimer = null
  }
}

function showTouchTapSeekHud(deltaSec: number) {
  touchTapSeekLabel.value = deltaSec < 0 ? `${deltaSec}s` : `+${deltaSec}s`
  if (touchTapHudTimer !== null) clearTimeout(touchTapHudTimer)
  touchTapHudTimer = setTimeout(() => {
    touchTapSeekLabel.value = ""
    touchTapHudTimer = null
  }, 650)
}

function onVideoStageTouchStart(event: TouchEvent) {
  if (useNativeBrowserControls.value || !playbackSrc.value) return
  if (event.touches.length !== 1) {
    clearTouchLongPressTimer()
    touchGestureActive = false
    return
  }
  if (isInteractiveTouchTarget(event.target)) return
  const touch = event.touches[0]!
  if (isInEdgeBackZone(touch.clientX)) return

  touchGestureActive = true
  touchMovedBeyondTap = false
  touchStartX = touch.clientX
  touchStartY = touch.clientY
  touchStartTimeSec = currentTime.value
  isTouchScrubbing.value = false
  touchScrubDeltaSec.value = 0

  clearTouchLongPressTimer()
  touchLongPressTimer = setTimeout(() => {
    touchLongPressTimer = null
    if (!touchGestureActive || touchMovedBeyondTap) return
    touchRateBeforeBoost = playbackRate.value
    isTouchBoosting.value = true
    playbackRate.value = Math.max(MOBILE_LONG_PRESS_RATE, touchRateBeforeBoost)
    touchLastHandledAt = Date.now()
  }, MOBILE_LONG_PRESS_MS)
}

function onVideoStageTouchMove(event: TouchEvent) {
  if (!touchGestureActive || event.touches.length !== 1) return
  const touch = event.touches[0]!
  const dx = touch.clientX - touchStartX
  const dy = touch.clientY - touchStartY
  if (Math.hypot(dx, dy) > 10) {
    touchMovedBeyondTap = true
    clearTouchLongPressTimer()
  }
  if (isTouchBoosting.value) return
  if (isTouchScrubbing.value || (Math.abs(dx) > 12 && Math.abs(dx) > Math.abs(dy) * 1.2)) {
    const surfaceWidth = surfaceRef.value?.getBoundingClientRect().width || window.innerWidth
    const next = computeDragSeekTargetSec(touchStartTimeSec, dx, surfaceWidth, totalDurationSec.value)
    isTouchScrubbing.value = true
    touchScrubTargetSec.value = next.targetSec
    touchScrubDeltaSec.value = next.deltaSec
    event.preventDefault()
  }
}

function onVideoStageTouchEnd(event: TouchEvent) {
  clearTouchLongPressTimer()
  if (!touchGestureActive) return
  touchGestureActive = false
  touchLastHandledAt = Date.now()

  if (isTouchBoosting.value) {
    isTouchBoosting.value = false
    playbackRate.value = touchRateBeforeBoost
    return
  }

  if (isTouchScrubbing.value) {
    const targetSec = touchScrubTargetSec.value
    isTouchScrubbing.value = false
    touchScrubDeltaSec.value = 0
    void seekToAbsolutePlaybackTime(targetSec, { previousDisplayedTimeSec: touchStartTimeSec })
    return
  }

  if (touchMovedBeyondTap) return
  const touch = event.changedTouches[0]
  if (!touch) return
  const now = Date.now()
  if (
    touchLastTapAt > 0 &&
    now - touchLastTapAt <= 260 &&
    Math.hypot(touch.clientX - touchLastTapX, touch.clientY - touchLastTapY) <= 32
  ) {
    touchLastTapAt = 0
    if (touchSingleTapTimer !== null) {
      clearTimeout(touchSingleTapTimer)
      touchSingleTapTimer = null
    }
    const rect = surfaceRef.value?.getBoundingClientRect()
    const zone = resolveDoubleTapZone(touch.clientX, rect?.left ?? 0, rect?.width ?? window.innerWidth)
    if (zone === "left") {
      seekDelta(-MOBILE_DOUBLE_TAP_SEEK_SEC)
      showTouchTapSeekHud(-MOBILE_DOUBLE_TAP_SEEK_SEC)
    } else if (zone === "right") {
      seekDelta(MOBILE_DOUBLE_TAP_SEEK_SEC)
      showTouchTapSeekHud(MOBILE_DOUBLE_TAP_SEEK_SEC)
    } else {
      void togglePlayPause()
    }
    return
  }

  touchLastTapAt = now
  touchLastTapX = touch.clientX
  touchLastTapY = touch.clientY
  if (touchSingleTapTimer !== null) clearTimeout(touchSingleTapTimer)
  touchSingleTapTimer = setTimeout(() => {
    touchSingleTapTimer = null
    chromeVisible.value = !chromeVisible.value
    if (chromeVisible.value && isPlaying.value) {
      scheduleChromeIdleHide()
    }
  }, 260)
}

function onVideoStageTouchCancel() {
  clearTouchLongPressTimer()
  touchGestureActive = false
  if (isTouchBoosting.value) {
    isTouchBoosting.value = false
    playbackRate.value = touchRateBeforeBoost
  }
  isTouchScrubbing.value = false
  touchScrubDeltaSec.value = 0
}

const curatedShutterActive = ref(false)
const curatedCaptureError = ref("")
const curatedCaptureAnnouncement = ref("")
const curatedCaptureFeedbackSoundEnabled = ref(getCuratedCaptureFeedbackSoundEnabled())
const clipExportTask = ref<import("@/api/types").TaskDTO | null>(null)
const clipExportUrl = ref("")
const clipExportError = ref("")
const clipFormat = ref<'gif' | 'mp4' | 'webm'>('gif')
let clipPollTimer: number | null = null
let clipPollGeneration = 0
let clipPollFailures = 0
let clipFeedbackDismissTimer: number | null = null
let clipProcessingTimer: number | null = null
const CLIP_PROCESSING_TIMEOUT_MS = 150_000
const CLIP_STATUS_MAX_FAILURES = 5
let curatedShutterTimer: number | null = null
const PLAYBACK_CLOCK_SYNC_INTERVAL_MS = 250
let playbackClockSyncIntervalId: number | null = null
let lastAuthoritativePlaybackTimeSec: number | null = null
let progressSliderFocusRestoreTimer: number | null = null

const clipCapture = usePlayerClipCapture({
  mediaTime: () => videoRef.value ? getAbsolutePlaybackTime(videoRef.value.currentTime) : currentTime.value,
  // HTMLVideoElement.currentTime is not reactive. Feed the state machine the
  // reactive playback clock instead, refreshing it from the live video element
  // when a press starts so consecutive clips never reuse a cached timestamp.
  currentTime,
  duration: computed(() => totalDurationSec.value),
  minDurationSec: 0.4,
  maxDurationSec: 6,
  longPressMs: 400,
  onClipReady: submitClipExport,
})
const clipCapturePhase = clipCapture.phase
const clipCaptureIsRecording = clipCapture.isRecording
const clipCaptureElapsedSec = clipCapture.elapsedSec
const clipCaptureProgress = clipCapture.progress
const captureQueue = useCuratedCaptureQueue()
let pendingCaptureJob: CaptureJob | undefined
const receiptJob = computed(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => {
  const jobs = captureQueue.jobs.value.filter(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ job => job.movie.id === props.movie.id && job.movie.playbackFileId === selectedFileId.value && job.phase !== 'ready')
  return jobs.find(job => job.phase === 'error' || job.phase === 'export-error') ?? jobs[jobs.length - 1]
})
const capturePreviewOpen = ref(false)
const captureLiveAnnouncement = computed(() => {
  const phase = clipCapturePhase.value
  if (phase === 'recording') return t('player.clipRecording')
  if (phase === 'processing') return clipExportError.value || t('player.clipProcessing')
  if (phase === 'success') return t('player.clipSavedToLibrary')
  if (phase === 'error') return clipExportError.value || t('player.clipExportFailed')
  const job = receiptJob.value
  if (job?.error) return job.error
  if (job?.committed) return t('curated.captureBatchSaved', { n: captureQueue.savedCount.value })
  return curatedCaptureError.value || curatedCaptureAnnouncement.value
})
const capturePreviewUrl = ref("")
function viewCapture(job: CaptureJob) {
  if (!job.candidate) return
  if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
  capturePreviewUrl.value = URL.createObjectURL(job.candidate.blob)
  capturePreviewOpen.value = true
}
watch(capturePreviewOpen, (open) => {
  if (open) return
  if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
  capturePreviewUrl.value = ""
})
function cancelCuratedPress() {
  clipCapture.cancelPress()
  if (pendingCaptureJob) captureQueue.dismiss(pendingCaptureJob)
  pendingCaptureJob = undefined
}
/** 重试保存当前分片采集，只把同来源结果加入时间轴。 */
async function retryCapture(job: CaptureJob) {
  const result = await captureQueue.submit(job)
  if (result.ok && props.movie.id === job.movie.id && job.movie.playbackFileId === selectedFileId.value) appendCuratedFrameMarker(result)
}

/** 进度条萃取帧标记：进入播放器按片加载；播放中新萃取实时追加 */
const frameMarkers = ref<FrameMarkerInput[]>([])
watch(() => captureQueue.jobs.value.filter(job => job.committed).map(job => job.key).join(','), /* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => {
  for (const job of captureQueue.jobs.value) if (job.committed && job.candidate && job.movie.id === props.movie.id && job.movie.playbackFileId === selectedFileId.value) appendCuratedFrameMarker(job.candidate)
})
const FRAME_MARKERS_PAGE_SIZE = 200

/** 播放源确定后按分片加载标记，丢弃切片或换片期间的迟到分页结果。 */
async function loadCuratedFrameMarkers() {
  const movieId = props.movie.id
  const fileId = selectedFileId.value
  const loadSeq = playbackLoadSeq
  const singleFile = (props.movie.fileCount ?? 1) <= 1
  try {
    const collected: FrameMarkerInput[] = []
    for (let offset = 0; ; offset += FRAME_MARKERS_PAGE_SIZE) {
      const page = await listCuratedFramesPage({
        movieId,
        limit: FRAME_MARKERS_PAGE_SIZE,
        offset,
      })
      collected.push(...page.items.filter((row) => {
        // 旧单文件标记兼容空 fileId，多文件标记须精确匹配来源。
        return row.fileId === fileId || (!row.fileId && singleFile)
      }).map((row) => {
        // 时间轴只接收帧标识与片内秒数。
        return { id: row.id, positionSec: row.positionSec }
      }))
      if (page.items.length === 0 || offset + page.items.length >= page.total) break
    }
    if (movieId === props.movie.id && fileId === selectedFileId.value && loadSeq === playbackLoadSeq) {
      frameMarkers.value = [...new Map([...collected, ...frameMarkers.value].map((marker) => {
        // 保留加载期间刚保存的标记，同时按 ID 去重。
        return [marker.id, marker] as const
      })).values()]
    }
  } catch {
    // 标记是增强展示，加载失败时静默降级为无标记
  }
}

function appendCuratedFrameMarker(saved: { id: string; positionSec: number }) {
  if (frameMarkers.value.some((marker) => marker.id === saved.id)) return
  frameMarkers.value = [...frameMarkers.value, { id: saved.id, positionSec: saved.positionSec }]
}

function onFrameMarkerSeek(sec: number) {
  void seekToAbsolutePlaybackTime(sec)
}

/** 锁定当前分片和时间准备截图或短片段采集。 */
function beginCuratedPress() {
  if (clipCapture.phase.value !== "idle") return
  const video = videoRef.value
  if (!video || video.seeking || video.readyState < 2) return
  currentTime.value = getAbsolutePlaybackTime(video.currentTime)
  pendingCaptureJob = captureQueue.prepare(video, captureMovie.value, currentTime.value)
  if (!pendingCaptureJob) {
    curatedCaptureError.value = t('curated.captureQueueFull')
    curatedCaptureAnnouncement.value = curatedCaptureError.value
    return
  }
  void playCuratedCaptureTriggerCue(curatedCaptureFeedbackSoundEnabled.value)
  curatedShutterActive.value = true
  if (curatedShutterTimer) clearTimeout(curatedShutterTimer)
  curatedShutterTimer = window.setTimeout(() => { curatedShutterActive.value = false }, 220)
  clipCapture.startPress()
}

async function savePendingCuratedFrame() {
  const job = pendingCaptureJob
  pendingCaptureJob = undefined
  if (!job) return { ok: false as const, reason: t('player.captureNoVideo') }
  return captureQueue.submit(job)
}

/** 冻结采集文件后发起片段导出并跟踪任务。 */
async function submitClipExport(input: { startSec: number; endSec: number }) {
  const generation = ++clipPollGeneration
  clipPollFailures = 0
  if (clipFeedbackDismissTimer !== null) window.clearTimeout(clipFeedbackDismissTimer)
  if (clipProcessingTimer !== null) window.clearTimeout(clipProcessingTimer)
  clipProcessingTimer = window.setTimeout(() => {
    if (generation !== clipPollGeneration || playbackDisposed || clipCapture.phase.value !== "processing") return
    clipPollGeneration++
    failClipExport(t("player.clipExportTimedOut"))
  }, CLIP_PROCESSING_TIMEOUT_MS)
  const movieId = pendingCaptureJob?.movie.id ?? props.movie.id
  const clipFileId = pendingCaptureJob?.movie.playbackFileId ?? selectedFileId.value
  clipExportError.value = ""
  clipExportUrl.value = ""
  clipExportTask.value = null
  try {
    const video = videoRef.value
    if (!video) {
      throw new Error(t("player.captureNoVideo"))
    }
    const frameResult = await savePendingCuratedFrame()
    if (!frameResult.ok) {
      throw new Error(frameResult.reason)
    }
    if (generation !== clipPollGeneration || playbackDisposed) return
    if (movieId === props.movie.id) appendCuratedFrameMarker(frameResult)
    const task = await libraryService.createMovieClip(movieId, {
      fileId: clipFileId,
      format: clipFormat.value,
      startSec: input.startSec,
      endSec: input.endSec,
      fps: 10,
      width: 640,
      curatedFrameId: frameResult.id,
    })
    if (generation !== clipPollGeneration || playbackDisposed) return
    if (!task?.taskId) throw new Error(t("player.clipExportFailed"))
    clipExportTask.value = task
    clipCapture.taskId.value = task.taskId
    await pollClipExportTask(task.taskId, generation)
  } catch (err) {
    if (generation !== clipPollGeneration || playbackDisposed) return
    failClipExport(err instanceof Error ? err.message : t("player.clipExportUnavailable"))
  }
}

async function pollClipExportTask(taskId: string, generation = clipPollGeneration) {
  if (generation !== clipPollGeneration || playbackDisposed) return
  if (clipPollTimer !== null) window.clearTimeout(clipPollTimer)
  let task: import("@/api/types").TaskDTO
  try {
    task = await libraryService.getTaskStatus(taskId)
    if (generation !== clipPollGeneration || playbackDisposed) return
    clipPollFailures = 0
    clipExportError.value = ""
  } catch (err) {
    if (generation !== clipPollGeneration || playbackDisposed) return
    clipPollFailures++
    if ((err instanceof HttpClientError && !err.retryable) || clipPollFailures >= CLIP_STATUS_MAX_FAILURES) {
      failClipExport(t("player.clipStatusUnavailable"))
      return
    }
    clipExportError.value = t('curated.clipStatusRetrying')
    clipPollTimer = window.setTimeout(() => void pollClipExportTask(taskId, generation), Math.min(30_000, 1000 * 2 ** Math.min(clipPollFailures, 5)))
    return
  }
  clipExportTask.value = task
  if (task.status === "completed") {
    clearClipProcessingTimer()
    const artifactUrl = typeof task.metadata?.artifactUrl === "string" ? task.metadata.artifactUrl : ""
    clipExportUrl.value = artifactUrl
    clipCapture.phase.value = artifactUrl ? "success" : "error"
    if (artifactUrl) {
      scheduleClipFeedbackDismiss(1600)
    } else {
      clipExportError.value = t("player.clipExportMissingArtifact")
      scheduleClipFeedbackDismiss(3600)
    }
    return
  }
  if (["failed", "partial_failed", "cancelled"].includes(task.status)) {
    failClipExport(task.errorMessage || task.message || t("player.clipExportFailed"))
    return
  }
  clipPollTimer = window.setTimeout(() => void pollClipExportTask(taskId, generation), document.visibilityState === "hidden" ? 5000 : 1000)
}

function clearClipProcessingTimer() {
  if (clipProcessingTimer !== null) window.clearTimeout(clipProcessingTimer)
  clipProcessingTimer = null
}

function failClipExport(message: string) {
  if (clipPollTimer !== null) window.clearTimeout(clipPollTimer)
  clipPollTimer = null
  clearClipProcessingTimer()
  clipExportError.value = message
  clipCapture.phase.value = "error"
  scheduleClipFeedbackDismiss(3600)
}

function scheduleClipFeedbackDismiss(delayMs: number) {
  if (clipFeedbackDismissTimer !== null) window.clearTimeout(clipFeedbackDismissTimer)
  clipFeedbackDismissTimer = window.setTimeout(() => {
    clipCapture.reset()
    clipExportTask.value = null
    clipExportUrl.value = ""
    clipExportError.value = ""
    clipFeedbackDismissTimer = null
  }, delayMs)
}
/** 捕获文件身份和时间，异步提取该来源的高清帧。 */
async function extractSourceFrame() {
  const movie = { ...captureMovie.value, actors: [...props.movie.actors] }
  const position = getAbsolutePlaybackTime(videoRef.value?.currentTime ?? currentTime.value)
  const job = captureQueue.prepareSource(movie, position, /* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => libraryService.extractMovieFrame(movie.id, position, movie.playbackFileId))
  if (!job) { curatedCaptureError.value = t('curated.captureQueueFull'); return }
  const result = await captureQueue.submit(job)
  if (result.ok && props.movie.id === movie.id) appendCuratedFrameMarker(result)
}

async function cancelClipExport() {
  const taskId = clipCapture.taskId.value
  if (!taskId) return
  try {
    await libraryService.cancelMovieClip(taskId)
    clipPollGeneration++
    if (clipPollTimer !== null) clearTimeout(clipPollTimer)
    clearClipProcessingTimer()
    clipCapture.reset()
    clipExportError.value = ''
  } catch { clipExportError.value = t('curated.clipCancelFailed') }
}

/** 播放中整页鼠标静止一段时间后隐藏控件与指针；只有再次移动鼠标才恢复 */
const IDLE_HIDE_MS = 5000
const immersiveChrome = usePlayerImmersiveChrome({
  hasPlayback: computed(() => Boolean(playbackSrc.value)),
  isPlaying,
  hideDelayMs: IDLE_HIDE_MS,
})
const chromeVisible = immersiveChrome.chromeVisible
const immersiveFeedback = immersiveChrome.feedback
const scheduleChromeIdleHide = immersiveChrome.scheduleChromeIdleHide
const clearIdleHideTimer = immersiveChrome.clearIdleHideTimer

function resolvePlaybackFeedbackLabel(action: "play" | "pause") {
  return action === "play" ? t("player.feedbackPlay") : t("player.feedbackPause")
}

function showPlaybackFeedbackIfChromeHidden(action: "play" | "pause") {
  if (chromeVisible.value) return
  immersiveChrome.showPlaybackFeedback(action, resolvePlaybackFeedbackLabel(action))
}

function showVolumeFeedbackIfChromeHidden(percent: number) {
  if (chromeVisible.value) return
  immersiveChrome.showVolumeFeedback(percent)
}

const CHROME_LAYER_TRANSITION =
  "transition-opacity duration-300 ease-out motion-reduce:transition-none"

const chromeLayerVisibleClass = computed(() =>
  chromeVisible.value
    ? "pointer-events-auto opacity-100"
    : "pointer-events-none opacity-0 has-[:focus-visible]:pointer-events-auto has-[:focus-visible]:opacity-100",
)

const surfaceCursorClass = computed(() =>
  playbackSrc.value && isPlaying.value && !chromeVisible.value ? "cursor-none" : "",
)

/** 子层 cursor-pointer 会盖过父级 cursor-none，播放中隐藏 UI 时需一并关掉 */
const videoAreaCursorClass = computed(() => {
  if (!playbackSrc.value) return ""
  if (isPlaying.value && !chromeVisible.value) return "cursor-none"
  return "cursor-pointer"
})

watch(isPlaying, (playing) => {
  if (!playing) {
    clearIdleHideTimer()
  } else if (playbackSrc.value) {
    scheduleChromeIdleHide()
  }
})

function stopPlaybackClockSyncLoop() {
  if (playbackClockSyncIntervalId !== null) {
    clearInterval(playbackClockSyncIntervalId)
    playbackClockSyncIntervalId = null
  }
}

function resetPlaybackClockSyncSample() {
  lastAuthoritativePlaybackTimeSec = null
}

function shouldRunPlaybackClockSyncLoop(): boolean {
  return Boolean(
    playbackSrc.value && (isPlaying.value || optimisticSeekTargetSec.value != null || isPlaybackWaiting.value),
  )
}

function readAuthoritativePlaybackClockSample():
  | { absoluteTimeSec: number; advanced: boolean }
  | null {
  const v = videoRef.value
  if (!v || !playbackSrc.value) return null
  const absoluteTimeSec = clampAbsolutePlaybackTarget(getAbsolutePlaybackTime(v.currentTime))
  const previous = lastAuthoritativePlaybackTimeSec
  const advanced = hasAuthoritativeClockMoved(previous, absoluteTimeSec)
  lastAuthoritativePlaybackTimeSec = absoluteTimeSec
  return {
    absoluteTimeSec,
    advanced,
  }
}

function reconcileDisplayedPlaybackClock() {
  const v = videoRef.value
  const sample = readAuthoritativePlaybackClockSample()
  if (!v || !sample) return

  const canClearStaleOptimisticSeek = sample.advanced || !isPlaybackWaiting.value
  clearOptimisticSeekState(sample.absoluteTimeSec, {
    allowStaleDriftClear: canClearStaleOptimisticSeek,
  })

  if (
    shouldReconcileDisplayedPlaybackTime({
      displayedTimeSec: currentTime.value,
      authoritativeTimeSec: sample.absoluteTimeSec,
      optimisticSeekTargetSec: optimisticSeekTargetSec.value,
      isScrubbingProgress: isScrubbingProgress.value,
      isPlaybackWaiting: isPlaybackWaiting.value,
      authoritativeClockAdvanced: sample.advanced,
    })
  ) {
    currentTime.value = sample.absoluteTimeSec
  }

  if (sample.advanced && v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) {
    isPlaybackWaiting.value = false
  }
}

function syncPlaybackClockLoopState() {
  stopPlaybackClockSyncLoop()
  if (!shouldRunPlaybackClockSyncLoop()) {
    if (!playbackSrc.value) {
      resetPlaybackClockSyncSample()
    }
    return
  }
  playbackClockSyncIntervalId = window.setInterval(() => {
    reconcileDisplayedPlaybackClock()
  }, PLAYBACK_CLOCK_SYNC_INTERVAL_MS)
}

watch([isPlaying, playbackSrc, optimisticSeekTargetSec, isPlaybackWaiting], () => {
  syncPlaybackClockLoopState()
}, { immediate: true })

function stopSessionDiagnosticsPoll() {
  if (sessionDiagnosticsPollId !== null) {
    window.clearInterval(sessionDiagnosticsPollId)
    sessionDiagnosticsPollId = null
  }
}

function markHlsSeekKind(kind: "reuse" | "swap") {
  sessionDiagnostics.value = {
    ...sessionDiagnostics.value,
    lastSeekKind: kind,
  }
}

async function refreshSessionDiagnostics(sessionId: string, gen: number) {
  const status = await libraryService.getPlaybackSession(sessionId)
  if (gen !== sessionDiagnosticsPollGen) return
  if (!status) return
  sessionUnavailable = ["expired", "failed", "stopped", "closed", "replaced"].includes(status.state ?? "")
  if (sessionUnavailable && isPlaying.value && !hlsRecoveryInFlight) void recoverHlsPlayback("session")
  const localKind = sessionDiagnostics.value.lastSeekKind
  const written = status.writtenDurationSec
  sessionDiagnostics.value = {
    encoderSpeed: status.encoderSpeed?.trim() || sessionDiagnostics.value.encoderSpeed,
    writtenDurationSec:
      written != null && Number.isFinite(written) ? written : sessionDiagnostics.value.writtenDurationSec,
    lastSeekKind: localKind === "reuse" ? "reuse" : status.lastSeekKind?.trim() || localKind,
  }
}

function syncSessionDiagnosticsPoll() {
  stopSessionDiagnosticsPoll()
  const sessionId = playbackDescriptor.value?.sessionId?.trim() || ""
  if (!sessionId || playbackDescriptor.value?.mode !== "hls") {
    sessionDiagnosticsPollGen += 1
    sessionDiagnostics.value = {
      encoderSpeed: "",
      writtenDurationSec: null,
      lastSeekKind: "",
    }
    return
  }
  const gen = ++sessionDiagnosticsPollGen
  void refreshSessionDiagnostics(sessionId, gen)
  sessionDiagnosticsPollId = window.setInterval(() => {
    void refreshSessionDiagnostics(sessionId, gen)
  }, SESSION_DIAGNOSTICS_POLL_MS)
}

watch(
  () => playbackDescriptor.value?.sessionId,
  () => {
    syncSessionDiagnosticsPoll()
  },
  { immediate: true },
)

watch(
  playbackSrc,
  async (src) => {
    frameStepper.reset()
    closePlayerContextMenu()
    if (!src) {
      videoAspectRatio.value = undefined
      detailedStatsVisible.value = false
      resetPlaybackStats()
    }
    await syncVideoSource()
    if (!src) {
      clearIdleHideTimer()
      chromeVisible.value = true
      isPipActive.value = false
      return
    }
    await nextTick()
    syncPipActiveFromDocument()
  },
  { immediate: true },
)

watch(
  [videoRef, playbackRate, playbackSrc],
  () => {
    applyPlaybackRateToVideo()
  },
  { immediate: true },
)

watch(
  () => props.movie.id,
  () => {
    playbackRate.value = 1
  },
)

async function destroyHlsInstance() {
  detachHlsStatsListeners?.()
  detachHlsStatsListeners = null
  if (hlsInstance) {
    hlsInstance.destroy()
    hlsInstance = null
  }
}

async function syncVideoSource() {
  const attachSeq = ++sourceAttachSeq
  const src = playbackSrc.value?.trim() ?? ""
  const mode = playbackDescriptor.value?.mode ?? "direct"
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
  const v = videoRef.value
  if (!v) return
  if (mode === "direct" && playbackDescriptor.value?.canDirectPlay === false) {
    playbackError.value = t("player.decodeError")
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
      refreshPlaybackStatsFromVideo()
      void tryStartPlaybackIfRequested()
      return
    }
    try {
      const Hls = await loadHlsLibrary()
      if (playbackDisposed || attachSeq !== sourceAttachSeq || playbackSrc.value !== src || videoRef.value !== v || playbackDescriptor.value?.mode !== "hls") {
        return
      }
      if (!Hls.isSupported()) {
        await fallbackHlsToDirect("hls.js unsupported in this browser")
        return
      }
      const player = new Hls(buildHlsPlaybackConfig())
      bindHlsStats(player, Hls.Events, {
        onManifestParsed: () => {
          if (videoRef.value !== v || playbackDescriptor.value?.mode !== "hls") return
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
  refreshPlaybackStatsFromVideo()
}

/** 按自动播放或换流恢复请求起播，使用实际编码档选择有界的连续缓冲等待。 */
async function tryStartPlaybackIfRequested(): Promise<boolean> {
  const v = videoRef.value
  if (!v || !playbackSrc.value) return false

  const shouldHandleRouteAutoplay =
    props.autoplay && autoplayConsumedForMovieId.value !== props.movie.id
  const shouldResumePlayback = resumePlaybackWhenReady
  if (!shouldHandleRouteAutoplay && !shouldResumePlayback) {
    return false
  }

  const playbackMode: SessionPlaybackMode = playbackDescriptor.value?.mode === "hls" ? "hls" : "direct"
  if (
    shouldDeferPlaybackStartUntilCurrentData({
      readyState: v.readyState,
      haveCurrentData: HTMLMediaElement.HAVE_CURRENT_DATA,
      playbackMode,
      resumeRequested: shouldResumePlayback,
    })
  ) {
    isPlaybackWaiting.value = true
    return false
  }

  if (shouldHandleRouteAutoplay) {
    autoplayConsumedForMovieId.value = props.movie.id
  }
  resumePlaybackWhenReady = false
  playbackError.value = ""

  if (playbackMode === "hls" && hlsStartupBufferPending) {
    const waitGen = hlsWindowWaitGeneration
    isPlaybackWaiting.value = true
    const startupBuffer = hlsStartupBufferOptions(playbackDescriptor.value?.transcodeProfile)
    await waitForPlaybackBuffer(v, startupBuffer.seconds, {
      timeoutMs: startupBuffer.timeoutMs,
      remainingSec: Math.max(0, totalDurationSec.value - getAbsolutePlaybackTime()),
      // 换片、换流或卸载后丢弃本轮缓冲等待，避免旧请求触发起播。
      isAborted: () => waitGen !== hlsWindowWaitGeneration || videoRef.value !== v,
    })
    if (waitGen !== hlsWindowWaitGeneration || videoRef.value !== v || !playbackSrc.value) {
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
      isPlaybackWaiting.value = true
      return false
    }
    playbackError.value = shouldHandleRouteAutoplay
      ? t("player.autoplayBlocked")
      : t("player.playStartError")
    return false
  }
}

function syncSrc() {
  clearTimeout(hlsRecoveryTimer)
  hlsRecovery.reset()
  hlsRecoveryInFlight = false
  sessionUnavailable = false
  playbackRollback = null
  stopPlaybackClockSyncLoop()
  resetPlaybackClockSyncSample()
  flushScheduledPlaybackSessionCleanup()
  void releasePlaybackSession(playbackDescriptor.value?.sessionId)
  playbackError.value = ""
  isResolvingPlayback.value = true
  isPlaybackWaiting.value = false
  optimisticSeekTargetSec.value = null
  currentTime.value = 0
  duration.value = 0
  bufferedUntilSec.value = 0
  progressSliderValue.value = [0]
  isScrubbingProgress.value = false
  scrubPreviewTimeSec.value = null
  playbackDescriptor.value = null
  playbackSrc.value = null
  void loadPlayback()
}

/** 解析当前文件并恢复其进度，忽略被替换的播放请求。 */
async function loadPlayback() {
  const { seq, signal } = beginPlaybackRequest()
  hlsWindowWaitGeneration += 1
  const movieId = props.movie.id.trim()
  if (!movieId) {
    if (seq === playbackLoadSeq) {
      isResolvingPlayback.value = false
    }
    playbackDescriptor.value = null
    playbackSrc.value = null
    return
  }
  try {
    const requestedStartSec = parseResumeSecondsFromQuery(route.query.t)
    let descriptor = await libraryService.getMoviePlayback(movieId, { fileId: selectedFileId.value, startPositionSec: requestedStartSec, signal })
    if (playbackDisposed || seq !== playbackLoadSeq) {
      await releasePlaybackSession(descriptor?.sessionId)
      return
    }
    const storedProgress = getProgress(movieId, descriptor?.fileId ?? selectedFileId.value)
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
        const reseekedDescriptor = await libraryService.createPlaybackSession(
          movieId,
          "hls",
          Math.max(0, wantsStartSec),
          signal,
          descriptor?.fileId ?? selectedFileId.value,
        )
        if (descriptor.sessionId) {
          await releasePlaybackSession(descriptor.sessionId)
        }
        descriptor = reseekedDescriptor
      }
    }
    if (movieId !== props.movie.id.trim() || seq !== playbackLoadSeq) {
      if (descriptor?.sessionId) {
        await releasePlaybackSession(descriptor.sessionId)
      }
      return
    }
    playbackDescriptor.value = descriptor
    void loadCuratedFrameMarkers()
    playbackSrc.value = descriptor ? resolveMoviePlaybackSourceUrl(movieId, descriptor.url) : null
    duration.value = resolveTotalDurationSec(descriptor, 0)
    currentTime.value = playbackTimelineOffsetSec(descriptor)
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
    if (movieId !== props.movie.id.trim() || seq !== playbackLoadSeq) {
      return
    }
    playbackDescriptor.value = null
    playbackSrc.value = null
    playbackError.value = t("player.errGeneric")
  } finally {
    if (seq === playbackLoadSeq) {
      isResolvingPlayback.value = false
    }
  }
}

/** 为相同文件回退直连，释放旧 HLS 资源。 */
async function fallbackHlsToDirect(reason?: string) {
  if (hlsDirectFallbackInFlight) return
  const current = playbackDescriptor.value
  const movieId = props.movie.id.trim()
  if (!current || current.mode !== "hls" || !movieId) return
  if (!canDirectPlaySource(current, resolvePlaybackCapabilities().mp4VideoCodecs) || current.reasonCode === "source_timestamps_unstable") {
    isPlaybackWaiting.value = false
    playbackError.value = t("player.decodeError")
    return
  }

  hlsDirectFallbackInFlight = true
  try {
    bufferedUntilSec.value = 0
    markPlaybackReady()
    const absolutePositionSec = getAbsolutePlaybackTime()
    const shouldResumePlayback = isPlaying.value && !videoRef.value?.paused
    const fallbackUrl = moviePlaybackAbsoluteUrl(movieId, selectedFileId.value)
    await destroyHlsInstance()
    schedulePlaybackSessionCleanup(current.sessionId)
    resumeAppliedForMovieId.value = null
    if (shouldResumePlayback) {
      resumePlaybackWhenReady = true
    }
    playbackDescriptor.value = {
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
    playbackSrc.value = fallbackUrl
    currentTime.value = absolutePositionSec
    playbackError.value = ""
    pushAppToast(reason?.trim() || t("player.hlsFallbackToDirect"), { variant: "warning", durationMs: 5200 })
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
  const failedId = playbackDescriptor.value?.sessionId
  if (previous.descriptor.sessionId) playbackSessionCleanupIds.delete(previous.descriptor.sessionId)
  playbackDescriptor.value = { ...previous.descriptor, resumePositionSec: previous.position }
  playbackSrc.value = resolveMoviePlaybackSourceUrl(props.movie.id, previous.descriptor.url)
  resumeAppliedForMovieId.value = null
  resumePlaybackWhenReady = previous.resume
  currentTime.value = previous.position
  optimisticSeekTargetSec.value = null
  isResolvingPlayback.value = false
  isSwitchingPlaybackSession.value = false
  playbackError.value = ""
  if (failedId !== previous.descriptor.sessionId) void releasePlaybackSession(failedId)
  pushAppToast(t("player.errGeneric"), { variant: "warning" })
  return true
}

async function recoverHlsPlayback(type: string) {
  const descriptor = playbackDescriptor.value
  const v = videoRef.value
  if (playbackDisposed || hlsRecoveryInFlight || descriptor?.mode !== "hls" || !v) return
  const action = hlsRecovery.next(type)
  clearTimeout(hlsRecoveryTimer)
  if (action === "failed") {
    isPlaybackWaiting.value = false
    playbackError.value = t("player.playStartError")
    resumePlaybackWhenReady = false
    v.pause()
    return
  }
  hlsRecoveryInFlight = true
  const movieId = props.movie.id
  const shouldResume = resumePlaybackWhenReady || isPlaying.value || !v.paused
  playbackError.value = ""
  isPlaybackWaiting.value = true
  resumePlaybackWhenReady = shouldResume
  try {
    if (action === "network" && hlsInstance?.startLoad) {
      hlsInstance.startLoad(v.currentTime)
    } else if (action === "media" && hlsInstance?.recoverMediaError) {
      hlsInstance.recoverMediaError()
    } else {
      if (action !== "session") hlsRecovery.next("session")
      const pending = seekToAbsolutePlaybackTime(getAbsolutePlaybackTime(), { forceSessionSwap: true, resumeAfterSwap: shouldResume })
      const requestSeq = playbackLoadSeq
      await pending
      if (playbackDisposed || movieId !== props.movie.id || requestSeq !== playbackLoadSeq) return
      if (playbackDescriptor.value?.sessionId === descriptor.sessionId) {
        playbackError.value = t("player.playStartError")
        isPlaybackWaiting.value = false
        return
      }
      // An expired session cannot be used for rollback.
      playbackRollback = null
      sessionUnavailable = false
    }
    const sessionId = playbackDescriptor.value?.sessionId
    hlsRecoveryTimer = setTimeout(() => {
      if (!playbackDisposed && playbackDescriptor.value?.sessionId === sessionId) void recoverHlsPlayback("session")
    }, 8000)
  } catch {
    if (!playbackDisposed && movieId === props.movie.id) {
      playbackError.value = t("player.playStartError")
      isPlaybackWaiting.value = false
    }
  } finally {
    hlsRecoveryInFlight = false
  }
}

/** 将实际播放位置保存到当前文件，并刷新作品历史。 */
function flushPlaybackProgress() {
  const v = videoRef.value
  if (!v || !playbackSrc.value) return
  const durRaw = resolveTotalDurationSec(playbackDescriptor.value, Number.isFinite(v.duration) ? v.duration : 0)
  const dur = Number.isFinite(durRaw) && durRaw > 0 ? durRaw : 0
  const pos = getAbsolutePlaybackTime()
  if (!Number.isFinite(pos) || pos < 0) return
  saveProgress(props.movie.id, pos, dur, selectedFileId.value)
  recordMoviePlayed(props.movie.id)
  void watchTimeTracker.flush(pos).catch(() => {
    // Best effort: progress save should not be blocked by analytics sync.
  })
  publishActivePlaybackSession()
}

/** 清除已消费的续播参数，后台完成加载不能把用户导航回播放器。 */
function stripTFromRoute() {
  if (!props.foreground) return
  if (route.query.t === undefined || route.query.t === null || route.query.t === "") return
  const nextQuery = { ...route.query }
  delete nextQuery.t
  void router.replace({
    name: "player",
    params: { id: props.movie.id },
    query: nextQuery,
    hash: route.hash,
  })
}

watch(
  () => props.movie.id,
  async () => {
    cancelCuratedPress()
    capturePreviewOpen.value = false
    clipPollGeneration++
    clipCapture.reset()
    if (clipPollTimer !== null) clearTimeout(clipPollTimer)
    if (clipFeedbackDismissTimer !== null) clearTimeout(clipFeedbackDismissTimer)
    clearClipProcessingTimer()
    const mediaTimeSec = videoRef.value ? getAbsolutePlaybackTime(videoRef.value.currentTime) : currentTime.value
    void watchTimeTracker.reset(props.movie.id, mediaTimeSec).catch(() => {})
    autoplayConsumedForMovieId.value = null
    resumeAppliedForMovieId.value = null
    lastProgressSaveAt = 0
    moviePlaybackStartedAtMs = 0
    restartedFromNearEnd = false
    frameMarkers.value = []
    syncSrc()
    await nextTick()
    await syncVideoSource()
    videoRef.value?.load()
  },
  { immediate: true },
)

function onVisibilityChange() {
  if (document.visibilityState === "hidden") cancelCuratedPress()
  if (document.visibilityState === "hidden") {
    flushPlaybackProgress()
  }
}

function onWindowBeforeUnload() {
  flushPlaybackProgress()
}

onMounted(() => {
  const probe = document.createElement("video")
  if (!canPlayHlsNatively(probe)) {
    preloadHlsLibrary()
  }
  document.addEventListener("fullscreenchange", onDocumentFullscreenChange)
  window.addEventListener("keydown", onPlaybackKeydown)
  window.addEventListener("keyup", onPlaybackKeyup)
  window.addEventListener("mousemove", immersiveChrome.onPageMouseMove, { passive: true })
  document.addEventListener("visibilitychange", onVisibilityChange)
  window.addEventListener("beforeunload", onWindowBeforeUnload)
  window.addEventListener("blur", cancelCuratedPress)
})

onBeforeUnmount(() => {
  if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
  clearTimeout(hlsRecoveryTimer)
  playbackDisposed = true
  playbackLoadSeq += 1
  sourceAttachSeq += 1
  playbackRequest?.abort()
  sessionDiagnosticsPollGen += 1
  hlsWindowWaitGeneration += 1
  flushPlaybackProgress()
  stopCurrentVideoPlaybackPipeline()
})

onUnmounted(() => {
  flushPlaybackProgress()
  flushScheduledPlaybackSessionCleanup()
  void releasePlaybackSession(playbackDescriptor.value?.sessionId)
  void destroyHlsInstance()
  document.removeEventListener("fullscreenchange", onDocumentFullscreenChange)
  window.removeEventListener("keydown", onPlaybackKeydown)
  window.removeEventListener("keyup", onPlaybackKeyup)
  window.removeEventListener("mousemove", immersiveChrome.onPageMouseMove)
  document.removeEventListener("visibilitychange", onVisibilityChange)
  window.removeEventListener("beforeunload", onWindowBeforeUnload)
  window.removeEventListener("blur", cancelCuratedPress)
  stopPlaybackClockSyncLoop()
  stopSessionDiagnosticsPoll()
  if (clipPollTimer !== null) clearTimeout(clipPollTimer)
  if (clipFeedbackDismissTimer !== null) clearTimeout(clipFeedbackDismissTimer)
  clearClipProcessingTimer()
  disposeCuratedCaptureFeedbackAudio()
  resetPlaybackClockSyncSample()
  clearIdleHideTimer()
  immersiveChrome.dispose()
  clearTouchLongPressTimer()
  if (touchSingleTapTimer !== null) clearTimeout(touchSingleTapTimer)
  if (touchTapHudTimer !== null) clearTimeout(touchTapHudTimer)
  if (videoRef.value) {
    videoRef.value.removeEventListener("webkitbeginfullscreen", onWebKitBeginFullscreen)
    videoRef.value.removeEventListener("webkitendfullscreen", onWebKitEndFullscreen)
  }
  if (curatedShutterTimer) clearTimeout(curatedShutterTimer)
  if (progressSliderFocusRestoreTimer) clearTimeout(progressSliderFocusRestoreTimer)
  stopFpsTracking()
  closePlayerContextMenu()
})

function resolveTotalDurationSec(
  descriptor: PlaybackDescriptorDTO | null = playbackDescriptor.value,
  mediaDurationSec: number = duration.value,
): number {
  return resolvePlaybackTotalDurationSec(descriptor, mediaDurationSec)
}

const totalDurationSec = computed(() => resolveTotalDurationSec())

usePlayerMediaSession({
  active: computed(() => Boolean(props.foreground && playbackSrc.value)),
  title: computed(() => props.movie.title || props.movie.code),
  artist: computed(() => props.movie.actors.join(", ")),
  album: computed(() => props.movie.studio || ""),
  artworkUrl: computed(() => props.movie.coverUrl || props.movie.thumbUrl || ""),
  isPlaying,
  currentTime,
  duration: totalDurationSec,
  playbackRate,
  canPrevious: computed(() => Boolean(playlistPrevious.value)),
  canNext: computed(() => Boolean(playlistNext.value)),
  onPlay: () => {
    const v = videoRef.value
    if (v && v.paused) void togglePlayPause()
  },
  onPause: () => {
    const v = videoRef.value
    if (v && !v.paused) void togglePlayPause()
  },
  onSeekDelta: (deltaSec) => seekDelta(deltaSec),
  onSeekTo: (targetSec) => {
    void seekToAbsolutePlaybackTime(targetSec)
  },
  onPrevious: () => openPlaylistPrevious(),
  onNext: () => openPlaylistNext(),
})

const displayedCurrentTimeSec = computed(() =>
  isScrubbingProgress.value && scrubPreviewTimeSec.value != null
    ? scrubPreviewTimeSec.value
    : currentTime.value,
)

const progressPercent = computed(() => {
  const total = totalDurationSec.value
  if (!total) return 0
  return Math.max(0, Math.min(100, (currentTime.value / total) * 100))
})

const playedTrackPercent = computed(() => {
  const total = totalDurationSec.value
  if (!total) return 0
  const playedSec = normalizeProgressTargetSec(progressSliderValue.value[0] ?? currentTime.value)
  return Math.max(0, Math.min(100, (playedSec / total) * 100))
})

const bufferedTrackPercent = computed(() => {
  const total = totalDurationSec.value
  if (!total) return 0
  return Math.max(playedTrackPercent.value, Math.min(100, (bufferedUntilSec.value / total) * 100))
})

const bufferedAheadStyle = computed(() => {
  const left = playedTrackPercent.value
  const width = Math.max(0, bufferedTrackPercent.value - left)
  return {
    left: `${left}%`,
    width: `${width}%`,
  }
})

/** 实际记忆的音量档位（静音时仍保留，用于取消静音后恢复） */
const volumePercent = computed(() => volume.value[0] ?? 0)
/** 静音时滑块与百分比显示为 0，避免与「有声但静音」状态不一致 */
const volumeSliderDisplay = computed(() =>
  playbackMuted.value ? [0] : volume.value,
)
const volumePercentLabel = computed(() =>
  playbackMuted.value ? 0 : volumePercent.value,
)
const volumeIconIsMuted = computed(
  () => volumePercent.value <= 0 || playbackMuted.value,
)

function onTimeUpdate() {
  const v = videoRef.value
  if (!v) return
  if (!v.paused && v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) clearTimeout(hlsRecoveryTimer)
  currentTime.value = getAbsolutePlaybackTime(v.currentTime)
  watchTimeTracker.onTimeUpdate(currentTime.value)
  syncBufferedRangeFromVideo()
  clearOptimisticSeekIfSettled(currentTime.value)
  if (v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) {
    isPlaybackWaiting.value = false
  }
  publishActivePlaybackSession()
  const now = Date.now()
  if (now - lastProgressSaveAt < PROGRESS_SAVE_INTERVAL_MS) return
  lastProgressSaveAt = now
  flushPlaybackProgress()
}

/** 媒体就绪后按当前文件进度和显式目标定位。 */
function onLoadedMetadata() {
  syncVideoAspectRatio()
  const v = videoRef.value
  if (!v) return
  applyPlaybackRateToVideo()
  markPlaybackReady()
  const videoDuration = Number.isFinite(v.duration) ? v.duration : 0
  duration.value = resolveTotalDurationSec(playbackDescriptor.value, videoDuration)
  refreshPlaybackStatsFromVideo()
  startFpsTracking()
  const pct = volume.value[0] ?? 100
  v.volume = pct / 100
  v.muted = playbackMuted.value
  syncBufferedRangeFromVideo()
  publishActivePlaybackSession()

  const fromQuery = parseResumeSecondsFromQuery(route.query.t)
  const targetSec = resolvePreferredPlaybackTargetSec(
    fromQuery,
    playbackDescriptor.value,
    getProgress(props.movie.id, selectedFileId.value)?.positionSec,
    totalDurationSec.value,
  )

  if (playbackDescriptor.value?.mode === "hls") {
    if (resumeAppliedForMovieId.value !== props.movie.id && targetSec !== undefined) {
      const localSeekTarget = resolveHlsLocalSeekTargetSec(
        targetSec,
        playbackDescriptor.value?.startPositionSec,
      )
      if (
        localSeekTarget !== undefined &&
        Math.abs((Number.isFinite(v.currentTime) ? v.currentTime : 0) - localSeekTarget) > 0.25
      ) {
        v.currentTime = localSeekTarget
      }
      currentTime.value = getAbsolutePlaybackTime(localSeekTarget ?? v.currentTime)
      resumeAppliedForMovieId.value = props.movie.id
    } else {
      currentTime.value = getAbsolutePlaybackTime(v.currentTime)
      resumeAppliedForMovieId.value = props.movie.id
    }
    if (fromQuery !== undefined) {
      stripTFromRoute()
    }
    void tryStartPlaybackIfRequested()
    return
  }

  const dur = totalDurationSec.value
  if (resumeAppliedForMovieId.value === props.movie.id) return
  if (dur <= 0) return

  if (targetSec === undefined) {
    resumeAppliedForMovieId.value = props.movie.id
    if (fromQuery !== undefined) {
      stripTFromRoute()
    }
    void tryStartPlaybackIfRequested()
    return
  }

  const clamped = Math.min(Math.max(0, targetSec), Math.max(0, dur - 0.25))
  v.currentTime = clamped
  currentTime.value = clamped
  resumeAppliedForMovieId.value = props.movie.id
  stripTFromRoute()
  void tryStartPlaybackIfRequested()
}

function normalizeProgressTargetSec(rawValue: number): number {
  return normalizePlaybackProgressTargetSec(rawValue, totalDurationSec.value)
}

function syncBufferedRangeFromVideo() {
  const v = videoRef.value
  const descriptor = playbackDescriptor.value
  const total = totalDurationSec.value
  if (!v || !descriptor || !playbackSrc.value || total <= 0) {
    bufferedUntilSec.value = 0
    return
  }

  const ranges = v.buffered
  if (!ranges || ranges.length <= 0) {
    bufferedUntilSec.value = 0
    return
  }

  const absoluteCurrent = getAbsolutePlaybackTime(v.currentTime, descriptor)
  let matchedEndSec = 0
  let nearestAheadStartSec = Number.POSITIVE_INFINITY
  let nearestAheadEndSec = 0

  for (let index = 0; index < ranges.length; index += 1) {
    const absoluteStart = getAbsolutePlaybackTime(ranges.start(index), descriptor)
    const absoluteEnd = getAbsolutePlaybackTime(ranges.end(index), descriptor)
    if (absoluteCurrent >= absoluteStart - 0.35 && absoluteCurrent <= absoluteEnd + 0.35) {
      matchedEndSec = Math.max(matchedEndSec, absoluteEnd)
      continue
    }
    if (absoluteStart > absoluteCurrent && absoluteStart < nearestAheadStartSec) {
      nearestAheadStartSec = absoluteStart
      nearestAheadEndSec = absoluteEnd
    }
  }

  const nextBufferedEnd = matchedEndSec || nearestAheadEndSec || 0
  bufferedUntilSec.value = Math.min(total, Math.max(0, nextBufferedEnd))
}

function syncProgressSliderFromPlayback() {
  if (isScrubbingProgress.value) return
  progressSliderValue.value = [normalizeProgressTargetSec(currentTime.value)]
}

function clearOptimisticSeekState(
  absoluteTimeSec: number = currentTime.value,
  options: { allowStaleDriftClear?: boolean } = {},
) {
  const target = optimisticSeekTargetSec.value
  if (target == null) return
  if (!options.allowStaleDriftClear) {
    if (Math.abs(absoluteTimeSec - target) <= 1) {
      optimisticSeekTargetSec.value = null
    }
    return
  }
  optimisticSeekTargetSec.value = clearOptimisticSeekTargetIfSettled(target, absoluteTimeSec)
}

function clearOptimisticSeekIfSettled(absoluteTimeSec: number = currentTime.value) {
  clearOptimisticSeekState(absoluteTimeSec)
}

function markPlaybackReady() {
  isPlaybackWaiting.value = false
  clearOptimisticSeekIfSettled()
}

function startOptimisticSeek(
  targetSec: number,
  options: { enterWaitingState?: boolean } = {},
) {
  const clamped = clampAbsolutePlaybackTarget(targetSec)
  optimisticSeekTargetSec.value = clamped
  currentTime.value = clamped
  progressSliderValue.value = [clamped]
  isPlaybackWaiting.value = options.enterWaitingState === true
}

/** 悬停进度条时的指针位置（0–1），驱动轨道上下的一对主题色三角指示 */
const progressHoverRatio = ref<number | null>(null)

function onProgressHoverMove(event: MouseEvent) {
  const root = progressSliderRootRef.value
  if (!root || !(totalDurationSec.value > 0)) return
  const rect = root.getBoundingClientRect()
  if (!(rect.width > 0)) return
  const ratio = (event.clientX - rect.left) / rect.width
  if (!Number.isFinite(ratio)) return
  progressHoverRatio.value = Math.min(1, Math.max(0, ratio))
}

function onProgressHoverLeave() {
  progressHoverRatio.value = null
}

function onProgressSliderInput(values?: number[]) {
  const next = normalizeProgressTargetSec(values?.[0] ?? 0)
  isScrubbingProgress.value = true
  scrubPreviewTimeSec.value = next
  progressSliderValue.value = [next]
}

function onProgressSliderCommit(values?: number[]) {
  const next = normalizeProgressTargetSec(values?.[0] ?? 0)
  const previous = currentTime.value
  const descriptor = playbackDescriptor.value
  progressSliderValue.value = [next]
  isScrubbingProgress.value = false
  scrubPreviewTimeSec.value = null
  startOptimisticSeek(next, {
    enterWaitingState: shouldEnterSeekWaitingState(descriptor?.mode),
  })
  void seekToAbsolutePlaybackTime(next, { previousDisplayedTimeSec: previous })
  restoreGlobalPlaybackHotkeysAfterProgressCommit()
}

function restoreGlobalPlaybackHotkeysAfterProgressCommit() {
  blurFocusedProgressSliderElement()
  if (progressSliderFocusRestoreTimer) clearTimeout(progressSliderFocusRestoreTimer)
  progressSliderFocusRestoreTimer = window.setTimeout(() => {
    progressSliderFocusRestoreTimer = null
    blurFocusedProgressSliderElement()
  }, 0)
}

function blurFocusedProgressSliderElement() {
  const activeElement = document.activeElement
  if (!shouldBlurPlaybackSliderAfterCommit(activeElement, progressSliderRootRef.value)) return
  if (!(activeElement instanceof HTMLElement)) return
  activeElement.blur()
}

watch([currentTime, totalDurationSec, isScrubbingProgress], () => {
  syncProgressSliderFromPlayback()
}, { immediate: true })

function stripAutoplayFromRoute() {
  if (!props.foreground) return
  if (route.query.autoplay !== "1") return
  const nextQuery = { ...route.query }
  delete nextQuery.autoplay
  void router.replace({
    name: "player",
    params: { id: props.movie.id },
    query: nextQuery,
    hash: route.hash,
  })
}

/** 从详情/资料库点「播放」进入本页时，在可播后自动 play；成功后去掉 ?autoplay=1 */
async function onCanPlayForAutoplay() {
  clearTimeout(hlsRecoveryTimer)
  markPlaybackReady()
  syncBufferedRangeFromVideo()
  void tryStartPlaybackIfRequested()
}

function onPlay() {
  isPlaying.value = true
  if (moviePlaybackStartedAtMs === 0) {
    moviePlaybackStartedAtMs = Date.now()
  }
  watchTimeTracker.onPlay(getAbsolutePlaybackTime())
  markPlaybackReady()
  startFpsTracking()
  publishActivePlaybackSession("playing")
}

function onPause() {
  if (clipCapture.isRecording.value) {
    const result = clipCapture.finishPress()
    if (!result.wasLongPress) void runCuratedCapture()
  }
  frameStepper.interrupt()
  watchTimeTracker.onPause(getAbsolutePlaybackTime())
  isPlaying.value = false
  flushPlaybackProgress()
  publishActivePlaybackSession("paused")
}

async function terminateActiveHlsPlaybackSession(reason?: string) {
  const descriptor = playbackDescriptor.value
  const sessionId = descriptor?.sessionId?.trim()
  if (!descriptor || descriptor.mode !== "hls" || !sessionId) return

  await destroyHlsInstance()
  markPlaybackReady()
  if (playbackDescriptor.value?.sessionId === sessionId) {
    playbackDescriptor.value = {
      ...playbackDescriptor.value,
      sessionId: undefined,
      reason: reason?.trim() || playbackDescriptor.value.reason,
    }
  }
  await releasePlaybackSession(sessionId)
}

/** 前台自动连播先进入同番号下一片，再继续作品队列。 */
function onVideoEnded() {
  if (
    playbackDescriptor.value?.mode === "hls" &&
    isPrematureHlsEndedEvent({
      absoluteTimeSec: getAbsolutePlaybackTime(),
      totalDurationSec: totalDurationSec.value,
    })
  ) {
    isPlaybackWaiting.value = true
    publishActivePlaybackSession("waiting")
    void resumeHlsAfterWindowExhaustion()
    return
  }
  watchTimeTracker.onPause(getAbsolutePlaybackTime())
  flushPlaybackProgress()
  isPlaying.value = false
  markPlaybackReady()
  clearActivePlaybackSession(props.movie.id)
  void terminateActiveHlsPlaybackSession("HLS session closed after playback ended")
  const elapsedMs = moviePlaybackStartedAtMs === 0 ? 0 : Date.now() - moviePlaybackStartedAtMs
  if (!restartedFromNearEnd && elapsedMs < AUTO_ADVANCE_MIN_ELAPSED_MS) {
    restartedFromNearEnd = true
    moviePlaybackStartedAtMs = 0
    void seekToAbsolutePlaybackTime(0, {
      forceSessionSwap: playbackDescriptor.value?.mode === "hls",
      resumeAfterSwap: true,
    })
    return
  }
  // 自动连播优先同番号的下一分片，最后一片才进入下一作品。
  if (props.foreground && playlistAutoAdvance.value) {
    const files = props.movie.files ?? []
    const index = files.findIndex(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ file => file.id === selectedFileId.value)
    const nextFile = index >= 0 ? files[index + 1] : undefined
    if (nextFile) { void openMoviePart(nextFile.id); return }
  }
  // 后台结束保持当前浏览页面，不让播放列表自动导航打断浏览。
  if (props.foreground && playlistActive.value && playlistAutoAdvance.value && playlistNext.value) {
    void openPlaylistMovie(playlistNext.value.id)
  }
}

function onVideoError() {
  stopFpsTracking()
  optimisticSeekTargetSec.value = null
  isPlaybackWaiting.value = false
  clearActivePlaybackSession(props.movie.id)
  const v = videoRef.value
  if (restorePreviousPlayback()) return
  if (playbackDescriptor.value?.mode === "hls") {
    void recoverHlsPlayback("mediaError")
    return
  }
  const code = v?.error?.code
  if (code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) {
    playbackError.value = t("player.decodeError")
  } else if (code != null) {
    playbackError.value = t("player.errFileMissing")
  } else {
    playbackError.value = t("player.errGeneric")
  }
}

async function togglePlayPause() {
  const v = videoRef.value
  const descriptor = playbackDescriptor.value
  if (!v || !playbackSrc.value || !descriptor) return
  try {
    if (v.paused) {
      if (descriptor.mode === "hls" && (playbackError.value || sessionUnavailable)) {
        hlsRecovery.reset()
        resumePlaybackWhenReady = true
        void recoverHlsPlayback("session")
        return
      }
      if (descriptor.mode === "direct" && descriptor.canDirectPlay === false) {
        playbackError.value = t("player.decodeError")
        return
      }
      if (
        descriptor.mode === "hls" &&
        (!descriptor.sessionId || isNearPlaybackEnd(currentTime.value, totalDurationSec.value))
      ) {
        const restartAtSec = isNearPlaybackEnd(currentTime.value, totalDurationSec.value)
          ? 0
          : currentTime.value
        void seekToAbsolutePlaybackTime(restartAtSec, {
          forceSessionSwap: true,
          resumeAfterSwap: true,
        })
        showPlaybackFeedbackIfChromeHidden("play")
        return
      }
      if (isNearPlaybackEnd(currentTime.value, totalDurationSec.value)) {
        v.currentTime = 0
        currentTime.value = 0
        progressSliderValue.value = [0]
      }
      autoplayConsumedForMovieId.value = props.movie.id
      resumePlaybackWhenReady = true
      const started = await tryStartPlaybackIfRequested()
      if (started) {
        showPlaybackFeedbackIfChromeHidden("play")
      }
      if (!started && resumePlaybackWhenReady) {
        isPlaybackWaiting.value = true
      }
    } else {
      v.pause()
      showPlaybackFeedbackIfChromeHidden("pause")
    }
  } catch {
    playbackError.value = t("player.playStartError")
  }
}

/** 左键单击画面区域（视频或上下黑边）切换播放/暂停；触控手势后忽略合成 click。 */
function onVideoSurfaceClick() {
  closePlayerContextMenu()
  if (!playbackSrc.value || useNativeBrowserControls.value) return
  if (Date.now() - touchLastHandledAt < 450) return
  void togglePlayPause()
}

function closePlayerContextMenu() {
  playerContextMenu.value = null
}

function onPlayerContextMenu(event: MouseEvent) {
  event.preventDefault()
  event.stopPropagation()
  playerContextMenu.value = {
    x: event.clientX,
    y: event.clientY,
  }
}

function toggleDetailedStats() {
  if (!playbackSrc.value) return
  detailedStatsVisible.value = !detailedStatsVisible.value
  statsExportFeedback.value = ""
  closePlayerContextMenu()
}

function closeDetailedStats() {
  detailedStatsVisible.value = false
  void nextTick(() => surfaceRef.value?.querySelector<HTMLButtonElement>("[data-web-info-trigger]")?.focus({ preventScroll: true }))
}

async function exportPlaybackInfo(action: "copy" | "save") {
  if (statsExportBusy.value) return
  statsExportBusy.value = true
  statsExportFeedback.value = ""
  const text = playbackInfoText(statsLabels.value.title, playbackStatsGroups.value)
  try {
    if (action === "copy") {
      await navigator.clipboard.writeText(text)
      statsExportFeedback.value = statsLabels.value.copied
    } else {
      const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }))
      const link = document.createElement("a")
      link.href = url
      link.download = "curated-playback-info.txt"
      document.body.append(link)
      try { link.click() } finally {
        link.remove()
        window.setTimeout(() => URL.revokeObjectURL(url), 1000)
      }
      statsExportFeedback.value = statsLabels.value.saved
    }
  } catch {
    statsExportFeedback.value = statsLabels.value.failed
  } finally {
    statsExportBusy.value = false
  }
}

function seekDelta(deltaSec: number) {
  if (!chromeVisible.value) {
    immersiveChrome.showSeekFeedback(deltaSec)
  }
  const previous = currentTime.value
  const descriptor = playbackDescriptor.value
  startOptimisticSeek(previous + deltaSec, {
    enterWaitingState: shouldEnterSeekWaitingState(descriptor?.mode),
  })
  void seekToAbsolutePlaybackTime(previous + deltaSec, { previousDisplayedTimeSec: previous })
}

function stepFrame(direction: -1 | 1) {
  const v = videoRef.value
  if (!v || !playbackSrc.value) return
  frameStepper.interrupt()

  // A frame step should leave the target frame visible instead of continuing
  // playback past it, matching desktop-player frame navigation.
  if (!v.paused) {
    v.pause()
  }

  const previous = currentTime.value
  const descriptor = playbackDescriptor.value
  const target = previous + direction * frameStepper.stepSec()
  startOptimisticSeek(target, {
    enterWaitingState: shouldEnterSeekWaitingState(descriptor?.mode),
  })
  void seekToAbsolutePlaybackTime(target, { previousDisplayedTimeSec: previous })
}

function onVideoWaiting() {
  if (!playbackSrc.value) return
  watchTimeTracker.onSeeking(getAbsolutePlaybackTime())
  isPlaybackWaiting.value = true
  publishActivePlaybackSession("waiting")
}

function onVideoSeeking() {
  cancelCuratedPress()
  frameStepper.interrupt()
  if (!playbackSrc.value) return
  watchTimeTracker.onSeeking(getAbsolutePlaybackTime())
  isPlaybackWaiting.value = true
  publishActivePlaybackSession("waiting")
}

function onVideoSeeked() {
  frameStepper.interrupt()
  currentTime.value = getAbsolutePlaybackTime()
  watchTimeTracker.onSeeking(currentTime.value)
  syncBufferedRangeFromVideo()
  markPlaybackReady()
  publishActivePlaybackSession()
}

function onVideoLoadedData() {
  playbackRollback = null
  flushScheduledPlaybackSessionCleanup()
  clearTimeout(hlsRecoveryTimer)
  syncBufferedRangeFromVideo()
  markPlaybackReady()
  publishActivePlaybackSession()
  void tryStartPlaybackIfRequested()
}

function onVideoProgress() {
  syncBufferedRangeFromVideo()
}

function applyPlaybackRateToVideo() {
  const v = videoRef.value
  if (!v) return
  const nextRate = Number.isFinite(playbackRate.value) && playbackRate.value > 0 ? playbackRate.value : 1
  v.defaultPlaybackRate = nextRate
  v.playbackRate = nextRate
}

function onVolumeSlider(vols?: number[]) {
  if (!vols?.length) return
  const pct = Math.max(0, Math.min(100, Math.round(vols[0] ?? 100)))
  // 静音时滑块展示为 0，忽略同步产生的 [0]，避免把底层音量清零
  if (playbackMuted.value && pct === 0) {
    return
  }
  volume.value = [pct]
  if (pct === 0) {
    playbackMuted.value = false
  }
  const v = videoRef.value
  if (v) {
    v.volume = pct / 100
    if (v.volume > 0) {
      v.muted = false
      playbackMuted.value = false
    } else {
      v.muted = false
    }
  }
  savePlayerAudioPrefs({
    volumePercent: pct,
    muted: playbackMuted.value,
  })
}

function toggleMute() {
  const v = videoRef.value
  if (!v) return
  v.muted = !v.muted
  playbackMuted.value = v.muted
  savePlayerAudioPrefs({
    volumePercent: volume.value[0] ?? 100,
    muted: playbackMuted.value,
  })
}

function adjustVolume(delta: number) {
  const v = videoRef.value
  if (!v) return
  const cur = volume.value[0] ?? 100
  const next = Math.max(0, Math.min(100, Math.round(cur + delta)))
  onVolumeSlider([next])
  showVolumeFeedbackIfChromeHidden(next)
}

/** 在相同文件与时间目标上切换播放模式。 */
async function switchPlaybackMode(nextMode: SessionPlaybackMode) {
  const currentDescriptor = playbackDescriptor.value
  const movieId = props.movie.id.trim()
  if (!currentDescriptor || !playbackSrc.value || !movieId || isSwitchingPlaybackSession.value) return

  const currentMode: SessionPlaybackMode = currentDescriptor.mode === "hls" ? "hls" : "direct"
  if (nextMode === currentMode) return

  const targetSec = clampAbsolutePlaybackTarget(getAbsolutePlaybackTime())
  const previousSessionId = currentDescriptor.sessionId
  const shouldResumePlayback = isPlaying.value && !videoRef.value?.paused
  const { seq, signal } = beginPlaybackRequest()
  hlsWindowWaitGeneration += 1
  isResolvingPlayback.value = true
  isSwitchingPlaybackSession.value = true
  isPlaybackWaiting.value = shouldEnterSeekWaitingState(nextMode)
  playbackError.value = ""

  try {
    const nextDescriptor = await libraryService.createPlaybackSession(
      movieId,
      nextMode,
      targetSec,
      signal,
      selectedFileId.value,
    )
    if (!nextDescriptor) return

    if (nextDescriptor.mode !== nextMode) {
      await releasePlaybackSession(nextDescriptor.sessionId)
      throw new Error(t("player.errGeneric"))
    }

    if (movieId !== props.movie.id.trim() || seq !== playbackLoadSeq) {
      if (nextDescriptor.sessionId) {
        await releasePlaybackSession(nextDescriptor.sessionId)
      }
      return
    }

    const normalizedDescriptor: PlaybackDescriptorDTO = nextMode === "direct"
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
    playbackDescriptor.value = normalizedDescriptor
    playbackSrc.value = resolveMoviePlaybackSourceUrl(movieId, normalizedDescriptor.url)
    currentTime.value = targetSec
    progressSliderValue.value = [targetSec]
  } catch (err) {
    if (seq === playbackLoadSeq) {
      isPlaybackWaiting.value = false
      pushAppToast(formatClientError(err, t("player.errGeneric")), {
        variant: "destructive",
      })
    }
  } finally {
    if (seq === playbackLoadSeq) {
      isResolvingPlayback.value = false
      isSwitchingPlaybackSession.value = false
    }
  }
}

/** 仅前台播放面处理快捷键，后台小窗不接管其它页面的输入。 */
function onPlaybackKeydown(e: KeyboardEvent) {
  if (!props.foreground) return
  if (playerContextMenu.value && e.key === "Escape") {
    e.preventDefault()
    closePlayerContextMenu()
    return
  }
  if (playlistPanelOpen.value && e.key === "Escape") {
    e.preventDefault()
    closePlaylistPanel()
    return
  }
  if (!playbackSrc.value) return
  if (e.ctrlKey || e.metaKey || e.altKey) return
  if (shouldIgnoreGlobalPlaybackHotkeysForTarget(e.target)) return

  switch (e.code) {
    case "Space":
    case "KeyK":
      e.preventDefault()
      void togglePlayPause()
      break
    case "ArrowLeft":
    case "KeyJ":
      e.preventDefault()
      seekDelta(-playbackSeekBackwardStep.value)
      break
    case "ArrowRight":
    case "KeyL":
      e.preventDefault()
      seekDelta(playbackSeekForwardStep.value)
      break
    case "KeyD":
      e.preventDefault()
      stepFrame(-1)
      break
    case "KeyF":
      e.preventDefault()
      stepFrame(1)
      break
    case "KeyP":
      if (pipSupported.value && !e.repeat) {
        e.preventDefault()
        void togglePictureInPicture()
      }
      break
    case "KeyM":
      e.preventDefault()
      toggleMute()
      break
    case "ArrowUp":
      e.preventDefault()
      adjustVolume(5)
      break
    case "ArrowDown":
      e.preventDefault()
      adjustVolume(-5)
      break
    case "Escape":
      if (document.fullscreenElement && surfaceRef.value && document.fullscreenElement === surfaceRef.value) {
        e.preventDefault()
        void document.exitFullscreen()
      }
      break
    default:
      if (e.code === getCuratedCaptureKeyCode()) {
        e.preventDefault()
        if (!e.repeat) beginCuratedPress()
      }
      break
  }
}

/** 前台按键抬起完成萃取操作，后台不消费当前页面事件。 */
function onPlaybackKeyup(e: KeyboardEvent) {
  if (!props.foreground) return
  if (e.code !== getCuratedCaptureKeyCode()) return
  if (!playbackSrc.value || e.ctrlKey || e.metaKey || e.altKey) return
  if (shouldIgnoreGlobalPlaybackHotkeysForTarget(e.target)) return
  e.preventDefault()
  const result = clipCapture.finishPress()
  if (result.wasLongPress) return
  // When the recorder reaches its six-second cap it finishes automatically
  // before the keyup event arrives. Consume the click suppression marker so
  // releasing the key does not create an extra static frame.
  if (clipCapture.consumeClick()) return
  void runCuratedCapture()
}

async function runCuratedCapture() {
  const job = pendingCaptureJob
  if (!job) return
  curatedCaptureError.value = ""
  const result = await savePendingCuratedFrame()
  if (playbackDisposed || props.movie.id !== job.movie.id) return
  if (!result.ok) {
    curatedCaptureAnnouncement.value = t('player.captureFeedbackError', { reason: result.reason })
    return
  }
  appendCuratedFrameMarker(result)
  curatedCaptureAnnouncement.value = t('player.captureFeedbackSuccess', { time: formatClock(result.positionSec) })
}

/** 为当前分片生成可重试的截图任务。 */
function captureSingleFrame() {
  const video = videoRef.value
  if (!video || video.seeking || video.readyState < 2) return
  const job = captureQueue.prepare(video, captureMovie.value, getAbsolutePlaybackTime(video.currentTime))
  if (!job) { curatedCaptureError.value = t('curated.captureQueueFull'); return }
  void playCuratedCaptureTriggerCue(curatedCaptureFeedbackSoundEnabled.value)
  void retryCapture(job)
}
function toggleClipRecording() {
  if (clipCapture.phase.value === 'recording' || clipCapture.phase.value === 'armed') clipCapture.finishPress()
  else beginCuratedPress()
}

async function toggleFullscreen() {
  const el = surfaceRef.value
  const video = videoRef.value as WebKitHTMLVideoElement | null
  if (!el) return
  try {
    if (isNativeVideoFullscreen.value && typeof video?.webkitExitFullscreen === "function") {
      video.webkitExitFullscreen()
    } else if (document.fullscreenElement) {
      await document.exitFullscreen()
    } else if (typeof el.requestFullscreen === "function") {
      try {
        await el.requestFullscreen()
      } catch {
        if (typeof video?.webkitEnterFullscreen === "function") {
          video.webkitEnterFullscreen()
        }
      }
    } else if (typeof video?.webkitEnterFullscreen === "function") {
      video.webkitEnterFullscreen()
    }
  } catch {
    // ignore
  } finally {
    syncSurfaceFullscreenFromDocument()
  }
}

const fileBasename = computed(() => {
  const loc = props.movie.location?.trim() ?? ""
  if (!loc) return ""
  const parts = loc.split(/[/\\]/)
  return parts[parts.length - 1] || loc
})

const noStreamHint = computed(() => {
  void locale.value
  if (isResolvingPlayback.value) return t("common.loading")
  if (playbackSrc.value) return ""
  return import.meta.env.VITE_USE_WEB_API === "true" ? t("player.errNoSrc") : t("player.mockNoPlay")
})

const nativePlayerPreset = computed(() =>
  normalizeNativePlayerPresetForBrowserLaunch(
    libraryService.playerSettings.value.nativePlayerPreset,
    libraryService.playerSettings.value.nativePlayerCommand,
  ),
)

const nativePlayerLabel = computed(() => {
  switch (nativePlayerPreset.value) {
    case "potplayer":
      return "PotPlayer"
    case "mpv":
      return "MPV"
    case "custom":
    default:
      return t("player.externalPlayer")
  }
})

const currentPlaybackMode = computed<SessionPlaybackMode>(() =>
  playbackDescriptor.value?.mode === "hls" ? "hls" : "direct",
)

const canSwitchToDirectPlayback = computed(() => {
  const descriptor = playbackDescriptor.value
  if (!descriptor) return false
  if (descriptor.mode === "direct") return true
  return canDirectPlaySource(descriptor, resolvePlaybackCapabilities().mp4VideoCodecs)
})

const playbackBusyLabel = computed(() => {
  if (!playbackSrc.value && !isResolvingPlayback.value) return ""
  if (isSwitchingPlaybackSession.value) return t("player.preparingSeek")
  if (isResolvingPlayback.value) return t("player.preparingPlayback")
  if (
    isPlaybackWaiting.value &&
    optimisticSeekTargetSec.value != null &&
    shouldEnterSeekWaitingState(playbackDescriptor.value?.mode)
  ) {
    return t("player.bufferingSeek")
  }
  if (isPlaybackWaiting.value) return t("player.buffering")

  return ""
})

const showPlaybackBusyState = computed(() => Boolean(playbackBusyLabel.value))
const showCenteredBusyOverlay = computed(() => showPlaybackBusyState.value)


function formatClientError(err: unknown, fallback: string): string {
  if (err instanceof HttpClientError) {
    return err.apiError?.message?.trim() || fallback
  }
  if (err instanceof Error) {
    return err.message.trim() || fallback
  }
  return fallback
}

/** 协议播放携带当前文件 URL、路径及时间。 */
async function openNativePlayer() {
  if (!playbackSrc.value) return
  if (libraryService.playerSettings.value.nativePlayerEnabled === false) {
    pushAppToast(t("player.nativeLaunchDisabled", { player: nativePlayerLabel.value }), {
      variant: "warning",
      durationMs: 4200,
    })
    return
  }
  const template = resolveNativePlayerBrowserTemplate(nativePlayerPreset.value)
  if (!template.trim()) {
    pushAppToast(t("player.nativeLaunchTemplateMissing", { player: nativePlayerLabel.value }), {
      variant: "warning",
      durationMs: 5200,
    })
    return
  }

  const launchTarget = buildNativePlayerLaunchUrl(template, {
    url: moviePlaybackAbsoluteUrl(props.movie.id, selectedFileId.value),
    path: props.movie.files?.find((file) => {
      // 本地协议模板使用当前分片路径，与流 URL 的 fileId 一致。
      return file.id === selectedFileId.value
    })?.location ?? props.movie.location,
    movieId: props.movie.id,
    code: props.movie.code,
    startSec: currentTime.value,
    startMs: Math.round(currentTime.value * 1000),
  })

  if (!looksLikeBrowserProtocolLaunchTarget(launchTarget)) {
    pushAppToast(t("player.nativeLaunchTargetInvalid", { player: nativePlayerLabel.value }), {
      variant: "destructive",
      durationMs: 5200,
    })
    return
  }

  let pageHidden = false
  const onVisibilityChange = () => {
    if (document.visibilityState === "hidden") {
      pageHidden = true
    }
  }

  try {
    document.addEventListener("visibilitychange", onVisibilityChange)
    const anchor = document.createElement("a")
    anchor.href = launchTarget
    anchor.rel = "noopener"
    anchor.style.display = "none"
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    void terminateActiveHlsPlaybackSession("HLS session closed after browser native-player handoff")
    pushAppToast(t("player.nativeLaunchRequested", { player: nativePlayerLabel.value }), {
      variant: "success",
      durationMs: 3200,
    })
    window.setTimeout(() => {
      if (!pageHidden && document.visibilityState === "visible") {
        pushAppToast(t("player.nativeLaunchStillHere", { player: nativePlayerLabel.value }), {
          variant: "warning",
          durationMs: 5600,
        })
      }
    }, 1400)
  } catch (err) {
    pushAppToast(
      formatClientError(err, t("player.nativeLaunchFailed", { player: nativePlayerLabel.value })),
      {
        variant: "destructive",
      },
    )
  } finally {
    window.setTimeout(() => {
      document.removeEventListener("visibilitychange", onVisibilityChange)
    }, 2200)
  }
}

async function releasePlaybackSession(sessionId?: string) {
  const id = sessionId?.trim()
  if (!id) return
  try {
    await libraryService.deletePlaybackSession(id)
  } catch {
    // ignore session cleanup failures
  }
}

function resetPlaybackStats() {
  playbackStats.value = createEmptyPlaybackStats()
  stopFpsTracking()
}

function refreshPlaybackStatsFromVideo() {
  const v = videoRef.value
  if (!v) return
  playbackStats.value = applyVideoDimensionsToPlaybackStats(
    playbackStats.value,
    v.videoWidth,
    v.videoHeight,
  )
}

function updatePlaybackStatsFromHlsLevel(level?: HlsLevel | null) {
  frameStepper.setFrameRate(getHlsLevelFrameRate(level))
  playbackStats.value = applyHlsLevelToPlaybackStats(playbackStats.value, level)
}

function updatePlaybackStatsFromHlsBandwidthEstimate(value: unknown) {
  playbackStats.value = applyHlsBandwidthEstimateToPlaybackStats(playbackStats.value, value)
}

function updatePlaybackStatsFromHlsFragment(data?: unknown) {
  playbackStats.value = applyHlsFragmentToPlaybackStats(playbackStats.value, data)
}

function bindHlsStats(
  player: HlsInstance,
  events?: Record<string, string>,
  options: { onManifestParsed?: () => void } = {},
) {
  detachHlsStatsListeners?.()
  detachHlsStatsListeners = null
  const on = player.on
  if (!on || !events) return

  const extractLevelIndex = (data?: unknown): number | null => {
    if (typeof data !== "object" || data === null) {
      return null
    }
    const explicitLevel =
      "level" in data ? toFiniteNumber((data as { level?: unknown }).level) : null
    if (explicitLevel !== null && explicitLevel >= 0) {
      return explicitLevel
    }
    if ("frag" in data && typeof (data as { frag?: unknown }).frag === "object") {
      const fragLevel = toFiniteNumber(
        ((data as { frag?: Record<string, unknown> }).frag ?? null)?.level,
      )
      if (fragLevel !== null && fragLevel >= 0) {
        return fragLevel
      }
    }
    return null
  }

  const updateCurrentLevelStats = (data?: unknown) => {
    const levels = player.levels
    if (!Array.isArray(levels) || levels.length === 0) return

    const levelCandidates = [
      extractLevelIndex(data),
      toFiniteNumber(player.currentLevel),
      toFiniteNumber(player.loadLevel),
      toFiniteNumber(player.nextLoadLevel),
      toFiniteNumber(player.nextLevel),
    ]
    const resolvedLevelIndex = levelCandidates.find(
      (levelIndex) => levelIndex !== null && levelIndex >= 0 && levelIndex < levels.length,
    )

    if (resolvedLevelIndex != null) {
      updatePlaybackStatsFromHlsLevel(levels[resolvedLevelIndex] ?? null)
    }
    updatePlaybackStatsFromHlsBandwidthEstimate(player.bandwidthEstimate)
  }

  const listeners: Array<{ event: string; handler: (event: string, data?: unknown) => void }> = []
  const register = (eventName: string | undefined, handler: (event: string, data?: unknown) => void) => {
    if (!eventName) return
    on.call(player, eventName, handler)
    listeners.push({ event: eventName, handler })
  }

  register(events.MANIFEST_PARSED, () => {
    updateCurrentLevelStats()
    options.onManifestParsed?.()
  })
  register(events.LEVEL_SWITCHED, (_event, data) => {
    updateCurrentLevelStats(data)
  })
  register(events.FRAG_CHANGED, (_event, data) => {
    updateCurrentLevelStats(data)
    refreshPlaybackStatsFromVideo()
  })
  register(events.FRAG_LOADED, (_event, data) => {
    updatePlaybackStatsFromHlsFragment(data)
    updateCurrentLevelStats(data)
  })
  register(events.FRAG_BUFFERED, (_event, data) => {
    updatePlaybackStatsFromHlsFragment(data)
    updateCurrentLevelStats(data)
  })
  register(events.ERROR, (_event, data) => {
    const fatal =
      typeof data === "object" &&
      data !== null &&
      "fatal" in data &&
      (data as { fatal?: unknown }).fatal === true
    if (!fatal) return
    if (hlsInstance !== player || playbackDisposed) return
    if (restorePreviousPlayback()) return
    const type = (data as { type?: unknown }).type
    void recoverHlsPlayback(typeof type === "string" ? type : "session")
  })

  detachHlsStatsListeners = () => {
    if (!player.off) return
    for (const listener of listeners) {
      player.off(listener.event, listener.handler)
    }
  }
}

function stopFpsTracking() {
  frameStepper.interrupt()
  const v = videoRef.value
  if (frameCallbackId !== null && v && typeof v.cancelVideoFrameCallback === "function") {
    v.cancelVideoFrameCallback(frameCallbackId)
  }
  frameCallbackId = null
  if (fallbackFpsTimer !== null) {
    clearInterval(fallbackFpsTimer)
    fallbackFpsTimer = null
  }
  fpsSampleWindowStartAt = 0
  fpsSampleFrameCount = 0
  fallbackLastDecodedFrames = 0
  fallbackLastDecodedAt = 0
}

function startFpsTracking() {
  stopFpsTracking()
  const v = videoRef.value
  if (!v || !playbackSrc.value) return

  if (typeof v.requestVideoFrameCallback === "function") {
    const onFrame: VideoFrameRequestCallback = (now, metadata) => {
      const currentVideo = videoRef.value
      if (!currentVideo || currentVideo !== v || !playbackSrc.value) return
      frameStepper.observe(metadata, !currentVideo.paused && !currentVideo.seeking)
      if (fpsSampleWindowStartAt === 0) {
        fpsSampleWindowStartAt = now
      }
      fpsSampleFrameCount += 1
      const elapsed = now - fpsSampleWindowStartAt
      if (elapsed >= 1000) {
        playbackStats.value = {
          ...playbackStats.value,
          fps: Number((fpsSampleFrameCount / (elapsed / 1000)).toFixed(2)),
        }
        fpsSampleWindowStartAt = now
        fpsSampleFrameCount = 0
      }
      frameCallbackId = currentVideo.requestVideoFrameCallback(onFrame)
    }
    frameCallbackId = v.requestVideoFrameCallback(onFrame)
    return
  }

  if (typeof v.getVideoPlaybackQuality !== "function") return

  fallbackFpsTimer = window.setInterval(() => {
    const currentVideo = videoRef.value
    if (!currentVideo || currentVideo !== v || !playbackSrc.value) return
    const quality = currentVideo.getVideoPlaybackQuality()
    const now = performance.now()
    const decodedFrames = quality.totalVideoFrames
    frameStepper.observe(
      { mediaTime: currentVideo.currentTime, presentedFrames: decodedFrames },
      !currentVideo.paused && !currentVideo.seeking,
    )
    if (fallbackLastDecodedAt > 0) {
      const elapsed = now - fallbackLastDecodedAt
      const frameDelta = decodedFrames - fallbackLastDecodedFrames
      if (elapsed >= 500 && frameDelta >= 0) {
        playbackStats.value = {
          ...playbackStats.value,
          fps: Number((frameDelta / (elapsed / 1000)).toFixed(2)),
        }
      }
    }
    fallbackLastDecodedFrames = decodedFrames
    fallbackLastDecodedAt = now
  }, 1000)
}

function playbackTimelineOffsetSec(descriptor: PlaybackDescriptorDTO | null = playbackDescriptor.value): number {
  return getPlaybackTimelineOffsetSec(descriptor)
}

function getAbsolutePlaybackTime(
  localTimeSec: number = Number(videoRef.value?.currentTime ?? 0),
  descriptor: PlaybackDescriptorDTO | null = playbackDescriptor.value,
): number {
  return getAbsolutePlaybackTimeSec(localTimeSec, descriptor)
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

function clampAbsolutePlaybackTarget(targetSec: number): number {
  return clampPlaybackTarget(targetSec, totalDurationSec.value)
}

async function resumeHlsAfterWindowExhaustion() {
  const v = videoRef.value
  if (!v || playbackDescriptor.value?.mode !== "hls") return
  const waitGen = ++hlsWindowWaitGeneration
  const catchUpTarget = getMediaWrittenEndSec(v) + 0.6
  const caughtUp = await waitForMediaWrittenEnd(v, catchUpTarget, {
    isAborted: () => waitGen !== hlsWindowWaitGeneration,
  })
  if (waitGen !== hlsWindowWaitGeneration || videoRef.value !== v) return
  if (!caughtUp) { void recoverHlsPlayback("session"); return }
  resumePlaybackWhenReady = true
  void tryStartPlaybackIfRequested()
}

/** 在当前文件片内时间定位，HLS 重建仍使用同一来源。 */
async function seekToAbsolutePlaybackTime(
  targetSec: number,
  options: {
    forceSessionSwap?: boolean
    resumeAfterSwap?: boolean
    previousDisplayedTimeSec?: number
  } = {},
) {
  const v = videoRef.value
  const descriptor = playbackDescriptor.value
  if (!v || !descriptor || !playbackSrc.value) return

  const { seq, signal } = beginPlaybackRequest()
  isResolvingPlayback.value = false
  isSwitchingPlaybackSession.value = false

  const clampedTarget = clampAbsolutePlaybackTarget(targetSec)
  isPlaybackWaiting.value = shouldEnterSeekWaitingState(descriptor.mode)
  if (descriptor.mode !== "hls") {
    v.currentTime = clampedTarget
    currentTime.value = clampedTarget
    if (options.resumeAfterSwap) {
      resumePlaybackWhenReady = true
      void tryStartPlaybackIfRequested()
    }
    return
  }

  const localTarget = clampedTarget - playbackTimelineOffsetSec(descriptor)
  const writtenEnd = getMediaWrittenEndSec(v)
  const waitGen = ++hlsWindowWaitGeneration
  const shouldResumePlayback = options.resumeAfterSwap || resumePlaybackWhenReady || (isPlaying.value && !v.paused)
  if (
    shouldReuseHlsSessionForSeek({
      forceSessionSwap: options.forceSessionSwap,
      localTargetSec: localTarget,
      writtenEndSec: writtenEnd,
      reuseLeadSec: hlsSeekReuseLeadSec(descriptor.sessionKind),
      encoderSpeed: sessionDiagnostics.value.encoderSpeed,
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
      if (caughtUp && videoRef.value === v) {
        v.currentTime = localTarget
        currentTime.value = clampedTarget
        markHlsSeekKind("reuse")
        if (shouldResumePlayback) {
          resumePlaybackWhenReady = true
          void tryStartPlaybackIfRequested()
        }
        return
      }
    } else {
      v.currentTime = localTarget
      currentTime.value = clampedTarget
      markHlsSeekKind("reuse")
      return
    }
  }

  const movieId = props.movie.id.trim()
  if (!movieId) return
  const previousSessionId = descriptor.sessionId
  isResolvingPlayback.value = true
  isSwitchingPlaybackSession.value = true
  playbackError.value = ""

  try {
    markHlsSeekKind("swap")
    const nextDescriptor = await libraryService.createPlaybackSession(
      movieId,
      "hls",
      clampedTarget,
      signal,
      selectedFileId.value,
    )
    if (!nextDescriptor) return
    if (movieId !== props.movie.id.trim() || seq !== playbackLoadSeq) {
      if (nextDescriptor.sessionId) {
        await releasePlaybackSession(nextDescriptor.sessionId)
      }
      return
    }

    if (shouldResumePlayback) {
      resumePlaybackWhenReady = true
    }
    resumeAppliedForMovieId.value = null
    playbackRollback = { descriptor, position: options.previousDisplayedTimeSec ?? getAbsolutePlaybackTime(), resume: Boolean(shouldResumePlayback) }
    schedulePlaybackSessionCleanup(previousSessionId)
    playbackDescriptor.value = nextDescriptor
    playbackSrc.value = resolveMoviePlaybackSourceUrl(movieId, nextDescriptor.url)
    currentTime.value = clampedTarget
    progressSliderValue.value = [clampedTarget]
  } catch (err) {
    if (seq === playbackLoadSeq) {
      optimisticSeekTargetSec.value = null
      isPlaybackWaiting.value = false
      if (options.previousDisplayedTimeSec != null && Number.isFinite(options.previousDisplayedTimeSec)) {
        currentTime.value = clampAbsolutePlaybackTarget(options.previousDisplayedTimeSec)
        progressSliderValue.value = [currentTime.value]
      }
      pushAppToast(formatClientError(err, t("player.errGeneric")), {
        variant: "destructive",
      })
    }
  } finally {
    if (seq === playbackLoadSeq) {
      isResolvingPlayback.value = false
      isSwitchingPlaybackSession.value = false
    }
  }
}

const playbackStateLabel = computed(() => {
  if (playbackError.value) return "Error"
  if (!playbackSrc.value) return "Idle"
  if (totalDurationSec.value > 0 && currentTime.value >= Math.max(0, totalDurationSec.value - 0.15)) return "Ended"
  return isPlaying.value ? "Playing" : "Paused"
})

const pipStatusLabel = computed(() => {
  if (!pipSupported.value) return "Unsupported"
  return isPipActive.value ? "On" : "Off"
})

const volumeStatusLabel = computed(() => {
  if (playbackMuted.value) return "Muted"
  return `${Math.round(volumePercent.value)}%`
})
const currentPlaybackBitrateLabel = computed(() =>
  formatBitrateLabel(
    playbackDescriptor.value?.mode === "hls"
      ? playbackStats.value.currentBitrateKbps ??
          playbackStats.value.bandwidthEstimateKbps ??
          playbackStats.value.videoBitrateKbps
      : playbackStats.value.videoBitrateKbps,
  ),
)

const bandwidthEstimateLabel = computed(() =>
  formatBitrateLabel(playbackStats.value.bandwidthEstimateKbps),
)

const currentTimeRangeLabel = computed(() => {
  return `${formatTimecodeLabel(displayedCurrentTimeSec.value)} / ${formatTimecodeLabel(totalDurationSec.value)}`
})

const resumePositionLabel = computed(() =>
  formatTimecodeLabel(playbackDescriptor.value?.resumePositionSec),
)

const playbackStatsRows = computed(() => {
  const descriptor = playbackDescriptor.value
  const rows = [
    {
      key: "state",
      label: "State",
      value: playbackStateLabel.value,
    },
    {
      key: "mode",
      label: "Mode",
      value: detailedStatsModeLabel.value,
    },
    {
      key: "session-kind",
      label: "Session",
      value: formatSessionKindLabel(descriptor?.sessionKind),
    },
    {
      key: "file",
      label: "File",
      value: fileBasename.value || "N/A",
    },
    {
      key: "mime",
      label: "MIME Type",
      value: descriptor?.mimeType?.trim() || "N/A",
    },
    {
      key: "transcode-profile",
      label: "Transcoder",
      value: formatTranscodeProfileLabel(descriptor?.transcodeProfile),
    },
    {
      key: "encoder-speed",
      label: "Encoder Speed",
      value: formatEncoderSpeedLabel(sessionDiagnostics.value.encoderSpeed),
    },
    {
      key: "written-window",
      label: "Written Window",
      value: formatTimecodeLabel(sessionDiagnostics.value.writtenDurationSec),
    },
    {
      key: "last-seek",
      label: "Last Seek",
      value: formatSeekKindLabel(sessionDiagnostics.value.lastSeekKind),
    },
    {
      key: "reason-code",
      label: "Reason Code",
      value: formatReasonLabel(descriptor?.reasonCode),
    },
    {
      key: "reason",
      label: "Reason",
      value: formatReasonLabel(descriptor?.reasonMessage ?? descriptor?.reason),
    },
    {
      key: "source-format",
      label: "Source Format",
      value: formatSourceFormatLabel(descriptor),
    },
    {
      key: "current",
      label: "Current / Total",
      value: currentTimeRangeLabel.value,
    },
    {
      key: "progress",
      label: "Progress",
      value: formatPercentLabel(progressPercent.value),
    },
    {
      key: "resume",
      label: "Resume At",
      value: resumePositionLabel.value,
    },
    {
      key: "volume",
      label: "Volume",
      value: volumeStatusLabel.value,
    },
    {
      key: "pip",
      label: "Picture-in-Picture",
      value: pipStatusLabel.value,
    },
    {
      key: "direct-play",
      label: "Direct Play",
      value: descriptor?.canDirectPlay ? "Yes" : "No",
    },
    {
      key: "audio-tracks",
      label: "Audio Tracks",
      value: formatCountLabel(descriptor?.audioTracks?.length),
    },
    {
      key: "subtitle-tracks",
      label: "Subtitle Tracks",
      value: formatCountLabel(descriptor?.subtitleTracks?.length),
    },
    {
      key: "audio",
      label: "Audio Bitrate",
      value: formatBitrateLabel(playbackStats.value.audioBitrateKbps),
    },
    {
      key: "video-current",
      label: descriptor?.mode === "hls" ? "Current Bitrate" : "Video Bitrate",
      value: currentPlaybackBitrateLabel.value,
    },
    {
      key: "resolution",
      label: "Resolution",
      value: formatResolutionLabel(playbackStats.value.width, playbackStats.value.height),
    },
    {
      key: "fps",
      label: "Frame Rate",
      value: formatFpsLabel(playbackStats.value.fps),
    },
  ]

  if (descriptor?.mode === "hls") {
    rows.splice(
      rows.length - 2,
      0,
      {
        key: "video-variant",
        label: "Variant Target",
        value: formatBitrateLabel(playbackStats.value.videoBitrateKbps),
      },
      {
        key: "bandwidth",
        label: "Bandwidth Estimate",
        value: bandwidthEstimateLabel.value,
      },
    )
  }

  return rows
})

const playbackStatsGroups = computed(() => webPlaybackInfoGroups(
  playbackStatsRows.value,
  locale.value === "ja" ? "ja" : locale.value === "en" ? "en" : "zh-CN",
))

const detailedStatsModeLabel = computed(() => {
  const descriptor = playbackDescriptor.value
  const mode = descriptor?.mode
  if (mode === "hls") {
    if (descriptor?.sessionKind === "remux-hls") return "HLS (Remux)"
    if (descriptor?.sessionKind === "transcode-hls") return "HLS (Transcode)"
    return "HLS"
  }
  if (mode === "native") return "Native"
  if (mode === "direct") return "Direct"
  return "N/A"
})

/** 宿主停止入口先提交媒体时间，再暂停；最终资源由卸载钩子释放。 */
function stopHostedPlayback() {
  flushPlaybackProgress()
  videoRef.value?.pause()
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
/** 返回正常播放只退出当前视频的小窗，不改变进度或播放/暂停状态。 */
async function exitHostedPictureInPicture() {
  if (videoRef.value && document.pictureInPictureElement === videoRef.value) {
    await togglePictureInPicture()
  }
}
defineExpose({ togglePlayPause, stopHostedPlayback, seekHostedPlayback, exitHostedPictureInPicture })

const videoPreloadMode = computed(() =>
  playbackDescriptor.value?.mode === "hls" || playbackDescriptor.value?.mode === "direct"
    ? "auto"
    : "metadata",
)
</script>

<template>
  <div class="flex h-full min-h-0 items-center justify-center p-0 [container-type:size] sm:px-(--app-page-gutter) sm:pt-2 sm:pb-[var(--app-page-py)] lg:pb-[var(--app-page-py-lg)]">
    <div
      ref="surfaceRef"
      data-web-player-surface
      class="dark relative flex size-full min-h-0 min-w-0 flex-col overflow-hidden bg-black"
      :style="{ '--video-aspect': videoAspectRatio }"
      :class="[surfaceCursorClass, {
        'sm:rounded-3xl sm:shadow-card sm:ring-1 sm:ring-border md:rounded-[2rem]': !isSurfaceFullscreen,
        'player-embedded': !isSurfaceFullscreen && videoAspectRatio,
      }]"
      @contextmenu="onPlayerContextMenu"
    >
      <div class="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <PlayerGlassHeader
        class="z-[17]"
        :title="movie.title"
        :code="movie.code"
        :files="movie.files"
        :file-id="selectedFileId"
        :file-name="playbackDescriptor?.fileName || fileBasename"
        :portal-to="surfaceRef ?? undefined"
        :visible="chromeVisible"
        :diagnostics="detailedStatsVisible"
        :disabled="isResolvingPlayback"
        @select="openMoviePart"
      />

      <Transition
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="opacity-0 translate-y-1"
        enter-to-class="opacity-100 translate-y-0"
        leave-active-class="transition duration-200 ease-in"
        leave-from-class="opacity-100 translate-y-0"
        leave-to-class="opacity-0 translate-y-1"
      >
        <div
          v-if="immersiveFeedback && !chromeVisible"
          class="pointer-events-none absolute right-4 top-4 z-[19] sm:right-5 sm:top-5"
        >
          <div
            class="player-glass glass-media inline-flex items-center gap-1.5 rounded-full border border-white/15 px-3 py-1.5 text-sm font-medium"
            :class="immersiveFeedback.kind === 'curated' ? 'text-primary' : 'text-white'"
          >
            <Rewind
              v-if="immersiveFeedback.kind === 'seek' && immersiveFeedback.direction === 'backward'"
              class="size-4"
              aria-hidden="true"
            />
            <FastForward
              v-else-if="immersiveFeedback.kind === 'seek'"
              class="size-4"
              aria-hidden="true"
            />
            <Pause
              v-else-if="immersiveFeedback.kind === 'playback' && immersiveFeedback.action === 'pause'"
              class="size-4"
              aria-hidden="true"
            />
            <Play
              v-else-if="immersiveFeedback.kind === 'playback'"
              class="size-4"
              aria-hidden="true"
            />
            <VolumeX
              v-else-if="immersiveFeedback.kind === 'volume' && immersiveFeedback.volumePercent <= 0"
              class="size-4"
              aria-hidden="true"
            />
            <Volume2
              v-else-if="immersiveFeedback.kind === 'volume'"
              class="size-4"
              aria-hidden="true"
            />
            <span
              :class="immersiveFeedback.kind === 'seek' || immersiveFeedback.kind === 'volume' ? 'tabular-nums' : ''"
            >{{ immersiveFeedback.label }}</span>
          </div>
        </div>
      </Transition>

      <PlaybackInfoPanel
        v-if="detailedStatsVisible"
        data-web-playback-info
        class="z-[18]"
        :style="{ bottom: feedbackBottom }"
        :labels="statsLabels"
        :groups="playbackStatsGroups"
        :busy="statsExportBusy"
        :feedback="statsExportFeedback"
        @close="closeDetailedStats"
        @copy="exportPlaybackInfo('copy')"
        @save="exportPlaybackInfo('save')"
      />

        <div
          class="relative flex min-h-0 flex-1 items-center justify-center"
          :class="videoAreaCursorClass"
          @click="onVideoSurfaceClick"
          @touchstart.passive="onVideoStageTouchStart"
          @touchmove="onVideoStageTouchMove"
          @touchend="onVideoStageTouchEnd"
          @touchcancel="onVideoStageTouchCancel"
        >
        <div
          v-if="isTouchBoosting"
          data-player-touch-hud="speed"
          class="pointer-events-none absolute top-[calc(var(--app-header-min-height)+0.75rem)] left-1/2 z-[21] -translate-x-1/2 rounded-full border border-white/15 bg-black/70 px-3.5 py-1.5 text-xs font-semibold tabular-nums text-white backdrop-blur-md"
        >
          {{ t("player.touchBoostSpeed", { rate: playbackRate }) }}
        </div>
        <div
          v-if="isTouchScrubbing"
          data-player-touch-hud="seek"
          class="pointer-events-none absolute top-1/2 left-1/2 z-[21] -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-white/15 bg-black/75 px-4 py-2 text-center text-white backdrop-blur-md"
        >
          <p class="font-mono text-base font-semibold tabular-nums">{{ formatClock(touchScrubTargetSec) }}</p>
          <p class="font-mono text-xs tabular-nums text-white/75">{{ touchScrubDeltaSec >= 0 ? `+${touchScrubDeltaSec}s` : `${touchScrubDeltaSec}s` }}</p>
        </div>
        <div
          v-else-if="touchTapSeekLabel"
          data-player-touch-hud="tap-seek"
          class="pointer-events-none absolute top-1/2 left-1/2 z-[21] -translate-x-1/2 -translate-y-1/2 rounded-full border border-white/15 bg-black/70 px-4 py-2 font-mono text-sm font-semibold tabular-nums text-white backdrop-blur-md"
        >
          {{ touchTapSeekLabel }}
        </div>
        <button
          v-if="useNativeBrowserControls"
          type="button"
          data-player-exit-native-controls
          class="player-glass glass-media absolute top-[calc(var(--app-header-min-height)+0.5rem)] right-3 z-[22] min-h-10 rounded-full border border-white/15 px-3.5 text-xs font-medium text-white"
          @click.stop="setPreferNativeBrowserControls(false)"
        >
          {{ t("player.exitNativeControls") }}
        </button>
        <PlayerPlaylistRevealTab
          v-if="playlistActive && !playlistPanelOpen"
          :visible="playlistTabVisible"
          @enter="playlistTabVisible = true"
          @leave="playlistTabVisible = false"
          @open="openPlaylistPanel"
        />
        <CaptureReceipt v-if="receiptJob && clipCapturePhase !== 'recording' && clipCapturePhase !== 'processing'"
          :style="{ '--player-clearance': feedbackBottom }"
          :job="receiptJob" :pending="captureQueue.pendingCount.value"
          :saved-count="captureQueue.savedCount.value"
          @download="captureQueue.downloadOriginal(receiptJob)" @compress="captureQueue.compressAndRetry(receiptJob)"
          @retry="retryCapture(receiptJob)" @retry-export="captureQueue.retryExport(receiptJob)"
          @view="viewCapture(receiptJob)" @dismiss="captureQueue.dismiss(receiptJob)" />
        <Dialog v-model:open="capturePreviewOpen">
          <DialogContent :portal-to="surfaceRef ?? undefined" class="max-w-[95vw] sm:max-w-[90vw]">
            <DialogTitle>{{ t('curated.captureView') }}</DialogTitle>
            <div class="h-[75vh]"><FrameImageViewer :src="capturePreviewUrl" :alt="movie.code" /></div>
          </DialogContent>
        </Dialog>
        <div class="sr-only" aria-live="polite" aria-atomic="true">
          {{ captureLiveAnnouncement }}
        </div>
        <Transition
          enter-active-class="transition duration-200 ease-out motion-reduce:transition-none"
          enter-from-class="opacity-0 translate-y-2"
          enter-to-class="opacity-100 translate-y-0"
          leave-active-class="transition duration-150 ease-in motion-reduce:transition-none"
          leave-from-class="opacity-100 translate-y-0"
          leave-to-class="opacity-0 translate-y-2"
        >
          <div
            v-if="clipCapturePhase !== 'idle' && clipCapturePhase !== 'armed'"
            :style="{ bottom: `max(8rem, ${feedbackBottom})` }"
            class="absolute left-1/2 z-[19] w-[min(26rem,calc(100%-2rem))] -translate-x-1/2 rounded-2xl border border-border glass-panel px-4 py-3 text-foreground"
            @click.stop
            @pointerdown.stop
          >
            <div class="flex items-center gap-2 text-sm font-semibold">
              <Circle v-if="clipCaptureIsRecording" class="size-3 fill-rose-400 text-rose-400" aria-hidden="true" />
              <Film v-else class="size-4 text-primary" aria-hidden="true" />
              <span v-if="clipCaptureIsRecording">{{ t('player.clipRecording') }}</span>
              <span v-else-if="clipCapturePhase === 'processing'">{{ clipExportError || t('player.clipProcessing') }}</span>
              <span v-else-if="clipCapturePhase === 'success'">{{ t('player.clipSavedToLibrary') }}</span>
              <span v-else>{{ clipExportError || t('player.clipExportFailed') }}</span>
              <span v-if="clipCaptureIsRecording" class="ml-auto font-mono tabular-nums text-muted-foreground">{{ clipCaptureElapsedSec.toFixed(1) }}s</span>
              <Button v-if="clipCapturePhase === 'processing' && clipCapture.taskId.value" size="sm" variant="ghost" @click="cancelClipExport" :tooltip="t('common.cancel')">{{ t('common.cancel') }}</Button>
            </div>
            <div v-if="clipCaptureIsRecording" class="mt-2 h-1 overflow-hidden rounded-full bg-muted">
              <div
                class="h-full origin-left rounded-full bg-rose-400 transition-transform duration-200 ease-linear motion-reduce:transition-none"
                :style="{ transform: `scaleX(${clipCaptureProgress})` }"
              />
            </div>
          </div>
        </Transition>
        <div
          class="pointer-events-none absolute inset-0 z-[5]"
          :class="curatedShutterActive ? 'curated-shutter-ring' : ''"
          aria-hidden="true"
        />
        <video
          v-if="playbackSrc"
          ref="videoRef"
          class="h-full max-h-full w-full max-w-full object-contain"
          :class="videoAreaCursorClass"
          :controls="useNativeBrowserControls"
          crossorigin="use-credentials"
          playsinline
          :preload="videoPreloadMode"
          @click.stop="onVideoSurfaceClick"
          @timeupdate="onTimeUpdate"
          @progress="onVideoProgress"
          @loadedmetadata="onLoadedMetadata"
          @resize="syncVideoAspectRatio"
          @loadeddata="onVideoLoadedData"
          @canplay="onCanPlayForAutoplay"
          @play="onPlay"
          @pause="onPause"
          @waiting="onVideoWaiting"
          @seeking="onVideoSeeking"
          @seeked="onVideoSeeked"
          @ended="onVideoEnded"
          @error="onVideoError"
        >
          <track
            v-if="useNativeTrackSubtitles"
            :key="playerSubtitles.vttUrl.value"
            kind="subtitles"
            :src="playerSubtitles.vttUrl.value"
            :label="playerSubtitles.preferences.value.mode"
            default
          />
        </video>

        <div
          v-else
          class="pointer-events-none flex max-w-lg flex-col items-center gap-3 px-4 text-center text-white/80"
        >
          <p class="text-lg font-semibold text-white">
            {{ isResolvingPlayback ? t("common.loading") : t("player.noOnlineSrc") }}
          </p>
          <p class="text-sm text-white/65">
            {{ noStreamHint }}
          </p>
        </div>
        <div v-if="playbackSrc && playerSubtitles.text.value && !useNativeTrackSubtitles" data-player-subtitle class="pointer-events-none absolute inset-x-4 text-center" :style="{ bottom: `${playerSubtitles.preferences.value.position}%`, fontSize: `${playerSubtitles.preferences.value.size}px`, zIndex: 6 }" aria-live="off">
          <span class="inline whitespace-pre-line rounded px-2 py-1 text-white" :style="{ background: playerSubtitles.preferences.value.background ? 'rgba(0,0,0,.72)' : 'transparent', textShadow: '0 1px 3px black', lineHeight: '1.5' }">{{ playerSubtitles.text.value }}</span>
        </div>

        <div
          v-if="playbackError"
          class="glass-panel pointer-events-auto absolute inset-x-6 z-20 rounded-2xl border border-destructive/40 px-4 py-3 text-center text-sm text-destructive"
          :style="{ bottom: feedbackBottom }"
          @click.stop
        >
          {{ playbackError }}
        </div>

        <Transition
          enter-active-class="transition duration-200 ease-out"
          enter-from-class="opacity-0 scale-95"
          enter-to-class="opacity-100 scale-100"
          leave-active-class="transition duration-200 ease-in"
          leave-from-class="opacity-100 scale-100"
          leave-to-class="opacity-0 scale-95"
        >
          <div
            v-if="showCenteredBusyOverlay"
            class="pointer-events-none absolute inset-0 z-20 flex items-center justify-center px-6"
          >
            <div class="player-glass glass-media flex max-w-sm items-center gap-2 rounded-full border border-white/15 px-5 py-3 text-center text-white">
              <Loader2 class="size-4 shrink-0 animate-spin text-white/85 motion-reduce:animate-none" aria-hidden="true" />
              <span class="text-sm font-medium tracking-[0.01em] text-white/88">{{ playbackBusyLabel }}</span>
            </div>
          </div>
        </Transition>
      </div>

      <div
        v-show="!useNativeBrowserControls"
        ref="playbackFooterRef"
        class="absolute inset-x-0 bottom-0 z-10 mx-auto max-w-[70rem] bg-gradient-to-t from-black/70 via-black/30 to-transparent px-2 pt-8 pb-[max(0.5rem,var(--safe-area-bottom))] sm:bg-none sm:px-5 sm:pt-0 sm:pb-5"
        :class="[CHROME_LAYER_TRANSITION, chromeLayerVisibleClass]"
      >
        <PlayerControlPanel
          :elapsed="formatClock(displayedCurrentTimeSec)"
          :duration="totalDurationSec > 0 ? formatClock(totalDurationSec) : '—'"
        >
          <template #timeline>
            <div
              ref="progressSliderRootRef"
              class="relative min-w-0 flex-1"
              @mousemove="onProgressHoverMove"
              @mouseleave="onProgressHoverLeave"
            >
              <Slider
                :model-value="progressSliderValue"
                :max="Math.max(totalDurationSec, 0.25)"
                :step="0.1"
                :disabled="!playbackSrc || totalDurationSec <= 0"
                :aria-label="t('player.progressAria')"
                class="relative z-10 w-full"
                @update:model-value="onProgressSliderInput"
                @value-commit="onProgressSliderCommit"
              />

              <div
                v-if="bufferedTrackPercent > playedTrackPercent"
                class="pointer-events-none absolute inset-x-0 top-1/2 z-[11] h-1.5 -translate-y-1/2 overflow-hidden rounded-full"
                aria-hidden="true"
              >
                <div
                  class="absolute inset-y-0 rounded-full bg-white/26"
                  :style="bufferedAheadStyle"
                />
              </div>

              <PlayerProgressFrameMarkers
                v-if="frameMarkers.length > 0 && totalDurationSec > 0"
                :markers="frameMarkers"
                :duration-sec="totalDurationSec"
                @seek="onFrameMarkerSeek"
              />

              <div
                v-if="progressHoverRatio != null"
                data-slot="player-progress-hover-indicator"
                class="pointer-events-none absolute top-1/2 z-[13] h-0 -translate-x-1/2"
                :style="{ left: `${progressHoverRatio * 100}%` }"
                aria-hidden="true"
              >
                <span
                  class="absolute bottom-[4px] left-1/2 -translate-x-1/2 border-x-[5px] border-t-[6px] border-x-transparent border-t-primary"
                />
                <span
                  class="absolute top-[4px] left-1/2 -translate-x-1/2 border-x-[5px] border-b-[6px] border-x-transparent border-b-primary"
                />
              </div>
            </div>
          </template>

          <p
            v-if="curatedCaptureError"
            class="text-center text-xs text-amber-300/95"
          >
            {{ curatedCaptureError }}
          </p>

          <PlayerTransportControls
            in-glass-panel
            :disabled="!playbackSrc"
            :playing="isPlaying"
            :volume-values="volumeSliderDisplay"
            :volume-percent="volumePercentLabel"
            :muted="volumeIconIsMuted"
            :labels="{
              play: t('player.ariaPlay'), pause: t('player.ariaPause'),
              seekBack: t('player.seekBackAria', { seconds: playbackSeekBackwardStep }),
              seekForward: t('player.seekForwardAria', { seconds: playbackSeekForwardStep }),
              volume: t('player.volumeAria'), mute: t('player.ariaMute'), unmute: t('player.ariaUnmute'),
            }"
            @toggle="togglePlayPause"
            @seek-back="seekDelta(-playbackSeekBackwardStep)"
            @seek-forward="seekDelta(playbackSeekForwardStep)"
            @mute="toggleMute"
            @volume="onVolumeSlider"
          >
            <template #previous>
              <Button
                v-if="playlistActive"
                variant="ghost"
                size="icon"
                class="rounded-full"
                :disabled="!playlistPrevious"
                data-player-playlist-prev
                :aria-label="t('player.playlistPrevAria')"
                @click="openPlaylistPrevious"
              >
                <SkipBack />
              </Button>
            </template>
            <template #next>
              <Button
                v-if="playlistActive"
                variant="ghost"
                size="icon"
                class="rounded-full"
                :disabled="!playlistNext"
                data-player-playlist-next
                :aria-label="t('player.playlistNextAria')"
                @click="openPlaylistNext"
              >
                <SkipForward />
              </Button>
            </template>
            <Button data-player-capture variant="ghost" size="icon" class="rounded-full" :disabled="!playbackSrc" :aria-label="t('curated.captureAction')" :title="t('curated.captureAction')" @click="captureSingleFrame"><Camera /></Button>
            <Button data-player-capture variant="ghost" size="icon" class="rounded-full" :disabled="!playbackSrc || clipCapturePhase === 'processing'" :aria-label="clipCaptureIsRecording ? t('curated.stopClip') : clipFormat.toUpperCase()" :title="clipCaptureIsRecording ? t('curated.stopClip') : clipFormat.toUpperCase()" :aria-pressed="clipCaptureIsRecording" @click="toggleClipRecording"><Film /></Button>
            <DropdownMenu>
              <DropdownMenuTrigger as-child><Button data-player-secondary variant="ghost" size="icon" class="rounded-full" :disabled="!playbackSrc" :aria-label="t('curated.clipFormat')"><ChevronDown /></Button></DropdownMenuTrigger>
              <DropdownMenuContent :portal-to="surfaceRef ?? undefined" align="end" @click.stop @pointerdown.stop>
                <DropdownMenuGroup>
                  <DropdownMenuItem @select="stepFrame(-1)">{{ t('curated.previousFrame') }}</DropdownMenuItem>
                  <DropdownMenuItem @select="stepFrame(1)">{{ t('curated.nextFrame') }}</DropdownMenuItem>
                  <DropdownMenuItem v-if="libraryService.supportsSourceFrame" @select="extractSourceFrame">{{ t('curated.captureSource') }}</DropdownMenuItem>
                </DropdownMenuGroup>
                <DropdownMenuSeparator />
                <DropdownMenuGroup>
                  <DropdownMenuRadioGroup v-model="clipFormat">
                    <DropdownMenuRadioItem value="gif" :disabled="clipCapturePhase !== 'idle'">GIF</DropdownMenuRadioItem>
                    <DropdownMenuRadioItem value="mp4" :disabled="clipCapturePhase !== 'idle'">MP4</DropdownMenuRadioItem>
                    <DropdownMenuRadioItem value="webm" :disabled="clipCapturePhase !== 'idle'">WebM</DropdownMenuRadioItem>
                  </DropdownMenuRadioGroup>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
            <Button v-if="playlistActive" data-player-auxiliary variant="ghost" size="icon" class="rounded-full" :aria-label="t('player.playlistAutoAdvanceAria')" :aria-pressed="playlistAutoAdvance" @click="setPlaylistAutoAdvance(!playlistAutoAdvance)"><Repeat2 /></Button>
            <PlayerSubtitleMenu v-model="playerSubtitles.preferences.value" :available="playerSubtitles.available.value" :error="playerSubtitles.error.value" :disabled="!playbackSrc" />
            <PlayerPlaybackSettingsMenu
              :disabled="!playbackSrc"
              :playback-rate="playbackRate"
              :playback-mode="currentPlaybackMode"
              :can-switch-to-direct="canSwitchToDirectPlayback"
              :switching-mode="isSwitchingPlaybackSession"
              :show-native-browser-controls="isMobilePlaybackViewport"
              :prefer-native-browser-controls="preferNativeBrowserControls"
              @update:playback-rate="playbackRate = $event"
              @update:playback-mode="switchPlaybackMode"
              @update:prefer-native-browser-controls="setPreferNativeBrowserControls"
            />

            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="shrink-0 rounded-full"
              :disabled="!playbackSrc"
              data-player-auxiliary
              :aria-label="nativePlayerLabel"
              @click="openNativePlayer"
            >
              <ExternalLink class="size-4 shrink-0" aria-hidden="true" />
            </Button>

            <Button
              data-player-secondary
              v-if="pipSupported"
              type="button"
              variant="ghost"
              size="icon"
              class="shrink-0 rounded-full"
              :disabled="!canTogglePip"
              :aria-busy="pipPending"
              :aria-pressed="isPipActive"
              :aria-label="isPipActive ? t('player.ariaPipExit') : t('player.ariaPipEnter')"
              @click="togglePictureInPicture"
            >
              <Loader2 v-if="pipPending" class="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
              <PictureInPicture2 v-else class="size-4 shrink-0" aria-hidden="true" />
            </Button>

            <Button data-web-info-trigger data-player-auxiliary variant="ghost" size="icon" class="rounded-full" :disabled="!playbackSrc" :aria-label="detailedStatsVisible ? t('player.hideStats') : t('player.showStats')" :aria-pressed="detailedStatsVisible" @click="toggleDetailedStats"><Info /></Button>

            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="shrink-0 rounded-full"
              :disabled="!playbackSrc"
              :aria-pressed="isSurfaceFullscreen"
              :aria-label="
                isSurfaceFullscreen ? t('player.ariaFullscreenExit') : t('player.ariaFullscreenEnter')
              "
              @click="toggleFullscreen"
            >
              <Minimize2 v-if="isSurfaceFullscreen" class="size-4 shrink-0" aria-hidden="true" />
              <Maximize2 v-else class="size-4 shrink-0" aria-hidden="true" />
            </Button>
          </PlayerTransportControls>
        </PlayerControlPanel>
      </div>
    </div>
    <button
      v-if="playlistActive && playlistPanelOpen"
      type="button"
      data-player-playlist-dismiss
      class="absolute inset-0 z-30 bg-black/25"
      :aria-label="t('player.playlistCloseAria')"
      @click="closePlaylistPanel"
    />
    <PlayerPlaylistPanel
      v-if="playlistActive && playlistPanelOpen"
      :movies="playlistVisibleItems"
      :current-movie-id="movie.id"
      :auto-advance="playlistAutoAdvance"
      :hidden-before-count="playlistHiddenBeforeCount"
      :hidden-after-count="playlistHiddenAfterCount"
      :total-count="playlistItems.length"
      :current-index="playlistCurrentIndex"
      @close="closePlaylistPanel"
      @select="openPlaylistMovie"
      @update:auto-advance="setPlaylistAutoAdvance"
      @slide-window="slidePlaylistVisibleWindow"
    />
    </div>
  </div>
  <Teleport :to="isSurfaceFullscreen && surfaceRef ? surfaceRef : 'body'">
    <div
      v-if="playerContextMenu"
      class="fixed inset-0 z-[110]"
      @click="closePlayerContextMenu"
      @contextmenu.prevent
    >
      <div
        class="glass-panel text-popover-foreground fixed min-w-[12rem] rounded-2xl border p-1 outline-none"
        :style="{ left: `${playerContextMenu.x}px`, top: `${playerContextMenu.y}px` }"
        @click.stop
      >
        <button
          type="button"
          role="menuitem"
          class="hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:text-accent-foreground relative flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm outline-hidden transition-colors disabled:pointer-events-none disabled:opacity-50"
          :disabled="!playbackSrc"
          @click="toggleDetailedStats"
        >
          <Info class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          {{ detailedStatsVisible ? t("player.hideStats") : t("player.showStats") }}
        </button>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* 画幅和工作区比例不同时，将多余空间留给页面。窄窗和竖片仍为控件保留空间。 */
.player-embedded {
  width: clamp(min(100%, 40rem), 100cqh * var(--video-aspect), 100%);
  height: clamp(min(100%, 22rem), 100cqw / var(--video-aspect), 100%);
}

.curated-shutter-ring {
  animation: curated-shutter-inset 0.2s ease-out forwards;
  box-shadow: inset 0 0 0 8px hsl(var(--primary) / 0.42);
}

@keyframes curated-shutter-inset {
  from {
    box-shadow: inset 0 0 0 8px hsl(var(--primary) / 0.46);
    opacity: 1;
  }
  to {
    box-shadow: inset 0 0 0 0 transparent;
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .curated-shutter-ring {
    animation: curated-shutter-minimal 0.2s ease-out forwards;
  }

  @keyframes curated-shutter-minimal {
    from {
      opacity: 0.85;
    }
    to {
      opacity: 0;
    }
  }
}
</style>
