import { describe, expect, it } from "vitest"
import {
  clampPanOffset,
  clampZoomScale,
  EDGE_BACK_GUARD_PX,
  getTouchDistance,
  isInEdgeBackZone,
  resolveSwipeDirection,
} from "./touch-gestures"

describe("touch-gestures", () => {
  it("reserves the left edge for OS back navigation", () => {
    expect(isInEdgeBackZone(0)).toBe(true)
    expect(isInEdgeBackZone(EDGE_BACK_GUARD_PX)).toBe(true)
    expect(isInEdgeBackZone(EDGE_BACK_GUARD_PX + 1)).toBe(false)
    expect(isInEdgeBackZone(10, 16)).toBe(true)
    expect(isInEdgeBackZone(17, 16)).toBe(false)
  })

  it("resolves all four swipe directions and rejects short or diagonal drags", () => {
    expect(resolveSwipeDirection({ startX: 120, startY: 100, endX: 60, endY: 105 })).toBe("left")
    expect(resolveSwipeDirection({ startX: 60, startY: 100, endX: 120, endY: 108 })).toBe("right")
    expect(resolveSwipeDirection({ startX: 100, startY: 160, endX: 104, endY: 100 })).toBe("up")
    expect(resolveSwipeDirection({ startX: 100, startY: 80, endX: 106, endY: 150 })).toBe("down")
    // Too short without flick velocity
    expect(resolveSwipeDirection({ startX: 100, startY: 100, endX: 128, endY: 100, elapsedMs: 500 })).toBeNull()
    // Diagonal drag
    expect(resolveSwipeDirection({ startX: 100, startY: 100, endX: 160, endY: 155 })).toBeNull()
    // Quick flick satisfies velocity threshold
    expect(resolveSwipeDirection({ startX: 100, startY: 100, endX: 130, endY: 100, elapsedMs: 60 })).toBe("right")
  })

  it("clamps zoom scale, pan offsets, and computes touch distance", () => {
    expect(clampZoomScale(0.5)).toBe(1)
    expect(clampZoomScale(2.5)).toBe(2.5)
    expect(clampZoomScale(9)).toBe(4)
    expect(clampZoomScale(Number.NaN)).toBe(1)

    expect(clampPanOffset(80, 1, 400)).toBe(0)
    expect(clampPanOffset(300, 2, 400)).toBe(200)
    expect(clampPanOffset(-350, 2, 400)).toBe(-200)
    expect(clampPanOffset(50, 2, 400)).toBe(50)

    expect(getTouchDistance({ clientX: 0, clientY: 0 }, { clientX: 30, clientY: 40 })).toBe(50)
  })
})
