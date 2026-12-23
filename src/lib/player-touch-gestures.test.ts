import { describe, expect, it } from "vitest"
import { computeDragSeekTargetSec, resolveDoubleTapZone } from "./player-touch-gestures"

describe("player-touch-gestures", () => {
  it("classifies double-tap zones into left, center, and right bands", () => {
    expect(resolveDoubleTapZone(50, 0, 300)).toBe("left")
    expect(resolveDoubleTapZone(150, 0, 300)).toBe("center")
    expect(resolveDoubleTapZone(250, 0, 300)).toBe("right")
    expect(resolveDoubleTapZone(100, 0, 0)).toBe("center")
  })

  it("maps horizontal drag distance to bounded seek targets", () => {
    const mid = computeDragSeekTargetSec(120, 100, 400, 600)
    expect(mid.targetSec).toBeCloseTo(157.5, 1)
    expect(mid.deltaSec).toBe(38)

    const clampedStart = computeDragSeekTargetSec(10, -400, 400, 600)
    expect(clampedStart.targetSec).toBe(0)
    expect(clampedStart.deltaSec).toBe(-10)

    const clampedEnd = computeDragSeekTargetSec(580, 400, 400, 600)
    expect(clampedEnd.targetSec).toBe(600)
    expect(clampedEnd.deltaSec).toBe(20)

    const zeroDur = computeDragSeekTargetSec(42, 100, 400, 0)
    expect(zeroDur).toEqual({ targetSec: 42, deltaSec: 0 })
  })
})
