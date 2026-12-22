import { computed, ref, watch, type Ref } from "vue"
import type { PlaybackDescriptorDTO } from "@/api/types"
import {
  clearOptimisticSeekTargetIfSettled,
  hasAuthoritativeClockMoved,
  shouldEnterSeekWaitingState,
  shouldReconcileDisplayedPlaybackTime,
} from "@/lib/player-playback-clock"
import {
  getAbsolutePlaybackTimeSec,
  normalizeProgressTargetSec as normalizePlaybackProgressTargetSec,
  resolvePlaybackTotalDurationSec,
} from "@/lib/player-playback-timeline"
import { shouldBlurPlaybackSliderAfterCommit } from "@/lib/player-shortcuts"

export interface UsePlayerProgressClockOptions {
  videoRef: Ref<HTMLVideoElement | null>
  progressSliderRootRef: Ref<HTMLElement | null>
  playbackSrc: Ref<string | null>
  playbackDescriptor: Ref<PlaybackDescriptorDTO | null>
  isPlaying: Ref<boolean>
  isPlaybackWaiting: Ref<boolean>
  currentTime: Ref<number>
  clampAbsolutePlaybackTarget: (targetSec: number) => number
  seekToAbsolutePlaybackTime: (
    targetSec: number,
    options?: { previousDisplayedTimeSec?: number },
  ) => Promise<void> | void
}

const PLAYBACK_CLOCK_SYNC_INTERVAL_MS = 250

