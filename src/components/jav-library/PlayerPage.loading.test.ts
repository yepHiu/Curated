import { stubPlayerResize } from "@/test-utils/player-resize"
import { flushPromises, mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { Movie } from "@/domain/movie/types"

const routeState = vi.hoisted(() => ({
  query: {} as Record<string, unknown>,
  hash: "",
}))

const routerMocks = vi.hoisted(() => ({
  replace: vi.fn(),
}))

const serviceMocks = vi.hoisted(() => ({
  getMoviePlayback: vi.fn(),
  createPlaybackSession: vi.fn(),
  getPlaybackSession: vi.fn(),
  deletePlaybackSession: vi.fn(),
}))
const activePlaybackMocks = vi.hoisted(() => ({
  updateActivePlaybackSession: vi.fn(),
  clearActivePlaybackSession: vi.fn(),
}))

const serviceState = vi.hoisted(() => ({
  playerSettings: {
    value: {
      seekBackwardStepSec: 10,
      seekForwardStepSec: 10,
      nativePlayerPreset: "custom",
      nativePlayerCommand: "",
      nativePlayerEnabled: false,
    },
  },
}))

vi.mock("vue-router", () => ({
  useRoute: () => routeState,
  useRouter: () => routerMocks,
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: { value: "zh-CN" },
    t: (key: string) => key,
  }),
}))

vi.mock("@/i18n", () => ({
  i18n: {
    global: {
      t: (key: string) => key,
    },
  },
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    playerSettings: serviceState.playerSettings,
    movies: { value: [] },
    trashedMovies: { value: [] },
    getMoviePlayback: serviceMocks.getMoviePlayback,
    createPlaybackSession: serviceMocks.createPlaybackSession,
    getPlaybackSession: serviceMocks.getPlaybackSession,
    deletePlaybackSession: serviceMocks.deletePlaybackSession,
  }),
}))

vi.mock("@/composables/use-active-playback-session", () => ({
  updateActivePlaybackSession: activePlaybackMocks.updateActivePlaybackSession,
  clearActivePlaybackSession: activePlaybackMocks.clearActivePlaybackSession,
}))

vi.mock("@/lib/hls-player", () => ({
  buildHlsPlaybackConfig: vi.fn(() => ({})),
  canPlayHlsNatively: vi.fn(() => false),
  loadHlsLibrary: vi.fn(),
  preloadHlsLibrary: vi.fn(),
  prewarmHlsResources: vi.fn(),
  startHlsLoadingAtSessionOrigin: vi.fn(),
}))

vi.mock("@/components/ui/badge", () => ({
  Badge: {
    name: "Badge",
    template: "<span><slot /></span>",
  },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    name: "Button",
    props: ["disabled"],
    template: '<button :disabled="disabled"><slot /></button>',
  },
}))

vi.mock("@/components/ui/slider", () => ({
  Slider: {
    name: "Slider",
    props: ["disabled", "modelValue"],
    template: '<div data-slider :data-disabled="String(disabled)" />',
  },
}))

vi.mock("@/components/jav-library/PlayerPlaybackSettingsMenu.vue", () => ({
  default: {
    name: "PlayerPlaybackSettingsMenu",
    props: ["playbackRate"],
    template: "<div data-playback-settings-menu />",
  },
}))

function movie(overrides: Partial<Movie> = {}): Movie {
  return {
    id: "movie-1",
    title: "Movie title",
    code: "ABC-123",
    studio: "Studio",
    actors: ["Mina"],
    tags: [],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4,
    summary: "Summary",
    isFavorite: false,
    addedAt: "2026-04-30T00:00:00.000Z",
    location: "D:/media/movie-1.mp4",
    resolution: "1080p",
    year: 2026,
    tone: "neutral",
    coverClass: "bg-muted",
    ...overrides,
  }
}

