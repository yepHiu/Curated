import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { createPreviewQueue } from "./preview-queue"

let intersect: (entries: { target: Element; isIntersecting: boolean }[]) => void
beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal("IntersectionObserver", class {
    constructor(callback: typeof intersect) { intersect = callback }
    observe() {}
    unobserve() {}
    disconnect() {}
  })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function batch(count: number, iframe = false) {
  const queue = createPreviewQueue()
  const start = vi.fn()
  const tasks = Array.from({ length: count }, () => {
    const element = document.createElement("div")
    return { target: element, isIntersecting: true, ...queue.enqueue({ element, iframe, start }) }
  })
  return { queue, tasks, start }
}

describe("board preview scheduling", () => {
  it("splits work across frames, skips offscreen previews and drains them for coverage", () => {
    const { queue, tasks, start } = batch(70)
    intersect(tasks.slice(0, 40))
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(32)
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(40)
    tasks[45]!.prioritize()
    expect(start).toHaveBeenCalledTimes(41)
    queue.setInspecting(true)
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(70)
    queue.dispose()
  })

  it("bounds background documents and releases slots exactly once on failure or unmount", () => {
    const { queue, tasks, start } = batch(8, true)
    intersect(tasks)
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(2)
    tasks[0]!.finish()
    tasks[0]!.finish()
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(3)
    tasks[7]!.prioritize()
    expect(start).toHaveBeenCalledTimes(4)
    tasks[1]!.finish()
    tasks[2]!.finish()
    queue.dispose()
    vi.advanceTimersToNextFrame()
    expect(start).toHaveBeenCalledTimes(4)
  })
})
