import { flushPromises, shallowMount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { createI18n } from "vue-i18n"
import { Slider } from "@/components/ui/slider"
import { emptyNativePlayerState } from "../../electron/native-player-contract"
import { projectPlaybackDiagnostics } from "../../electron/native-playback-diagnostics"
import type { DesktopPlaybackSnapshot } from "../../electron/playback-contract"
import DesktopPlayer from "./DesktopPlayer.vue"

afterEach(() => { delete window.curatedPlayer })

describe("native player buffered progress", () => {
  it("tracks engine snapshots, keeps the cache endpoint fixed while scrubbing, and clears it for a new movie", async () => {
    let snapshot: DesktopPlaybackSnapshot = {
      sessionId: "one", revision: 1, engine: "native", windowOpen: true, fullscreen: false,
      queue: [], autoAdvance: false, locale: "zh-CN",
      state: { ...emptyNativePlayerState(), status: "playing", positionSec: 20, durationSec: 100,
        diagnostics: projectPlaybackDiagnostics({ "demuxer-cache-duration": 30 }) },
    }
    let receive!: (value: DesktopPlaybackSnapshot) => void
    const unsubscribe = vi.fn()
    window.curatedPlayer = {
      snapshot: vi.fn(async () => snapshot), command: vi.fn(async () => {}), frameMarkers: vi.fn(async () => []),
      subscribe: callback => { receive = callback; return unsubscribe },
      copyDiagnostics: vi.fn(), saveDiagnostics: vi.fn(), capture: vi.fn(), prepareCapture: vi.fn(),
      commitCapture: vi.fn(), discardCapture: vi.fn(), cancelClip: vi.fn(), retryClip: vi.fn(),
      capturePreferences: vi.fn(async () => ({ keyCode: "KeyS", feedbackSoundEnabled: false })),
    }
    const wrapper = shallowMount(DesktopPlayer, {
      global: { stubs: { PlayerControlPanel: false }, plugins: [createI18n({ legacy: false, locale: "zh-CN", messages: {} })] },
    })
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
})