async function mountPlayerPage(props: { movie?: Movie; autoplay?: boolean } = {}) {
  const { default: PlayerPage } = await import("./PlayerPage.vue")
  const wrapper = mount(PlayerPage, {
    props: {
      movie: props.movie ?? movie(),
      autoplay: props.autoplay ?? false,
    },
    global: {
      stubs: {
        Teleport: true,
        Transition: true,
      },
    },
  })
  await nextTick()
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  vi.resetModules()
  vi.stubEnv("VITE_USE_WEB_API", "false")
  vi.spyOn(HTMLMediaElement.prototype, "load").mockImplementation(() => {})
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {})
  routeState.query = {}
  routeState.hash = ""
  routerMocks.replace.mockReset()
  serviceMocks.getMoviePlayback.mockReset()
  serviceMocks.createPlaybackSession.mockReset()
  serviceMocks.getPlaybackSession.mockReset()
  serviceMocks.getPlaybackSession.mockResolvedValue(null)
  serviceMocks.deletePlaybackSession.mockReset()
  activePlaybackMocks.updateActivePlaybackSession.mockReset()
  activePlaybackMocks.clearActivePlaybackSession.mockReset()
  serviceState.playerSettings.value = {
    seekBackwardStepSec: 10,
    seekForwardStepSec: 10,
    nativePlayerPreset: "custom",
    nativePlayerCommand: "",
    nativePlayerEnabled: false,
  }
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

async function mountDirectPlayer() {
  serviceMocks.getMoviePlayback.mockResolvedValueOnce({ movieId: "movie-1", mode: "direct", url: "/movie.mp4", durationSec: 120 })
  const wrapper = await mountPlayerPage()
  await flushPromises()
  return wrapper
}

describe("PlayerPage touch controls", () => {
  afterEach(() => vi.useRealTimers())

  it("toggles controls once per tap despite compatibility mouse events and still responds to a mouse", async () => {
    const wrapper = await mountDirectPlayer()
    try {
      vi.useFakeTimers()
      const video = wrapper.get("video")
      const footer = wrapper.get("[data-player-controls]").element.parentElement!
      const finger = { clientX: 130, clientY: 200 }
      for (const visible of [false, true, false]) {
        await video.trigger("touchstart", { touches: [finger] })
        await video.trigger("touchend", { touches: [], changedTouches: [finger] })
        window.dispatchEvent(new MouseEvent("mousemove"))
        await video.trigger("click")
        await vi.advanceTimersByTimeAsync(300)
        expect(footer.classList.contains("opacity-100")).toBe(visible)
      }
      window.dispatchEvent(new PointerEvent("pointermove", { pointerType: "touch" }))
      await nextTick()
      expect(footer.classList.contains("opacity-100")).toBe(false)
      window.dispatchEvent(new PointerEvent("pointermove", { pointerType: "mouse" }))
      await nextTick()
      expect(footer.classList.contains("opacity-100")).toBe(true)
    } finally { wrapper.unmount() }
  })

  it.each(["second finger", "blur", "touchcancel"])("restores speed and discards a pending seek on %s", async (reason) => {
    const wrapper = await mountDirectPlayer()
    try {
      vi.useFakeTimers()
      const video = wrapper.get("video")
      const finger = { clientX: 100, clientY: 200 }
      const second = { clientX: 200, clientY: 200 }
      async function interrupt() {
        if (reason === "second finger") await video.trigger("touchstart", { touches: [finger, second] })
        else if (reason === "blur") window.dispatchEvent(new Event("blur"))
        else await video.trigger("touchcancel")
        await video.trigger("touchend", { touches: [], changedTouches: [finger] })
        expect(wrapper.find("[data-player-touch-hud]").exists()).toBe(false)
      }
      await video.trigger("touchstart", { touches: [finger] })
      await vi.advanceTimersByTimeAsync(400)
      expect(video.element.playbackRate).toBe(2)
      await interrupt()
      expect(video.element.playbackRate).toBe(1)
      await video.trigger("touchstart", { touches: [finger] })
      await video.trigger("touchmove", { touches: [second] })
      expect(wrapper.find('[data-player-touch-hud="seek"]').exists()).toBe(true)
      await interrupt()
      expect(video.element.currentTime).toBe(0)
    } finally { wrapper.unmount() }
  })
})

