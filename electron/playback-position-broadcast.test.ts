import { afterEach, describe, expect, it, vi } from "vitest"
import { PositionBroadcastCoalescer } from "./playback-position-broadcast"

describe("native position broadcast", () => {
  afterEach(() => { vi.useRealTimers() })

  it("coalesces time-only updates and sends state changes immediately", () => {
    vi.useFakeTimers()
    const emit = vi.fn()
    const gate = new PositionBroadcastCoalescer(emit, 150)
    gate.note(false)
    gate.note(false)
    gate.note(false)
    expect(emit).not.toHaveBeenCalled()
    vi.advanceTimersByTime(149)
    expect(emit).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(emit).toHaveBeenCalledOnce()
    gate.note(true)
    expect(emit).toHaveBeenCalledTimes(2)
    gate.note(false)
    gate.note(true)
    expect(emit).toHaveBeenCalledTimes(3)
    vi.advanceTimersByTime(200)
    expect(emit).toHaveBeenCalledTimes(3)
  })
})
