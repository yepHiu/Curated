<script setup lang="ts">
import { provide, computed, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { refAutoReset, useEventListener, useMediaQuery, useTimeoutFn } from "@vueuse/core"
import PlaybackInfoPanel from "@/components/jav-library/PlaybackInfoPanel.vue"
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
import { pushAppToast } from "@/composables/use-app-toast"
import { canPlayHlsNatively, preloadHlsLibrary } from "@/lib/hls-player"
import CaptureReceipt from "@/components/jav-library/CaptureReceipt.vue"
import FrameImageViewer from "@/components/jav-library/FrameImageViewer.vue"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { createPlaybackWatchTimeTracker } from "@/lib/playback-watch-time-tracker"
import type { PlaybackDescriptorDTO } from "@/api/types"
import { createPlaybackFrameStepper } from "@/lib/player-frame-step"
import { canDirectPlaySource } from "@/lib/player-hls-recovery"
import { resolvePlaybackCapabilities } from "@/lib/playback-capabilities"
import { shouldEnterSeekWaitingState } from "@/lib/player-playback-clock"
import { formatPlaybackClock as formatClock, getPlaybackTimelineOffsetSec } from "@/lib/player-playback-timeline"
import { usePlayerStatsDiagnostics } from "@/composables/use-player-stats-diagnostics"
import { usePlayerCuratedCapture } from "@/composables/use-player-curated-capture"
import { usePlayerVolume } from "@/composables/use-player-volume"
import { usePlayerNativeLaunch } from "@/composables/use-player-native-launch"
import { usePlayerProgressClock } from "@/composables/use-player-progress-clock"
import { usePlayerHotkeys } from "@/composables/use-player-hotkeys"
import { usePlayerPlaybackSession, type SessionPlaybackMode } from "@/composables/use-player-playback-session"
import { getBrowseSourceMode } from "@/lib/library-query"
import {
  buildPlayerRouteFromActorIntent,
  buildPlayerRouteFromBrowseIntent,
} from "@/lib/navigation-intent"
import { usePlayerImmersiveChrome } from "@/lib/player-immersive-chrome"
import { usePlayerChromeLayout } from "@/composables/use-player-chrome-layout"
import { getPlayerPlaylistActorName, resolvePlayerPlaylistSource } from "@/lib/player-playlist"
import { usePictureInPicture } from "@/composables/use-picture-in-picture"
import { usePlayerMediaSession } from "@/composables/use-player-media-session"
import { usePlayerPlaylist } from "@/composables/use-player-playlist"
import { usePlayerTouchGestures } from "@/composables/use-player-touch-gestures"
import { readMobileNativeControlsPref, writeMobileNativeControlsPref } from "@/lib/mobile-playback-prefs"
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

type PlayerContextMenuState = {
  x: number
  y: number
}

const playerContextMenu = ref<PlayerContextMenuState | null>(null)
const frameStepper = createPlaybackFrameStepper()

const playbackSrc = ref<string | null>(null)
const playbackDescriptor = ref<PlaybackDescriptorDTO | null>(null)
/** descriptor 返回实际选中分片；未解析前使用路由明确指定的分片。 */
const selectedFileId = computed(/* 限定当前分片，防止上一播放文件的数据影响当前目标。 */ () => playbackDescriptor.value?.fileId ?? (typeof route.query.fileId === "string" ? route.query.fileId : undefined))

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
const playerSubtitles = usePlayerSubtitles(
  computed(() => props.movie.id),
  selectedFileId,
  currentTime,
  computed(() => getPlaybackTimelineOffsetSec(playbackDescriptor.value)),
)
const {
  duration,
  bufferedUntilSec,
  progressSliderValue,
  isScrubbingProgress,
  scrubPreviewTimeSec,
  optimisticSeekTargetSec,
  progressHoverRatio,
  totalDurationSec,
  displayedCurrentTimeSec,
  progressPercent,
  playedTrackPercent,
  bufferedTrackPercent,
  bufferedAheadStyle,
  resolveTotalDurationSec,
  stopPlaybackClockSyncLoop,
  resetPlaybackClockSyncSample,
  syncBufferedRangeFromVideo,
  clearOptimisticSeekIfSettled,
  markPlaybackReady,
  startOptimisticSeek,
  onProgressHoverMove,
  onProgressHoverLeave,
  onProgressSliderInput,
  onProgressSliderCommit,
  cleanupProgressClock,
} = usePlayerProgressClock({
  videoRef,
  progressSliderRootRef,
  playbackSrc,
  playbackDescriptor,
  isPlaying,
  isPlaybackWaiting,
  currentTime,
  clampAbsolutePlaybackTarget: (targetSec) => clampAbsolutePlaybackTarget(targetSec),
  seekToAbsolutePlaybackTime: (targetSec, options) => seekToAbsolutePlaybackTime(targetSec, options),
})
const playbackRate = ref(1)
const {
  playbackMuted,
  volumePercent,
  volumeSliderDisplay,
  volumePercentLabel,
  volumeIconIsMuted,
  applyAudioToVideo,
  onVolumeSlider,
  toggleMute,
  adjustVolume,
} = usePlayerVolume({
  videoRef,
  onVolumeFeedback: (percent) => showVolumeFeedbackIfChromeHidden(percent),
})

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
    cancelPlayerGestures()
    closePlayerContextMenu()
    closePlaylistPanel()
    capturePreviewOpen.value = false
    detailedStatsVisible.value = false
    if (surfaceRef.value && document.fullscreenElement === surfaceRef.value) {
      void document.exitFullscreen().catch(() => { /* 导航与系统退出全屏竞争时不提示。 */ })
    }
  }
})