describe("PlayerPage glass controls", () => {
  it("falls back after a rejected fullscreen request and follows WebKit entry and exit", async () => {
    const wrapper = await mountDirectPlayer()
    try {
      vi.useFakeTimers()
      const button = wrapper.get('[aria-label="player.ariaFullscreenEnter"]')
      const video = wrapper.get("video")
      const request = vi.fn().mockRejectedValue(new Error("blocked"))
      const enter = vi.fn(), exit = vi.fn()
      Object.assign(wrapper.get("[data-web-player-surface]").element, { requestFullscreen: request })
      Object.assign(video.element, { webkitEnterFullscreen: enter, webkitExitFullscreen: exit })
      await button.trigger("click")
      expect(request).toHaveBeenCalledOnce()
      expect(enter).toHaveBeenCalledOnce()
      await video.trigger("webkitbeginfullscreen")
      expect(button.attributes("aria-pressed")).toBe("true")
      await button.trigger("click")
      expect(exit).toHaveBeenCalledOnce()
      await video.trigger("webkitendfullscreen")
      expect(button.attributes("aria-pressed")).toBe("false")
      await vi.advanceTimersByTimeAsync(2500)
      expect(wrapper.find("[data-player-fullscreen-error]").exists()).toBe(false)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it.each(["unsupported", "rejected", "throws", "silent"])("reports a fullscreen failure when the API is %s", async (failure) => {
    const wrapper = await mountDirectPlayer()
    try {
      vi.useFakeTimers()
      const requestFullscreen = failure === "rejected" ? vi.fn().mockRejectedValue(new Error("blocked")) : undefined
      Object.assign(wrapper.get("[data-web-player-surface]").element, { requestFullscreen })
      if (failure === "silent" || failure === "throws") {
        Object.assign(wrapper.get("video").element, { webkitEnterFullscreen() {
          if (failure === "throws") throw new Error("not ready")
        } })
      }
      await wrapper.get('[aria-label="player.ariaFullscreenEnter"]').trigger("click")
      await vi.advanceTimersByTimeAsync(2100)
      expect(wrapper.get("[data-player-fullscreen-error]").text()).toBe(
        failure === "unsupported" ? "player.fullscreenUnsupported" : "player.fullscreenFailed",
      )
      await vi.advanceTimersByTimeAsync(4500)
      expect(wrapper.find("[data-player-fullscreen-error]").exists()).toBe(false)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it("keeps native rate changes through a temporary boost and accepts a return to 1x", async () => {
    const wrapper = await mountDirectPlayer()
    try {
      vi.useFakeTimers()
      const video = wrapper.get("video")
      const menu = wrapper.getComponent({ name: "PlayerPlaybackSettingsMenu" })
      video.element.playbackRate = 1.5
      await video.trigger("ratechange")
      expect(menu.props("playbackRate")).toBe(1.5)
      const finger = { clientX: 130, clientY: 200 }
      await video.trigger("touchstart", { touches: [finger] })
      await vi.advanceTimersByTimeAsync(400)
      expect(video.element.playbackRate).toBe(2)
      await video.trigger("touchend", { touches: [], changedTouches: [finger] })
      expect(video.element.playbackRate).toBe(1.5)
      menu.vm.$emit("update:playbackRate", 1)
      await nextTick()
      expect(video.element.playbackRate).toBe(1)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it("reserves the measured bars outside a wide video and overlays them when the source becomes tall", async () => {
    const resize = stubPlayerResize()
    const wrapper = await mountDirectPlayer()
    try {
      const surface = wrapper.get("[data-web-player-surface]")
      const video = wrapper.get("video")
      resize(surface.element.parentElement!, 720, 900)
      resize(surface.get("header").element, 720, 80)
      resize(surface.get("[data-player-controls]").element.parentElement!, 720, 120)
      Object.defineProperties(video.element, {
        videoWidth: { value: 1920, configurable: true },
        videoHeight: { value: 1080, configurable: true },
      })
      await video.trigger("resize")
      expect(surface.attributes("style")).toContain("--player-bars: 200px")
      expect(surface.get("header").element.parentElement?.style.paddingTop).toBe("80px")
      expect(surface.get("header").element.parentElement?.style.paddingBottom).toBe("120px")
      Object.defineProperty(video.element, "videoWidth", { value: 720 })
      await video.trigger("resize")
      expect(surface.attributes("style")).not.toContain("--player-bars")
      expect(surface.get("header").element.parentElement?.style.paddingTop).toBe("")
    } finally { wrapper.unmount() }
  })

  it("fits the embedded frame to video changes and keeps the same video across fullscreen transitions", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({ movieId: "movie-1", mode: "direct", url: "/movie.mp4", durationSec: 120 })
    const wrapper = await mountPlayerPage()
    const original = Object.getOwnPropertyDescriptor(document, "fullscreenElement")
    try {
      await flushPromises()
      const surface = wrapper.get("[data-web-player-surface]")
      const video = wrapper.get("video")
      expect(surface.get("[data-player-heading-title]").text()).toBe("Movie title")
      expect(surface.get("[data-player-controls]").classes()).toContain("glass-media")
      expect(surface.get("[data-player-controls]").find(".glass-media").exists()).toBe(false)
      Object.defineProperties(video.element, {
        videoWidth: { value: 1920, configurable: true },
        videoHeight: { value: 1080, configurable: true },
      })
      await video.trigger("resize")
      expect(surface.attributes("style")).toContain(`--video-aspect: ${16 / 9}`)
      expect(surface.classes()).toContain("player-embedded")
      Object.defineProperty(document, "fullscreenElement", { configurable: true, value: surface.element })
      document.dispatchEvent(new Event("fullscreenchange"))
      await nextTick()
      expect(surface.classes()).not.toContain("player-embedded")
      expect(surface.classes()).not.toContain("rounded-3xl")
      Object.defineProperty(video.element, "videoWidth", { value: 1440 })
      await video.trigger("resize")
      Object.defineProperty(document, "fullscreenElement", { configurable: true, value: null })
      document.dispatchEvent(new Event("fullscreenchange"))
      await nextTick()
      expect(surface.classes()).toContain("player-embedded")
      expect(surface.attributes("style")).toContain(`--video-aspect: ${4 / 3}`)
      expect(wrapper.get("video").element).toBe(video.element)
    } finally {
      if (original) Object.defineProperty(document, "fullscreenElement", original)
      else Reflect.deleteProperty(document, "fullscreenElement")
      wrapper.unmount()
    }
  })
})

describe("PlayerPage loading states", () => {
  it("opens the shared info panel, copies Web diagnostics and closes with Escape", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({ movieId: "movie-1", mode: "direct", url: "/movie.mp4", durationSec: 120, canDirectPlay: true })
    const writeText = vi.fn().mockResolvedValue(undefined)
    const previous = Object.getOwnPropertyDescriptor(navigator, "clipboard")
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } })
    const wrapper = await mountPlayerPage()
    try {
      await flushPromises()
      await wrapper.get("[data-web-info-trigger]").trigger("click")
      const panel = wrapper.get("[data-web-playback-info]")
      expect(panel.findAll("section")).toHaveLength(4)
      expect(panel.text()).toContain("播放信息")
      await panel.get('button[aria-label="复制信息"]').trigger("click")
      await flushPromises()
      expect(writeText).toHaveBeenCalledWith(expect.stringContaining("媒体传输: Direct"))
      expect(panel.get('[role="status"]').text()).toBe("播放信息已复制")
      await panel.trigger("keydown", { key: "Escape" })
      expect(wrapper.find("[data-web-playback-info]").exists()).toBe(false)
    } finally {
      wrapper.unmount()
      if (previous) Object.defineProperty(navigator, "clipboard", previous)
      else Reflect.deleteProperty(navigator, "clipboard")
    }
  })

  // 确认真实 PlayerPage 使用 descriptor 的 AMF 档位，四秒连续缓冲即可自动播放。
  it("autoplays AMF as soon as four seconds are downloaded", async () => {
    const { loadHlsLibrary } = await import("@/lib/hls-player")
    class FakeHls {
      /** 提供 MSE 支持，确保测试走 HLS 分支。 */
      static isSupported() { return true }
      /** 媒体数据由 video 的 buffered 桩提供。 */
      loadSource() {}
      /** 保持同一 video，事件由测试派发。 */
      attachMedia() {}
      /** 模拟会话释放。 */
      destroy() {}
    }
    vi.mocked(loadHlsLibrary).mockResolvedValue(FakeHls)
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1", mode: "hls", sessionId: "amf", url: "/amf.m3u8",
      durationSec: 120, transcodeProfile: "h264_amf", sessionKind: "transcode-hls", canDirectPlay: false,
    })
    const play = vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue()
    const wrapper = await mountPlayerPage({ autoplay: true })
    try {
      await flushPromises()
      const video = wrapper.get("video").element
      Object.defineProperty(video, "readyState", { configurable: true, value: HTMLMediaElement.HAVE_CURRENT_DATA })
      Object.defineProperty(video, "buffered", { configurable: true, value: {
        length: 1,
        // 四秒下载区间覆盖会话原点，尚未达到旧的八秒门槛。
        start: () => 0,
        // 提供足够的新硬编起播余量。
        end: () => 4,
      } })
      await wrapper.get("video").trigger("loadeddata")
      await flushPromises()
      expect(play).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })

  // P 自动重复不能反复开关原生小窗；一次真实按键仍能请求进入。
  it("ignores repeated P and exposes PiP request busy state", async () => {
    const request = vi.fn(() => {
      // 保持请求未决，验证重复按键及按钮状态。
      return new Promise<PictureInPictureWindow>(() => { /* 模拟浏览器等待。 */ })
    })
    const support = Object.getOwnPropertyDescriptor(document, "pictureInPictureEnabled")
    const original = Object.getOwnPropertyDescriptor(HTMLVideoElement.prototype, "requestPictureInPicture")
    Object.defineProperty(document, "pictureInPictureEnabled", { configurable: true, value: true })
    Object.defineProperty(HTMLVideoElement.prototype, "requestPictureInPicture", { configurable: true, value: request })
    serviceMocks.getMoviePlayback.mockResolvedValue({ movieId: "movie-1", mode: "direct", url: "/video.mp4", fileName: "video.mp4" })
    const wrapper = await mountPlayerPage()
    try {
      await flushPromises()
      const video = wrapper.get("video").element
      Object.defineProperty(video, "readyState", { configurable: true, value: 1 })
      Object.defineProperty(video, "videoWidth", { configurable: true, value: 1920 })
      await wrapper.get("video").trigger("loadedmetadata")
      window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyP", repeat: true }))
      expect(request).not.toHaveBeenCalled()
      window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyP" }))
      await nextTick()
      expect(request).toHaveBeenCalledTimes(1)
      const button = wrapper.get('button[aria-label="player.ariaPipEnter"]')
      expect(button.attributes("disabled")).toBeDefined()
      expect(button.attributes("aria-busy")).toBe("true")
    } finally {
      wrapper.unmount()
      if (support) Object.defineProperty(document, "pictureInPictureEnabled", support)
      else Reflect.deleteProperty(document, "pictureInPictureEnabled")
      if (original) Object.defineProperty(HTMLVideoElement.prototype, "requestPictureInPicture", original)
      else Reflect.deleteProperty(HTMLVideoElement.prototype, "requestPictureInPicture")
    }
  })

  it("reconnects fatal HLS network errors instead of changing to an unsupported direct source", async () => {
    const { loadHlsLibrary } = await import("@/lib/hls-player")
    const startLoad = vi.fn()
    const listeners = new Map<string, (event: string, data: unknown) => void>()
    class FakeHls {
      static Events = { ERROR: "error" }
      static isSupported() { return true }
      startLoad = startLoad
      loadSource() {}
      attachMedia() {}
      destroy() {}
      on(event: string, callback: (event: string, data: unknown) => void) { listeners.set(event, callback) }
      off(event: string) { listeners.delete(event) }
    }
    vi.mocked(loadHlsLibrary).mockResolvedValue(FakeHls)
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({ movieId: "movie-1", mode: "hls", sessionId: "original", url: "/original.m3u8", fileName: "movie.mkv", canDirectPlay: false })
    const wrapper = await mountPlayerPage()
    await flushPromises()
    listeners.get("error")?.("error", { fatal: true, type: "networkError" })
    await flushPromises()
    expect(startLoad).toHaveBeenCalledWith(0)
    expect(serviceMocks.createPlaybackSession).not.toHaveBeenCalled()
    expect(serviceMocks.deletePlaybackSession).not.toHaveBeenCalled()
    expect(wrapper.get("video").attributes("src") ?? "").not.toContain("/stream")
    wrapper.unmount()
  })

  it("keeps the old session until replacement data arrives and rolls back on decode failure", async () => {
    const { loadHlsLibrary } = await import("@/lib/hls-player")
    const sources: string[] = []
    class FakeHls {
      static isSupported() { return true }
      loadSource(src: string) { sources.push(src) }
      attachMedia() {}
      destroy() {}
    }
    vi.mocked(loadHlsLibrary).mockResolvedValue(FakeHls)
    const original = { movieId: "movie-1", mode: "hls", sessionId: "original", url: "/original.m3u8", durationSec: 120, startPositionSec: 0, resumePositionSec: 0, canDirectPlay: false }
    serviceMocks.getMoviePlayback.mockResolvedValueOnce(original)
    serviceMocks.createPlaybackSession.mockResolvedValueOnce({ ...original, sessionId: "replacement", url: "/replacement.m3u8", startPositionSec: 10, resumePositionSec: 10 })
    const wrapper = await mountPlayerPage()
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "ArrowRight", bubbles: true }))
    await flushPromises()
    expect(sources.at(-1)).toContain("/replacement.m3u8")
    expect(serviceMocks.deletePlaybackSession).not.toHaveBeenCalledWith("original")
    await wrapper.get("video").trigger("error")
    await flushPromises()
    expect(sources.at(-1)).toContain("/original.m3u8")
    expect(serviceMocks.deletePlaybackSession).toHaveBeenCalledWith("replacement")
    expect(serviceMocks.deletePlaybackSession).not.toHaveBeenCalledWith("original")
    wrapper.unmount()
  })

  it("cancels superseded seeks and releases late sessions without replacing the latest target", async () => {
    const { loadHlsLibrary } = await import("@/lib/hls-player")
    const sources: string[] = []
    class FakeHls {
      static isSupported() { return true }
      loadSource(src: string) { sources.push(src) }
      attachMedia() {}
      destroy() {}
    }
    vi.mocked(loadHlsLibrary).mockResolvedValue(FakeHls)
    const original = { movieId: "movie-1", mode: "hls", sessionId: "original", url: "/original.m3u8", durationSec: 120, startPositionSec: 0, resumePositionSec: 0, canDirectPlay: false }
    serviceMocks.getMoviePlayback.mockResolvedValueOnce(original)
    let finishFirst!: (value: object) => void
    serviceMocks.createPlaybackSession.mockReturnValueOnce(new Promise((resolve) => { finishFirst = resolve }))
    serviceMocks.createPlaybackSession.mockResolvedValueOnce({ ...original, sessionId: "latest", url: "/latest.m3u8", startPositionSec: 20, resumePositionSec: 20 })
    const wrapper = await mountPlayerPage()
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "ArrowRight", bubbles: true }))
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "ArrowRight", bubbles: true }))
    await flushPromises()
    expect(serviceMocks.createPlaybackSession.mock.calls[0]?.[3].aborted).toBe(true)
    finishFirst({ ...original, sessionId: "stale", url: "/stale.m3u8", startPositionSec: 10, resumePositionSec: 10 })
    await flushPromises()
    expect(sources.at(-1)).toContain("/latest.m3u8")
    expect(serviceMocks.deletePlaybackSession).toHaveBeenCalledWith("stale")
    expect(serviceMocks.deletePlaybackSession).not.toHaveBeenCalledWith("original")
    await wrapper.get("video").trigger("loadeddata")
    expect(serviceMocks.deletePlaybackSession).toHaveBeenCalledWith("original")
    wrapper.unmount()
  })

  it("cancels startup and releases a late descriptor without reseeking after unmount", async () => {
    let finish!: (value: object) => void
    serviceMocks.getMoviePlayback.mockReturnValueOnce(new Promise((resolve) => { finish = resolve }))
    routeState.query = { t: "1200" }
    const wrapper = await mountPlayerPage()
    const options = serviceMocks.getMoviePlayback.mock.calls[0]?.[1]
    expect(options.startPositionSec).toBe(1200)
    wrapper.unmount()
    expect(options.signal.aborted).toBe(true)
    finish({ movieId: "movie-1", mode: "hls", sessionId: "late", startPositionSec: 600, durationSec: 7200 })
    await flushPromises()
    expect(serviceMocks.deletePlaybackSession).toHaveBeenCalledWith("late")
    expect(serviceMocks.createPlaybackSession).not.toHaveBeenCalled()
  })

  it("shows the preparing overlay while the playback descriptor is loading", async () => {
    serviceMocks.getMoviePlayback.mockReturnValueOnce(new Promise(() => {}))
    const wrapper = await mountPlayerPage()

    try {
      expect(serviceMocks.getMoviePlayback).toHaveBeenCalledWith("movie-1", expect.objectContaining({ signal: expect.any(AbortSignal) }))
      expect(wrapper.text()).toContain("common.loading")
      expect(wrapper.text()).toContain("player.preparingPlayback")
    } finally {
      wrapper.unmount()
    }
  })

  it("shows the mock no-stream hint when no playback descriptor is available", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce(undefined)
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()
      expect(wrapper.text()).toContain("player.noOnlineSrc")
      expect(wrapper.text()).toContain("player.mockNoPlay")
      expect(wrapper.text()).not.toContain("player.preparingPlayback")
    } finally {
      wrapper.unmount()
    }
  })

  it("shows a visible playback error when descriptor loading fails", async () => {
    serviceMocks.getMoviePlayback.mockRejectedValueOnce(new Error("offline"))
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()
      expect(wrapper.text()).toContain("player.errGeneric")
      expect(wrapper.text()).toContain("player.noOnlineSrc")
    } finally {
      wrapper.unmount()
    }
  })

  it("uses the Web API no-stream hint in Web mode", async () => {
    vi.stubEnv("VITE_USE_WEB_API", "true")
    serviceMocks.getMoviePlayback.mockResolvedValueOnce(undefined)
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()
      expect(wrapper.text()).toContain("player.noOnlineSrc")
      expect(wrapper.text()).toContain("player.errNoSrc")
    } finally {
      wrapper.unmount()
    }
  })

  it("publishes active playback state and clears it after playback ends", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "direct",
      url: "/api/library/movies/movie-1/stream",
      durationSec: 120,
      canDirectPlay: true,
    })
    routeState.query = { back: "browse", browse: "library", autoplay: "1" }
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()

      expect(activePlaybackMocks.updateActivePlaybackSession).toHaveBeenCalledWith(
        expect.objectContaining({
          movieId: "movie-1",
          title: "Movie title",
          positionSec: 0,
          durationSec: 120,
          status: "paused",
          routeQuery: routeState.query,
        }),
      )

      const video = wrapper.get("video").element as HTMLVideoElement
      Object.defineProperty(video, "duration", {
        configurable: true,
        value: 120,
      })
      video.currentTime = 42

      await wrapper.get("video").trigger("loadedmetadata")
      await wrapper.get("video").trigger("timeupdate")

      expect(activePlaybackMocks.updateActivePlaybackSession).toHaveBeenCalledWith(
        expect.objectContaining({
          movieId: "movie-1",
          title: "Movie title",
          positionSec: 42,
          durationSec: 120,
          status: "paused",
          routeQuery: routeState.query,
        }),
      )

      await wrapper.get("video").trigger("ended")

      expect(activePlaybackMocks.clearActivePlaybackSession).toHaveBeenCalledWith("movie-1")
    } finally {
      wrapper.unmount()
    }
  })

  it("restarts an HLS session at the beginning when the descriptor is already near the end", async () => {
    // 验证 restarts an HLS session at the beginning when the descriptor is already near the end。
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "hls",
      url: "/api/playback/sessions/old/hls/index.m3u8",
      sessionId: "old-session",
      startPositionSec: 118,
      resumePositionSec: 119,
      durationSec: 120,
      canDirectPlay: false,
    })
    serviceMocks.createPlaybackSession.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "hls",
      url: "/api/playback/sessions/new/hls/index.m3u8",
      sessionId: "new-session",
      startPositionSec: 0,
      resumePositionSec: 0,
      durationSec: 120,
      canDirectPlay: false,
    })
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()
      expect(serviceMocks.createPlaybackSession).toHaveBeenCalledWith("movie-1", "hls", 0, expect.any(AbortSignal), undefined)
      expect(serviceMocks.deletePlaybackSession).toHaveBeenCalledWith("old-session")
    } finally {
      wrapper.unmount()
    }
  })

  it("loads video media with credentials for authenticated backend playback streams", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "direct",
      url: "http://127.0.0.1:8080/api/library/movies/movie-1/stream",
      durationSec: 120,
      canDirectPlay: true,
    })
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()

      expect(wrapper.get("video").attributes("crossorigin")).toBe("use-credentials")
    } finally {
      wrapper.unmount()
    }
  })

  it("steps to the previous and next frame with D and F outside form controls", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "direct",
      url: "/api/library/movies/movie-1/stream",
      durationSec: 120,
      canDirectPlay: true,
    })
    const wrapper = await mountPlayerPage()

    try {
      await flushPromises()
      await nextTick()

      const video = wrapper.get("video").element as HTMLVideoElement
      video.currentTime = 10
      await wrapper.get("video").trigger("timeupdate")
      Object.defineProperty(video, "paused", {
        configurable: true,
        value: false,
      })
      const pauseSpy = vi.mocked(HTMLMediaElement.prototype.pause)
      pauseSpy.mockClear()

      const previousFrame = new KeyboardEvent("keydown", {
        bubbles: true,
        cancelable: true,
        code: "KeyD",
        key: "d",
      })
      window.dispatchEvent(previousFrame)
      expect(previousFrame.defaultPrevented).toBe(true)
      expect(pauseSpy).toHaveBeenCalledTimes(1)
      expect(video.currentTime).toBeCloseTo(10 - 1 / 30)

      const nextFrame = new KeyboardEvent("keydown", {
        bubbles: true,
        cancelable: true,
        code: "KeyF",
        key: "f",
      })
      window.dispatchEvent(nextFrame)
      expect(nextFrame.defaultPrevented).toBe(true)
      expect(video.currentTime).toBeCloseTo(10)

      const input = document.createElement("input")
      document.body.appendChild(input)
      input.dispatchEvent(new KeyboardEvent("keydown", {
        bubbles: true,
        cancelable: true,
        code: "KeyD",
        key: "d",
      }))
      expect(video.currentTime).toBeCloseTo(10)
      input.remove()
    } finally {
      wrapper.unmount()
    }
  })

  it("tears down the video media pipeline when the player unmounts", async () => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({
      movieId: "movie-1",
      mode: "direct",
      url: "/api/library/movies/movie-1/stream",
      durationSec: 120,
      canDirectPlay: true,
    })
    const pauseSpy = vi.mocked(HTMLMediaElement.prototype.pause)
    const removeAttributeSpy = vi.spyOn(HTMLMediaElement.prototype, "removeAttribute")
    const loadSpy = vi.mocked(HTMLMediaElement.prototype.load)
    const wrapper = await mountPlayerPage()

    await flushPromises()
    await nextTick()
    expect(wrapper.find("video").exists()).toBe(true)

    pauseSpy.mockClear()
    removeAttributeSpy.mockClear()
    loadSpy.mockClear()

    wrapper.unmount()

    expect(pauseSpy).toHaveBeenCalledTimes(1)
    expect(removeAttributeSpy).toHaveBeenCalledWith("src")
    expect(loadSpy).toHaveBeenCalledTimes(1)
  })
  it.each([[24, 0.5], [30, 2], [60, 1]])("steps a %ifps source at %sx and retains its cadence after pausing", async (fps, rate) => {
    serviceMocks.getMoviePlayback.mockResolvedValueOnce({ movieId: "movie-1", mode: "direct", url: "/api/library/movies/movie-1/stream", durationSec: 120, canDirectPlay: true })
    const wrapper = await mountPlayerPage()
    try {
      await flushPromises()
      const video = wrapper.get("video").element as HTMLVideoElement
      let callback!: VideoFrameRequestCallback
      video.requestVideoFrameCallback = vi.fn(cb => { callback = cb; return 1 })
      video.cancelVideoFrameCallback = vi.fn()
      Object.defineProperty(video, "paused", { configurable: true, value: false })
      await wrapper.get("video").trigger("loadedmetadata")
      video.playbackRate = rate
      const frame = (count: number, mediaTime: number, wallTime: number) => callback(wallTime, {
        mediaTime, presentedFrames: count, presentationTime: wallTime, expectedDisplayTime: wallTime,
        width: 1920, height: 1080, processingDuration: 0,
      })
      for (let index = 0; index <= 60; index++) frame(index + 1, index / fps, 1000 + index * 1000 / (fps * rate))
      video.currentTime = 10
      await wrapper.get("video").trigger("timeupdate")
      window.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, code: "KeyF", key: "f" }))
      expect(video.currentTime).toBeCloseTo(10 + 1 / fps, 5)
      Object.defineProperty(video, "paused", { configurable: true, value: true })
      await wrapper.get("video").trigger("pause")
      // Seek frames delivered after long pauses must not replace source cadence.
      for (let index = 0; index < 4; index++) {
        frame(62 + index, video.currentTime, 20000 + index * 1000)
        window.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, code: "KeyF", key: "f" }))
      }
      expect(video.currentTime).toBeCloseTo(10 + 5 / fps, 5)
      window.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, code: "KeyD", key: "d" }))
      expect(video.currentTime).toBeCloseTo(10 + 4 / fps, 5)
    } finally { wrapper.unmount() }
  })
})
