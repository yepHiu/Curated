import { describe, expect, it, vi } from "vitest"
import { createProtectedWebStateBootstrap } from "./protected-web-state-bootstrap"

function makeHarness(enabled = true) {
  const scheduled: Array<() => void> = []
  const hydratePlaybackProgress = vi.fn().mockResolvedValue(undefined)
  const hydratePlayedMovies = vi.fn().mockResolvedValue(undefined)
  const bootstrap = createProtectedWebStateBootstrap({
    enabled,
    hydratePlaybackProgress,
    hydratePlayedMovies,
    schedule: (callback) => scheduled.push(callback),
  })

  return {
    bootstrap,
    hydratePlaybackProgress,
    hydratePlayedMovies,
    scheduled,
  }
}

describe("protected Web state bootstrap", () => {
  it("schedules hydration once on browser idle when enabled", async () => {
    const harness = makeHarness(true)

    harness.bootstrap.start()
    harness.bootstrap.start()

    expect(harness.scheduled).toHaveLength(1)
    harness.scheduled[0]?.()
    await Promise.resolve()

    expect(harness.hydratePlaybackProgress).toHaveBeenCalledTimes(1)
    expect(harness.hydratePlayedMovies).toHaveBeenCalledTimes(1)
  })

  it("does nothing outside Web API mode", () => {
    const harness = makeHarness(false)

    harness.bootstrap.start()

    expect(harness.scheduled).toHaveLength(0)
    expect(harness.hydratePlaybackProgress).not.toHaveBeenCalled()
    expect(harness.hydratePlayedMovies).not.toHaveBeenCalled()
  })
})