const isNativeVideoFullscreen = ref(false)
const fullscreenError = refAutoReset<string>("", 4500)
// WebKit 的全屏方法没有返回值，部分版本拒绝请求时也不会抛错。
const { start: checkNativeFullscreen, stop: stopFullscreenCheck } = useTimeoutFn((expected: boolean) => {
  const video = videoRef.value as WebKitHTMLVideoElement | null
  if (!video || !props.foreground) return
  if (typeof video.webkitDisplayingFullscreen === "boolean") {
    isNativeVideoFullscreen.value = video.webkitDisplayingFullscreen
    syncSurfaceFullscreenFromDocument()
  }
  if (isNativeVideoFullscreen.value !== expected) fullscreenError.value = t("player.fullscreenFailed")
}, 2000, { immediate: false })
const isMobilePlaybackViewport = useMediaQuery("(max-width: 1023px)")
const preferNativeBrowserControls = ref(readMobileNativeControlsPref())
const useNativeBrowserControls = computed(
  () => isMobilePlaybackViewport.value && preferNativeBrowserControls.value,
)
const viewportRef = ref<HTMLElement | null>(null)
const { outside, headerHeight, footerHeight } = usePlayerChromeLayout(
  computed(() => isSurfaceFullscreen.value ? surfaceRef.value : viewportRef.value),
  computed(() => useNativeBrowserControls.value ? undefined : videoAspectRatio.value),
)
const feedbackBottom = computed(() => outside.value ? "12px" : `${footerHeight.value + 12}px`)
const useNativeTrackSubtitles = computed(
  () => Boolean(playerSubtitles.vttUrl.value) && (isNativeVideoFullscreen.value || useNativeBrowserControls.value),
)

function setPreferNativeBrowserControls(next: boolean) {
  preferNativeBrowserControls.value = next
  writeMobileNativeControlsPref(next)
}

function onVideoRateChange() {
  const rate = videoRef.value?.playbackRate
  if (isTouchBoosting.value || rate == null || !Number.isFinite(rate) || rate <= 0) return
  if (rate !== playbackRate.value) playbackRate.value = rate
}

