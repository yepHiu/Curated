/** Left-edge width reserved for iOS Safari / Android OS back swipe gestures. */
export const EDGE_BACK_GUARD_PX = 28

export type SwipeDirection = "left" | "right" | "up" | "down"

export interface SwipeResolveParams {
  startX: number
  startY: number
  endX: number
  endY: number
  elapsedMs?: number
  minDistance?: number
  maxOffAxisRatio?: number
  velocityThreshold?: number
}

export interface TouchPointLike {
  clientX: number
  clientY: number
}

export function isInEdgeBackZone(clientX: number, guardPx = EDGE_BACK_GUARD_PX): boolean {
  return clientX <= guardPx
}

export function resolveSwipeDirection({
  startX,
  startY,
  endX,
  endY,
  elapsedMs = 0,
  minDistance = 42,
  maxOffAxisRatio = 0.75,
  velocityThreshold = 0.35,
}: SwipeResolveParams): SwipeDirection | null {
  const dx = endX - startX
  const dy = endY - startY
  const absX = Math.abs(dx)
  const absY = Math.abs(dy)
  const isHorizontal = absX >= absY
  const primary = isHorizontal ? absX : absY
  const offAxis = isHorizontal ? absY : absX

  if (primary === 0 || offAxis > primary * maxOffAxisRatio) {
    return null
  }

  const meetsDistance = primary >= minDistance
  const meetsVelocity = primary >= 24 && elapsedMs > 0 && primary / elapsedMs >= velocityThreshold
  if (!meetsDistance && !meetsVelocity) {
    return null
  }

  if (isHorizontal) {
    return dx < 0 ? "left" : "right"
  }
  return dy < 0 ? "up" : "down"
}

export function clampZoomScale(scale: number, min = 1, max = 4): number {
  if (!Number.isFinite(scale)) return min
  return Math.min(max, Math.max(min, scale))
}

export function clampPanOffset(offset: number, scale: number, viewportSize: number): number {
  if (!Number.isFinite(offset) || !Number.isFinite(scale) || scale <= 1 || viewportSize <= 0) {
    return 0
  }
  const limit = Math.max(0, ((scale - 1) * viewportSize) / 2)
  return Math.min(limit, Math.max(-limit, offset))
}

export function getTouchDistance(a: TouchPointLike, b: TouchPointLike): number {
  return Math.hypot(b.clientX - a.clientX, b.clientY - a.clientY)
}
