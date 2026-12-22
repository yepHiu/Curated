export const MOBILE_DOUBLE_TAP_SEEK_SEC = 10
export const MOBILE_LONG_PRESS_MS = 380
export const MOBILE_LONG_PRESS_RATE = 2

export type DoubleTapZone = "left" | "center" | "right"

export function resolveDoubleTapZone(
  clientX: number,
  rectLeft: number,
  rectWidth: number,
): DoubleTapZone {
  if (!Number.isFinite(rectWidth) || rectWidth <= 0) return "center"
  const ratio = (clientX - rectLeft) / rectWidth
  if (ratio < 0.35) return "left"
  if (ratio > 0.65) return "right"
  return "center"
}

export function computeDragSeekTargetSec(
  startSec: number,
  deltaX: number,
  surfaceWidth: number,
  durationSec: number,
): { targetSec: number; deltaSec: number } {
  const safeStart = Number.isFinite(startSec) ? Math.max(0, startSec) : 0
  const safeDuration = Number.isFinite(durationSec) && durationSec > 0 ? durationSec : 0
  if (safeDuration <= 0 || !Number.isFinite(surfaceWidth) || surfaceWidth <= 0 || !Number.isFinite(deltaX)) {
    return { targetSec: safeStart, deltaSec: 0 }
  }
  const fullWidthSpanSec = Math.min(180, Math.max(45, safeDuration * 0.25))
  const rawDelta = (deltaX / surfaceWidth) * fullWidthSpanSec
  const targetSec = Math.min(safeDuration, Math.max(0, safeStart + rawDelta))
  return {
    targetSec,
    deltaSec: Math.round(targetSec - safeStart),
  }
}