function syncSurfaceFullscreenFromDocument() {
  const el = surfaceRef.value
  isSurfaceFullscreen.value = Boolean((el && document.fullscreenElement === el) || isNativeVideoFullscreen.value)
}

function setNativeFullscreen(active: boolean) {
  stopFullscreenCheck()
  fullscreenError.value = ""
  isNativeVideoFullscreen.value = active
  syncSurfaceFullscreenFromDocument()
}

watch(videoRef, () => setNativeFullscreen(false))

function onDocumentFullscreenChange() {
  syncSurfaceFullscreenFromDocument()
}

const {
  isTouchScrubbing,
  touchScrubTargetSec,
  touchScrubDeltaSec,
  isTouchBoosting,
  touchTapSeekLabel,
  onVideoStageTouchStart,
  onVideoStageTouchMove,
  onVideoStageTouchEnd,
  onVideoStageTouchCancel,
  wasRecentlyHandledByTouch,
} = usePlayerTouchGestures({
  surfaceRef,
  useNativeBrowserControls,
  playbackSrc,
  currentTime,
  totalDurationSec: computed(() => totalDurationSec.value),
  playbackRate,
  isPlaying,
  chromeVisible: computed({
    get: () => chromeVisible.value,
    set: (value: boolean) => {
      chromeVisible.value = outside.value || value
    },
  }),
  scheduleChromeIdleHide: () => scheduleChromeIdleHide(),
  seekToAbsolutePlaybackTime: (targetSec, options) => seekToAbsolutePlaybackTime(targetSec, options),
  seekDelta: (deltaSec) => seekDelta(deltaSec),
  togglePlayPause: () => togglePlayPause(),
})

watch([playbackSrc, useNativeBrowserControls, isNativeVideoFullscreen], onVideoStageTouchCancel)

const {
  curatedShutterActive,
  curatedCaptureError,
  clipExportError,
  clipFormat,
  clipCapture,
  clipCapturePhase,
  clipCaptureIsRecording,
  clipCaptureElapsedSec,
  clipCaptureProgress,
  captureQueue,
  receiptJob,
  capturePreviewOpen,
  capturePreviewUrl,
  captureLiveAnnouncement,
  frameMarkers,
  viewCapture,
  cancelCuratedPress,
  retryCapture,
  loadCuratedFrameMarkers,
  onFrameMarkerSeek,
  beginCuratedPress,
  extractSourceFrame,
  cancelClipExport,
  captureSingleFrame,
  toggleClipRecording,
  finishCuratedKeyup,
  finishClipRecordingIfActive,
  revokePreviewUrl,
  resetForSourceChange,
  cleanupCuratedCapture,
} = usePlayerCuratedCapture({
  libraryService,
  t,
  movie: computed(() => props.movie),
  selectedFileId,
  videoRef,
  currentTime,
  totalDurationSec: computed(() => totalDurationSec.value),
  getAbsolutePlaybackTime: (localTimeSec) => getAbsolutePlaybackTime(localTimeSec),
  getPlaybackLoadSeq: () => getPlaybackLoadSeq(),
  isPlaybackDisposed: () => isPlaybackDisposed(),
  seekToAbsolutePlaybackTime: (targetSec) => seekToAbsolutePlaybackTime(targetSec),
})

