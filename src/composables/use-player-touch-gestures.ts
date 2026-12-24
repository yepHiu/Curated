import { ref, type ComputedRef, type Ref } from "vue"
import {
  computeDragSeekTargetSec,
  MOBILE_DOUBLE_TAP_SEEK_SEC,
  MOBILE_LONG_PRESS_MS,
  MOBILE_LONG_PRESS_RATE,
  resolveDoubleTapZone,
} from "@/lib/player-touch-gestures"
import { isInEdgeBackZone } from "@/lib/touch-gestures"

export interface UsePlayerTouchGesturesOptions {
  surfaceRef: Ref<HTMLElement | null>
  useNativeBrowserControls: ComputedRef<boolean>
  playbackSrc: Ref<string | null>
  currentTime: Ref<number>
  totalDurationSec: ComputedRef<number>
  playbackRate: Ref<number>
  isPlaying: Ref<boolean>
  chromeVisible: Ref<boolean>
  scheduleChromeIdleHide: () => void
  seekToAbsolutePlaybackTime: (
    targetSec: number,
    options?: { previousDisplayedTimeSec?: number },
  ) => Promise<void> | void
  seekDelta: (deltaSec: number) => void
  togglePlayPause: () => Promise<void> | void
}

function isInteractiveTouchTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(target.closest('button, a, input, [role="slider"], [role="menu"], [data-slot="dropdown-menu-content"]'))
}

export function usePlayerTouchGestures(options: UsePlayerTouchGesturesOptions) {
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
    if (options.useNativeBrowserControls.value || !options.playbackSrc.value) return
    if (event.touches.length !== 1) {
      onVideoStageTouchCancel()
      return
    }
    if (isInteractiveTouchTarget(event.target)) return
    const touch = event.touches[0]!
    if (isInEdgeBackZone(touch.clientX)) return

    touchGestureActive = true
    touchMovedBeyondTap = false
    touchStartX = touch.clientX
    touchStartY = touch.clientY
    touchStartTimeSec = options.currentTime.value
    isTouchScrubbing.value = false
    touchScrubDeltaSec.value = 0

    clearTouchLongPressTimer()
    touchLongPressTimer = setTimeout(() => {
      touchLongPressTimer = null
      if (!touchGestureActive || touchMovedBeyondTap) return
      touchRateBeforeBoost = options.playbackRate.value
      isTouchBoosting.value = true
      options.playbackRate.value = Math.max(MOBILE_LONG_PRESS_RATE, touchRateBeforeBoost)
      touchLastHandledAt = Date.now()
    }, MOBILE_LONG_PRESS_MS)
  }

  function onVideoStageTouchMove(event: TouchEvent) {
    if (!touchGestureActive) return
    if (event.touches.length !== 1) return onVideoStageTouchCancel()
    const touch = event.touches[0]!
    const dx = touch.clientX - touchStartX
    const dy = touch.clientY - touchStartY
    if (Math.hypot(dx, dy) > 10) {
      touchMovedBeyondTap = true
      clearTouchLongPressTimer()
    }
    if (isTouchBoosting.value) return
    if (isTouchScrubbing.value || (Math.abs(dx) > 12 && Math.abs(dx) > Math.abs(dy) * 1.2)) {
      const surfaceWidth = options.surfaceRef.value?.getBoundingClientRect().width || window.innerWidth
      const next = computeDragSeekTargetSec(touchStartTimeSec, dx, surfaceWidth, options.totalDurationSec.value)
      isTouchScrubbing.value = true
      touchScrubTargetSec.value = next.targetSec
      touchScrubDeltaSec.value = next.deltaSec
      event.preventDefault()
    }
  }

  function onVideoStageTouchEnd(event: TouchEvent) {
    clearTouchLongPressTimer()
    if (!touchGestureActive) return
    if (event.touches.length) return onVideoStageTouchCancel()
    touchGestureActive = false
    touchLastHandledAt = Date.now()

    if (isTouchBoosting.value) {
      isTouchBoosting.value = false
      options.playbackRate.value = touchRateBeforeBoost
      return
    }

    if (isTouchScrubbing.value) {
      const targetSec = touchScrubTargetSec.value
      isTouchScrubbing.value = false
      touchScrubDeltaSec.value = 0
      void options.seekToAbsolutePlaybackTime(targetSec, { previousDisplayedTimeSec: touchStartTimeSec })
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
      const rect = options.surfaceRef.value?.getBoundingClientRect()
      const zone = resolveDoubleTapZone(touch.clientX, rect?.left ?? 0, rect?.width ?? window.innerWidth)
      if (zone === "left") {
        options.seekDelta(-MOBILE_DOUBLE_TAP_SEEK_SEC)
        showTouchTapSeekHud(-MOBILE_DOUBLE_TAP_SEEK_SEC)
      } else if (zone === "right") {
        options.seekDelta(MOBILE_DOUBLE_TAP_SEEK_SEC)
        showTouchTapSeekHud(MOBILE_DOUBLE_TAP_SEEK_SEC)
      } else {
        void options.togglePlayPause()
      }
      return
    }

    touchLastTapAt = now
    touchLastTapX = touch.clientX
    touchLastTapY = touch.clientY
    if (touchSingleTapTimer !== null) clearTimeout(touchSingleTapTimer)
    touchSingleTapTimer = setTimeout(() => {
      touchSingleTapTimer = null
      options.chromeVisible.value = !options.chromeVisible.value
      if (options.chromeVisible.value && options.isPlaying.value) {
        options.scheduleChromeIdleHide()
      }
    }, 260)
  }

  function onVideoStageTouchCancel() {
    clearTouchLongPressTimer()
    if (touchGestureActive) touchLastHandledAt = Date.now()
    touchGestureActive = false
    if (isTouchBoosting.value) {
      isTouchBoosting.value = false
      options.playbackRate.value = touchRateBeforeBoost
    }
    isTouchScrubbing.value = false
    touchScrubDeltaSec.value = 0
    touchLastTapAt = 0
    touchTapSeekLabel.value = ""
    if (touchSingleTapTimer !== null) {
      clearTimeout(touchSingleTapTimer)
      touchSingleTapTimer = null
    }
    if (touchTapHudTimer !== null) {
      clearTimeout(touchTapHudTimer)
      touchTapHudTimer = null
    }
  }

  function wasRecentlyHandledByTouch(windowMs = 450): boolean {
    return Date.now() - touchLastHandledAt < windowMs
  }

  return {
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
  }
}
