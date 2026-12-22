import { afterEach, describe, expect, it, vi } from "vitest"
import {
  buildHlsPlaybackConfig,
  startHlsLoadingAtSessionOrigin,
} from "@/lib/hls-player"

const hlsMock = vi.hoisted(() => {
  class FakeHls {
    static isSupported() {
      return true
    }
  }
  return { FakeHls }
})

vi.mock("hls.js/light", () => ({ default: hlsMock.FakeHls }))

afterEach(() => {
  vi.restoreAllMocks()
  document.querySelectorAll('script[data-curated-hls="true"]').forEach((script) => {
    script.remove()
  })
  delete window.Hls
})

describe("buildHlsPlaybackConfig", () => {
  it("starts event-style HLS sessions from the session timeline origin", () => {
    expect(buildHlsPlaybackConfig()).toMatchObject({
      autoStartLoad: false,
      startPosition: 0,
      startFragPrefetch: true,
      enableWorker: true,
      lowLatencyMode: false,
      maxBufferLength: 60,
      maxMaxBufferLength: 120,
      maxStarvationDelay: 12,
    })
  })

  it("loads HLS session resources with credentials for authenticated media endpoints", () => {
    const config = buildHlsPlaybackConfig()
    const xhr = { withCredentials: false }

    expect(config.xhrSetup).toBeTypeOf("function")
    ;(config.xhrSetup as (xhr: { withCredentials: boolean }) => void)(xhr)

    expect(xhr.withCredentials).toBe(true)
  })
})

describe("startHlsLoadingAtSessionOrigin", () => {
  it("starts fragment loading from the beginning of the generated session timeline", () => {
    const calls: number[] = []

    startHlsLoadingAtSessionOrigin({
      startLoad: (position) => {
        calls.push(position ?? -1)
      },
    })

    expect(calls).toEqual([0])
  })
})

describe("loadHlsLibrary", () => {
  it("loads the bundled hls.js module without injecting a CDN script", async () => {
    vi.resetModules()
    const appendSpy = vi.spyOn(document.head, "appendChild")
    const { loadHlsLibrary } = await import("@/lib/hls-player")

    const Hls = await loadHlsLibrary()

    expect(Hls).toBe(hlsMock.FakeHls)
    expect(window.Hls).toBe(hlsMock.FakeHls)
    expect(appendSpy).not.toHaveBeenCalled()
    expect(document.querySelector('script[src*="cdn.jsdelivr.net"]')).toBeNull()
  })
})

describe("canPlayHlsNatively", () => {
  const makeVideo = (result: CanPlayTypeResult = "maybe") =>
    ({ canPlayType: vi.fn(() => result) }) as unknown as HTMLVideoElement

  function stubNav(userAgent: string, vendor = "Apple Computer, Inc.", maxTouchPoints = 0) {
    vi.stubGlobal("navigator", { userAgent, vendor, maxTouchPoints })
  }

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it("enables native HLS for iOS Safari, CriOS, FxiOS, and desktop-mode iPadOS", async () => {
    const { canPlayHlsNatively } = await import("@/lib/hls-player")
    stubNav("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1", "Apple Computer, Inc.", 5)
    expect(canPlayHlsNatively(makeVideo("probably"))).toBe(true)

    stubNav("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/130.0.0.0 Mobile/15E148 Safari/604.1", "Apple Computer, Inc.", 5)
    expect(canPlayHlsNatively(makeVideo("maybe"))).toBe(true)

    stubNav("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 FxiOS/130.0 Mobile/15E148 Safari/605.1.15", "Apple Computer, Inc.", 5)
    expect(canPlayHlsNatively(makeVideo("maybe"))).toBe(true)

    stubNav("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/18.0 Safari/605.1.15", "Apple Computer, Inc.", 5)
    expect(canPlayHlsNatively(makeVideo("maybe"))).toBe(true)

    expect(canPlayHlsNatively(makeVideo(""))).toBe(false)
  })

  it("allows macOS Safari while rejecting desktop Chrome and Windows browsers", async () => {
    const { canPlayHlsNatively } = await import("@/lib/hls-player")
    stubNav("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/18.0 Safari/605.1.15", "Apple Computer, Inc.", 0)
    expect(canPlayHlsNatively(makeVideo("maybe"))).toBe(true)

    stubNav("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36", "Google Inc.", 0)
    expect(canPlayHlsNatively(makeVideo("maybe"))).toBe(false)

    stubNav("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36", "Google Inc.", 0)
    expect(canPlayHlsNatively(makeVideo("probably"))).toBe(false)
  })
})