export function usePlayerProgressClock(options: UsePlayerProgressClockOptions) {
  const duration = ref(0)
  const bufferedUntilSec = ref(0)
  const progressSliderValue = ref([0])
  const isScrubbingProgress = ref(false)
  const scrubPreviewTimeSec = ref<number | null>(null)
  const optimisticSeekTargetSec = ref<number | null>(null)
  /** 悬停进度条时的指针位置（0–1），驱动轨道上下的一对主题色三角指示 */
  const progressHoverRatio = ref<number | null>(null)

  let playbackClockSyncIntervalId: number | null = null
  let lastAuthoritativePlaybackTimeSec: number | null = null
  let progressSliderFocusRestoreTimer: number | null = null

  function resolveTotalDurationSec(
    descriptor: PlaybackDescriptorDTO | null = options.playbackDescriptor.value,
    mediaDurationSec: number = duration.value,
  ): number {
    return resolvePlaybackTotalDurationSec(descriptor, mediaDurationSec)
  }

  const totalDurationSec = computed(() => resolveTotalDurationSec())

  const displayedCurrentTimeSec = computed(() =>
    isScrubbingProgress.value && scrubPreviewTimeSec.value != null
      ? scrubPreviewTimeSec.value
      : options.currentTime.value,
  )

  const progressPercent = computed(() => {
    const total = totalDurationSec.value
    if (!total) return 0
    return Math.max(0, Math.min(100, (options.currentTime.value / total) * 100))
  })

  function normalizeProgressTargetSec(rawValue: number): number {
    return normalizePlaybackProgressTargetSec(rawValue, totalDurationSec.value)
  }

  const playedTrackPercent = computed(() => {
    const total = totalDurationSec.value
    if (!total) return 0
    const playedSec = normalizeProgressTargetSec(progressSliderValue.value[0] ?? options.currentTime.value)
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
      options.playbackSrc.value &&
        (options.isPlaying.value || optimisticSeekTargetSec.value != null || options.isPlaybackWaiting.value),
    )
  }

  function readAuthoritativePlaybackClockSample():
    | { absoluteTimeSec: number; advanced: boolean }
    | null {
    const v = options.videoRef.value
    if (!v || !options.playbackSrc.value) return null
    const absoluteTimeSec = options.clampAbsolutePlaybackTarget(
      getAbsolutePlaybackTimeSec(v.currentTime, options.playbackDescriptor.value),
    )
    const previous = lastAuthoritativePlaybackTimeSec
    const advanced = hasAuthoritativeClockMoved(previous, absoluteTimeSec)
    lastAuthoritativePlaybackTimeSec = absoluteTimeSec
    return {
      absoluteTimeSec,
      advanced,
    }
  }

  function clearOptimisticSeekState(
    absoluteTimeSec: number = options.currentTime.value,
    clearOptions: { allowStaleDriftClear?: boolean } = {},
  ) {
    const target = optimisticSeekTargetSec.value
    if (target == null) return
    if (!clearOptions.allowStaleDriftClear) {
      if (Math.abs(absoluteTimeSec - target) <= 1) {
        optimisticSeekTargetSec.value = null
      }
      return
    }
    optimisticSeekTargetSec.value = clearOptimisticSeekTargetIfSettled(target, absoluteTimeSec)
  }

  function clearOptimisticSeekIfSettled(absoluteTimeSec: number = options.currentTime.value) {
    clearOptimisticSeekState(absoluteTimeSec)
  }

  function markPlaybackReady() {
    options.isPlaybackWaiting.value = false
    clearOptimisticSeekIfSettled()
  }

  function startOptimisticSeek(
    targetSec: number,
    seekOptions: { enterWaitingState?: boolean } = {},
  ) {
    const clamped = options.clampAbsolutePlaybackTarget(targetSec)
    optimisticSeekTargetSec.value = clamped
    options.currentTime.value = clamped
    progressSliderValue.value = [clamped]
    options.isPlaybackWaiting.value = seekOptions.enterWaitingState === true
  }

  function reconcileDisplayedPlaybackClock() {
    const v = options.videoRef.value
    const sample = readAuthoritativePlaybackClockSample()
    if (!v || !sample) return

    const canClearStaleOptimisticSeek = sample.advanced || !options.isPlaybackWaiting.value
    clearOptimisticSeekState(sample.absoluteTimeSec, {
      allowStaleDriftClear: canClearStaleOptimisticSeek,
    })

    if (
      shouldReconcileDisplayedPlaybackTime({
        displayedTimeSec: options.currentTime.value,
        authoritativeTimeSec: sample.absoluteTimeSec,
        optimisticSeekTargetSec: optimisticSeekTargetSec.value,
        isScrubbingProgress: isScrubbingProgress.value,
        isPlaybackWaiting: options.isPlaybackWaiting.value,
        authoritativeClockAdvanced: sample.advanced,
      })
    ) {
      options.currentTime.value = sample.absoluteTimeSec
    }

    if (sample.advanced && v.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) {
      options.isPlaybackWaiting.value = false
    }
  }

  function syncPlaybackClockLoopState() {
    stopPlaybackClockSyncLoop()
    if (!shouldRunPlaybackClockSyncLoop()) {
      if (!options.playbackSrc.value) {
        resetPlaybackClockSyncSample()
      }
      return
    }
    playbackClockSyncIntervalId = window.setInterval(() => {
      reconcileDisplayedPlaybackClock()
    }, PLAYBACK_CLOCK_SYNC_INTERVAL_MS)
  }

  watch(
    [options.isPlaying, options.playbackSrc, optimisticSeekTargetSec, options.isPlaybackWaiting],
    () => {
      syncPlaybackClockLoopState()
    },
    { immediate: true },
  )

  function syncBufferedRangeFromVideo() {
    const v = options.videoRef.value
    const descriptor = options.playbackDescriptor.value
    const total = totalDurationSec.value
    if (!v || !descriptor || !options.playbackSrc.value || total <= 0) {
      bufferedUntilSec.value = 0
      return
    }

    const ranges = v.buffered
    if (!ranges || ranges.length <= 0) {
      bufferedUntilSec.value = 0
      return
    }

    const absoluteCurrent = getAbsolutePlaybackTimeSec(v.currentTime, descriptor)
    let matchedEndSec = 0
    let nearestAheadStartSec = Number.POSITIVE_INFINITY
    let nearestAheadEndSec = 0

    for (let index = 0; index < ranges.length; index += 1) {
      const absoluteStart = getAbsolutePlaybackTimeSec(ranges.start(index), descriptor)
      const absoluteEnd = getAbsolutePlaybackTimeSec(ranges.end(index), descriptor)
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
    progressSliderValue.value = [normalizeProgressTargetSec(options.currentTime.value)]
  }

  function onProgressHoverMove(event: MouseEvent) {
    const root = options.progressSliderRootRef.value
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

  function blurFocusedProgressSliderElement() {
    const activeElement = document.activeElement
    if (!shouldBlurPlaybackSliderAfterCommit(activeElement, options.progressSliderRootRef.value)) return
    if (!(activeElement instanceof HTMLElement)) return
    activeElement.blur()
  }

  function restoreGlobalPlaybackHotkeysAfterProgressCommit() {
    blurFocusedProgressSliderElement()
    if (progressSliderFocusRestoreTimer) clearTimeout(progressSliderFocusRestoreTimer)
    progressSliderFocusRestoreTimer = window.setTimeout(() => {
      progressSliderFocusRestoreTimer = null
      blurFocusedProgressSliderElement()
    }, 0)
  }

  function onProgressSliderCommit(values?: number[]) {
    const next = normalizeProgressTargetSec(values?.[0] ?? 0)
    const previous = options.currentTime.value
    const descriptor = options.playbackDescriptor.value
    progressSliderValue.value = [next]
    isScrubbingProgress.value = false
    scrubPreviewTimeSec.value = null
    startOptimisticSeek(next, {
      enterWaitingState: shouldEnterSeekWaitingState(descriptor?.mode),
    })
    void options.seekToAbsolutePlaybackTime(next, { previousDisplayedTimeSec: previous })
    restoreGlobalPlaybackHotkeysAfterProgressCommit()
  }

  watch(
    [options.currentTime, totalDurationSec, isScrubbingProgress],
    () => {
      syncProgressSliderFromPlayback()
    },
    { immediate: true },
  )

  function cleanupProgressClock() {
    stopPlaybackClockSyncLoop()
    resetPlaybackClockSyncSample()
    if (progressSliderFocusRestoreTimer) {
      clearTimeout(progressSliderFocusRestoreTimer)
      progressSliderFocusRestoreTimer = null
    }
  }

  return {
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
  }
}
