import { stubPlayerResize } from "@/test-utils/player-resize"
import { flushPromises, shallowMount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { createI18n } from "vue-i18n"
import { Slider } from "@/components/ui/slider"
import { emptyNativePlayerState } from "../../electron/native-player-contract"
import { projectPlaybackDiagnostics } from "../../electron/native-playback-diagnostics"
import type { DesktopPlaybackSnapshot } from "../../electron/playback-contract"
import DesktopPlayer from "./DesktopPlayer.vue"

afterEach(() => { delete window.curatedPlayer; vi.useRealTimers(); vi.unstubAllGlobals() })

describe("native player progress", () => {
  function mountPlayer() {
    const snapshot: DesktopPlaybackSnapshot = {
      sessionId: "one", revision: 1, engine: "native", windowOpen: true, fullscreen: false,
      movie: { id: "movie", code: "TEST", title: "测试影片", files: [] },
      queue: [], autoAdvance: false, locale: "zh-CN",
      state: { ...emptyNativePlayerState(), status: "playing", positionSec: 20, durationSec: 100,
        diagnostics: projectPlaybackDiagnostics({ "demuxer-cache-duration": 30 }) },
    }
    let current = snapshot
    let subscriber!: (value: DesktopPlaybackSnapshot) => void
    const command = vi.fn(async () => {})
    const unsubscribe = vi.fn()
    window.curatedPlayer = {
      snapshot: vi.fn(async () => current), command, frameMarkers: vi.fn(async () => []),
      subscribe: callback => { subscriber = callback; return unsubscribe },
      copyDiagnostics: vi.fn(), saveDiagnostics: vi.fn(), capture: vi.fn(), prepareCapture: vi.fn(),
      commitCapture: vi.fn(), discardCapture: vi.fn(), cancelClip: vi.fn(), retryClip: vi.fn(),
      capturePreferences: vi.fn(async () => ({ keyCode: "KeyS", feedbackSoundEnabled: false })),
    }
    const wrapper = shallowMount(DesktopPlayer, {
      global: { stubs: { PlayerControlPanel: false, PlayerGlassHeader: false, PlayerTransportControls: false,
        PlayerProgressHoverIndicator: false,
        Button: { template: "<button><slot /></button>" } },
        plugins: [createI18n({ legacy: false, locale: "zh-CN", messages: {} })] },
    })
    function receive(next: DesktopPlaybackSnapshot) { current = next; subscriber(next) }
    return { wrapper, command, receive, unsubscribe, initial: snapshot }
  }

  it("pins both bars only when the centered mpv image leaves enough room on each side", async () => {
    const resize = stubPlayerResize()
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    const { wrapper, receive, initial } = mountPlayer()
    try {
      await flushPromises()
      resize(wrapper.element, 800, 680)
      resize(wrapper.get("header").element, 800, 80)
      resize(wrapper.get("footer").element, 800, 120)
      const setAspect = (revision: number, aspect: number) => receive({ ...initial, revision,
        state: { ...initial.state, diagnostics: projectPlaybackDiagnostics({ "video-params": { aspect } }) } })
      // 115px above and below is insufficient for the 120px footer.
      setAspect(2, 16 / 9)
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.get("footer").classes()).toContain("opacity-0")
      setAspect(3, 2)
      await vi.advanceTimersByTimeAsync(6000)
      expect(wrapper.get("header").classes()).toContain("opacity-100")
      expect(wrapper.get("footer").classes()).toContain("opacity-100")
    } finally { wrapper.unmount() }
  })

  it("restores hidden controls on black at EOF and allows replay without enabling seek", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    const { wrapper, command, receive, initial } = mountPlayer()
    try {
      await flushPromises()
      await vi.advanceTimersByTimeAsync(5100)
      expect(wrapper.get("footer").classes()).toContain("opacity-0")
      command.mockClear()
      await wrapper.get("main > button").trigger("click")
      receive({ ...initial, revision: 2, state: { ...initial.state, status: "ended", positionSec: 99.96 } })
      await flushPromises()
      await vi.advanceTimersByTimeAsync(5100)
      expect(command).not.toHaveBeenCalled()
      expect(wrapper.classes()).toContain("bg-black")
      expect(wrapper.get("header").classes()).toContain("opacity-100")
      expect(wrapper.get("header").text()).toContain("测试影片")
      expect(wrapper.get("footer").classes()).toContain("opacity-100")
      expect(wrapper.get('p[role="status"]').text()).toBe("影片已播放完毕")
      expect(wrapper.getComponent(Slider).props("modelValue")).toEqual([100])
      expect(wrapper.getComponent(Slider).props("disabled")).toBe(true)
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" }))
      expect(command).not.toHaveBeenCalled()
      const play = wrapper.get('footer [aria-label="重新播放"]')
      expect(play.attributes("disabled")).toBeUndefined()
      await play.trigger("click")
      await flushPromises()
      expect(command).toHaveBeenCalledWith("one", { action: "replay" })
      window.dispatchEvent(new KeyboardEvent("keydown", { key: " ", code: "Space" }))
      await flushPromises()
      expect(command).toHaveBeenCalledTimes(2)
      expect(command).toHaveBeenLastCalledWith("one", { action: "replay" })
      await wrapper.get("main > button").trigger("click")
      await vi.advanceTimersByTimeAsync(250)
      expect(command).toHaveBeenCalledTimes(3)
      expect(command).toHaveBeenLastCalledWith("one", { action: "replay" })
      receive({ ...initial, revision: 3, sessionId: "two", state: { ...initial.state, status: "starting" } })
      await flushPromises()
      expect(wrapper.classes()).toContain("bg-black")
      expect(wrapper.find("[data-player-replay]").exists()).toBe(false)
      receive({ ...initial, revision: 4, sessionId: "two", state: { ...initial.state, status: "paused" } })
      await flushPromises()
      expect(wrapper.classes()).toContain("native-player-surface")
      expect(wrapper.text()).not.toContain("影片已播放完毕")
    } finally { wrapper.unmount() }
  })

  it("tracks engine snapshots, keeps the cache endpoint fixed while scrubbing, and clears it for a new movie", async () => {
    const { wrapper, receive, unsubscribe, initial } = mountPlayer()
    let snapshot = initial
    const buffer = () => wrapper.find('[data-slot="native-player-buffered-ahead"]')
    const style = () => (buffer().element as HTMLElement).style
    try {
      await flushPromises()
      expect(style().left).toBe("20%")
      expect(style().width).toBe("30%")
      const slider = wrapper.findComponent(Slider)
      slider.vm.$emit("update:modelValue", [40])
      await flushPromises()
      expect(style().left).toBe("40%")
      expect(style().width).toBe("10%")
      slider.vm.$emit("update:modelValue", [70])
      await flushPromises()
      expect(buffer().exists()).toBe(false)
      slider.vm.$emit("update:modelValue", undefined)
      snapshot = { ...snapshot, revision: 2, state: { ...snapshot.state, positionSec: 25 } }
      receive(snapshot)
      await flushPromises()
      expect(style().left).toBe("25%")
      expect(style().width).toBe("30%")
      snapshot = { ...snapshot, revision: 3, state: { ...snapshot.state, status: "paused", positionSec: 90 } }
      receive(snapshot)
      await flushPromises()
      expect(style().left).toBe("90%")
      expect(style().width).toBe("10%")
      for (const cached of [0, null, NaN, Infinity, -1]) {
        snapshot = { ...snapshot, revision: snapshot.revision + 1,
          state: { ...snapshot.state, diagnostics: { ...projectPlaybackDiagnostics({}), cacheDurationSec: cached } } }
        receive(snapshot)
        await flushPromises()
        expect(buffer().exists()).toBe(false)
      }
      snapshot = { ...snapshot, revision: snapshot.revision + 1, sessionId: "two", state: emptyNativePlayerState() }
      receive(snapshot)
      await flushPromises()
      expect(buffer().exists()).toBe(false)
    } finally { wrapper.unmount() }
    expect(unsubscribe).toHaveBeenCalledOnce()
  })

  it("shows paired primary hover triangles following the pointer and clamps to the track", async () => {
    const { wrapper } = mountPlayer()
    try {
      await flushPromises()
      const root = wrapper.getComponent(Slider).element.parentElement as HTMLElement
      vi.spyOn(root, "getBoundingClientRect").mockReturnValue({
        left: 100, width: 200, right: 300, top: 0, bottom: 24, height: 24, x: 100, y: 0, toJSON: () => ({}),
      } as DOMRect)
      const indicator = () => wrapper.find("[data-slot='player-progress-hover-indicator']")
      expect(indicator().exists()).toBe(false)

      await wrapper.getComponent(Slider).trigger("mousemove", { clientX: 150 })
      expect(indicator().attributes("style")).toContain("left: 25%")
      expect(indicator().findAll("span")).toHaveLength(2)
      expect(indicator().classes()).toContain("pointer-events-none")

      root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX: 50 }))
      await flushPromises()
      expect(indicator().attributes("style")).toContain("left: 0%")

      root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX: 400 }))
      await flushPromises()
      expect(indicator().attributes("style")).toContain("left: 100%")

      root.dispatchEvent(new MouseEvent("mouseleave", { bubbles: true }))
      await flushPromises()
      expect(indicator().exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it("hides the hover indicator when duration is zero or playback is not active", async () => {
    const { wrapper, receive, initial } = mountPlayer()
    try {
      await flushPromises()
      const root = wrapper.getComponent(Slider).element.parentElement as HTMLElement
      vi.spyOn(root, "getBoundingClientRect").mockReturnValue({
        left: 0, width: 200, right: 200, top: 0, bottom: 24, height: 24, x: 0, y: 0, toJSON: () => ({}),
      } as DOMRect)
      const indicator = () => wrapper.find("[data-slot='player-progress-hover-indicator']")

      receive({ ...initial, revision: 2, state: { ...initial.state, durationSec: 0 } })
      await flushPromises()
      root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX: 100 }))
      await flushPromises()
      expect(indicator().exists()).toBe(false)

      receive({ ...initial, revision: 3, state: { ...initial.state, status: "starting", durationSec: 100 } })
      await flushPromises()
      root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX: 100 }))
      await flushPromises()
      expect(indicator().exists()).toBe(false)

      receive({ ...initial, revision: 4, state: { ...initial.state, status: "ended", durationSec: 100 } })
      await flushPromises()
      root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX: 100 }))
      await flushPromises()
      expect(indicator().exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it("clears the hover indicator on session switch, chrome auto-hide, and window blur", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    const { wrapper, receive, initial } = mountPlayer()
    try {
      await flushPromises()
      const root = wrapper.getComponent(Slider).element.parentElement as HTMLElement
      vi.spyOn(root, "getBoundingClientRect").mockReturnValue({
        left: 0, width: 200, right: 200, top: 0, bottom: 24, height: 24, x: 0, y: 0, toJSON: () => ({}),
      } as DOMRect)
      const indicator = () => wrapper.find("[data-slot='player-progress-hover-indicator']")
      const hover = async (clientX = 100) => {
        root.dispatchEvent(new MouseEvent("mousemove", { bubbles: true, clientX }))
        await flushPromises()
      }

      await hover()
      expect(indicator().exists()).toBe(true)
      receive({ ...initial, revision: 2, sessionId: "two" })
      await flushPromises()
      expect(indicator().exists()).toBe(false)

      await hover()
      expect(indicator().exists()).toBe(true)
      await vi.advanceTimersByTimeAsync(5100)
      await flushPromises()
      expect(wrapper.get("footer").classes()).toContain("opacity-0")
      expect(indicator().exists()).toBe(false)

      await wrapper.get("main").trigger("pointermove")
      await flushPromises()
      expect(indicator().exists()).toBe(false)

      await hover()
      expect(indicator().exists()).toBe(true)
      window.dispatchEvent(new Event("blur"))
      await flushPromises()
      expect(indicator().exists()).toBe(false)
    } finally { wrapper.unmount() }
  })
})