const immersiveChrome = usePlayerImmersiveChrome({
  hasPlayback: computed(() => Boolean(playbackSrc.value)),
  isPlaying,
  outside,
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

// 快捷键延后已显示控件的隐藏时间，隐藏时仍只显示操作反馈。
useEventListener(window, "keydown", () => {
  if (props.foreground && chromeVisible.value) scheduleChromeIdleHide()
})

const {
  detailedStatsVisible,
  statsExportBusy,
  statsExportFeedback,
  statsLabels,
  sessionDiagnostics,
  playbackStatsGroups,
  toggleDetailedStats,
  closeDetailedStats,
  exportPlaybackInfo,
  stopSessionDiagnosticsPoll,
  invalidateSessionDiagnosticsPoll,
  markHlsSeekKind,
  resetPlaybackStats,
  refreshPlaybackStatsFromVideo,
  detachHlsStats,
  bindHlsStats,
  stopFpsTracking,
  startFpsTracking,
} = usePlayerStatsDiagnostics({
  libraryService,
  locale,
  videoRef,
  surfaceRef,
  playbackSrc,
  playbackDescriptor,
  playbackError,
  isPlaying,
  currentTime,
  displayedCurrentTimeSec: computed(() => displayedCurrentTimeSec.value),
  totalDurationSec: computed(() => totalDurationSec.value),
  progressPercent: computed(() => progressPercent.value),
  fileBasename: computed(() => fileBasename.value),
  pipSupported,
  isPipActive,
  volumePercent: computed(() => volumePercent.value),
  playbackMuted,
  getHlsInstance: () => getHlsInstance(),
  isPlaybackDisposed: () => isPlaybackDisposed(),
  onSessionUnavailable: (unavailable) => handleSessionUnavailable(unavailable),
  onFatalHlsError: (type) => {
    void recoverHlsPlayback(type)
  },
  onRestorePreviousPlayback: () => restorePreviousPlayback(),
  closePlayerContextMenu: () => closePlayerContextMenu(),
  onHlsLevelFrameRate: (fps) => frameStepper.setFrameRate(fps),
  onFrameStepObserve: (metadata, isActive) => frameStepper.observe(metadata, isActive),
  onFrameStepInterrupt: () => frameStepper.interrupt(),
})

const {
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
} = usePlayerPlaybackSession({
  libraryService,
  route,
  router,
  t,
  movie: computed(() => props.movie),
  autoplay: computed(() => props.autoplay),
  foreground: computed(() => props.foreground),
  selectedFileId,
  videoRef,
  playbackSrc,
  playbackDescriptor,
  playbackError,
  isResolvingPlayback,
  isSwitchingPlaybackSession,
  isPlaybackWaiting,
  isPlaying,
  currentTime,
  playbackRate,
  watchTimeTracker,
  formatClientError,
  duration,
  bufferedUntilSec,
  progressSliderValue,
  isScrubbingProgress,
  scrubPreviewTimeSec,
  optimisticSeekTargetSec,
  totalDurationSec,
  resolveTotalDurationSec,
  stopPlaybackClockSyncLoop,
  resetPlaybackClockSyncSample,
  syncBufferedRangeFromVideo,
  clearOptimisticSeekIfSettled,
  markPlaybackReady,
  getEncoderSpeed: () => sessionDiagnostics.value.encoderSpeed,
  markHlsSeekKind,
  detachHlsStats,
  bindHlsStats,
  resetPlaybackStats,
  refreshPlaybackStatsFromVideo,
  startFpsTracking,
  stopFpsTracking,
  invalidateSessionDiagnosticsPoll,
  hideDetailedStats: () => {
    detailedStatsVisible.value = false
  },
  videoAspectRatio,
  syncVideoAspectRatio,
  applyAudioToVideo,
  closePlayerContextMenu,
  clearIdleHideTimer,
  showChrome: () => {
    chromeVisible.value = true
  },
  showPlaybackFeedbackIfChromeHidden,
  requestExitPictureInPictureFor,
  setPipActive: (active) => {
    isPipActive.value = active
  },
  syncPipActiveFromDocument,
  resetFrameStepper: () => frameStepper.reset(),
  interruptFrameStepper: () => frameStepper.interrupt(),
  resetCuratedForSourceChange: resetForSourceChange,
  loadCuratedFrameMarkers,
  cancelCuratedPress,
  finishClipRecordingIfActive,
  playlistAutoAdvance,
  playlistActive,
  playlistNextId: computed(() => playlistNext.value?.id),
  openMoviePart,
  openPlaylistMovie,
})

startWatchers()

function cancelPlayerGestures() {
  cancelCuratedPress()
  onVideoStageTouchCancel()
}

// 触摸结束后浏览器会合成 mousemove，只有实际移动指针才唤醒控件。
function onPagePointerMove(event: PointerEvent) {
  if (event.pointerType !== "touch") immersiveChrome.onPageMouseMove()
}

function onVisibilityChange() {
  if (document.visibilityState === "hidden") {
    cancelPlayerGestures()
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
  window.addEventListener("pointermove", onPagePointerMove, { passive: true })
  document.addEventListener("visibilitychange", onVisibilityChange)
  window.addEventListener("beforeunload", onWindowBeforeUnload)
  window.addEventListener("blur", cancelPlayerGestures)
})

onBeforeUnmount(() => {
  revokePreviewUrl()
  disposeBeforeUnmount()
})

onUnmounted(() => {
  disposeOnUnmounted()
  document.removeEventListener("fullscreenchange", onDocumentFullscreenChange)
  window.removeEventListener("keydown", onPlaybackKeydown)
  window.removeEventListener("keyup", onPlaybackKeyup)
  window.removeEventListener("pointermove", onPagePointerMove)
  document.removeEventListener("visibilitychange", onVisibilityChange)
  window.removeEventListener("beforeunload", onWindowBeforeUnload)
  window.removeEventListener("blur", cancelPlayerGestures)
  stopSessionDiagnosticsPoll()
  cleanupCuratedCapture()
  cleanupProgressClock()
  clearIdleHideTimer()
  immersiveChrome.dispose()
  onVideoStageTouchCancel()
  stopFpsTracking()
  closePlayerContextMenu()
})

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

/** 左键单击画面区域（视频或上下黑边）切换播放/暂停；触控手势后忽略合成 click。 */
function onVideoSurfaceClick() {
  closePlayerContextMenu()
  if (!playbackSrc.value || useNativeBrowserControls.value) return
  if (wasRecentlyHandledByTouch()) return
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

const {
  onPlaybackKeydown,
  onPlaybackKeyup,
} = usePlayerHotkeys({
  foreground: computed(() => props.foreground),
  playbackSrc,
  surfaceRef,
  pipSupported,
  seekBackwardStep: playbackSeekBackwardStep,
  seekForwardStep: playbackSeekForwardStep,
  hasContextMenu: () => Boolean(playerContextMenu.value),
  closeContextMenu: closePlayerContextMenu,
  hasPlaylistPanel: () => playlistPanelOpen.value,
  closePlaylistPanel,
  togglePlayPause,
  seekDelta,
  stepFrame,
  togglePictureInPicture,
  toggleMute,
  adjustVolume,
  beginCuratedPress,
  finishCuratedKeyup,
})

async function toggleFullscreen() {
  const el = surfaceRef.value
  const video = videoRef.value as WebKitHTMLVideoElement | null
  if (!el || !video) return
  fullscreenError.value = ""
  stopFullscreenCheck()
  try {
    if (isNativeVideoFullscreen.value) {
      if (!video.webkitExitFullscreen) {
        fullscreenError.value = t("player.fullscreenUnsupported")
        return
      }
      checkNativeFullscreen(false)
      video.webkitExitFullscreen()
      return
    }
    if (document.fullscreenElement) {
      await document.exitFullscreen()
      return
    }
    if (typeof el.requestFullscreen === "function" && document.fullscreenEnabled !== false) {
      try {
        await el.requestFullscreen()
        return
      } catch (error) {
        if (videoRef.value !== video || !props.foreground) return
        if (!video.webkitEnterFullscreen) throw error
      }
    }
    if (!video.webkitEnterFullscreen) {
      fullscreenError.value = t("player.fullscreenUnsupported")
      return
    }
    checkNativeFullscreen(true)
    video.webkitEnterFullscreen()
  } catch {
    stopFullscreenCheck()
    if (videoRef.value === video && props.foreground) fullscreenError.value = t("player.fullscreenFailed")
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

const {
  nativePlayerLabel,
  openNativePlayer,
} = usePlayerNativeLaunch({
  libraryService,
  t,
  movie: computed(() => props.movie),
  selectedFileId,
  playbackSrc,
  currentTime,
  formatClientError,
  onAfterLaunchRequested: () => terminateActiveHlsPlaybackSession("HLS session closed after browser native-player handoff"),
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
  <div ref="viewportRef" class="player-viewport flex h-full min-h-0 items-center justify-center p-0 [container-type:size] sm:px-(--app-page-gutter) sm:pt-2 sm:pb-[var(--app-page-py)] lg:pb-[var(--app-page-py-lg)]">
    <div
      ref="surfaceRef"
      data-web-player-surface
      class="dark relative flex size-full min-h-0 min-w-0 flex-col overflow-hidden bg-black"
      :style="{
        '--video-aspect': videoAspectRatio,
        '--player-bars': outside ? `${headerHeight + footerHeight}px` : undefined,
        '--player-gap': outside ? '0.75rem' : undefined,
      }"
      :class="[surfaceCursorClass, {
        'sm:rounded-3xl sm:shadow-card sm:ring-1 sm:ring-border md:rounded-[2rem]': !isSurfaceFullscreen,
        'player-embedded': !isSurfaceFullscreen && videoAspectRatio,
      }]"
      @contextmenu="onPlayerContextMenu"
      @pointerdown.capture="onPagePointerMove"
      @wheel.passive.capture="immersiveChrome.revealChrome"
    >
      <div
        class="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
        :style="outside ? { paddingTop: `${headerHeight}px`, paddingBottom: `${footerHeight}px` } : undefined"
      >
      <PlayerGlassHeader
        ref="playerHeader"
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
        :style="{ bottom: `${footerHeight + 12}px` }"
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
          @ratechange="onVideoRateChange"
          @webkitbeginfullscreen="setNativeFullscreen(true)"
          @webkitendfullscreen="setNativeFullscreen(false)"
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
          v-if="fullscreenError"
          role="alert"
          data-player-fullscreen-error
          class="player-glass glass-media pointer-events-none absolute inset-x-6 z-[21] mx-auto w-fit rounded-2xl px-4 py-3 text-center text-sm text-white"
          :style="{ bottom: feedbackBottom }"
        >
          {{ fullscreenError }}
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
        ref="playerFooter"
        data-web-player-footer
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
/* 手机横屏时顶栏覆盖画面，标题下移避开返回键。全屏没有壳层顶栏。 */
@media (max-width: 767px), (max-width: 1023px) and (max-height: 512px) and (pointer: coarse) {
  .player-viewport { padding: 0; }
  [data-web-player-surface] { border-radius: 0; }
  [data-web-player-surface] header {
    padding-top: calc(var(--app-header-min-height) + 0.25rem);
    padding-left: max(0.75rem, var(--safe-area-left));
    padding-right: max(0.75rem, var(--safe-area-right));
  }
  [data-web-player-surface]:fullscreen header { padding-top: max(0.75rem, var(--safe-area-top)); }
  [data-web-player-footer] {
    padding-left: max(0.5rem, var(--safe-area-left));
    padding-right: max(0.5rem, var(--safe-area-right));
    padding-bottom: max(0.5rem, var(--safe-area-bottom));
  }
}

/* 画幅和工作区比例不同时，将多余空间留给页面。窄窗和竖片仍为控件保留空间。 */
.player-embedded {
  width: clamp(min(100%, 40rem), 100cqh * var(--video-aspect), 100%);
  /* 余量充足时让两栏与画面各留一段间距，临界高度下先收掉间距。 */
  height: clamp(min(100%, 22rem), 100cqw / var(--video-aspect) + var(--player-bars, 0px) + 2 * var(--player-gap, 0px), 100%);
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
