import { serialize } from "node:v8"
import { effectScope, nextTick, ref } from "vue"
import { flushPromises } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { emptyNativePlayerState } from "../../electron/native-player-contract"
import type { DesktopPlaybackCommand, DesktopPlaybackSnapshot } from "../../electron/playback-contract"
import { defaultSubtitleDisplay } from "../../electron/subtitle-format"
import { saveSubtitlePreferences } from "@/lib/subtitle-preferences"
import { useNativeSubtitles } from "./use-native-subtitles"

function fixture() {
  const snapshot = ref<DesktopPlaybackSnapshot>({ sessionId: "one", revision: 1, engine: "native", windowOpen: true,
    fullscreen: false, queue: [], autoAdvance: false, locale: "zh-CN", state: emptyNativePlayerState() })
  const bridge = {
    // Like Electron IPC, V8 serialization rejects nested Vue proxies.
    command: vi.fn(async (_session: string, command: DesktopPlaybackCommand) => { serialize(command) }),
    snapshot: vi.fn(async () => snapshot.value),
  }
  const receive = vi.fn((next: DesktopPlaybackSnapshot) => { snapshot.value = next })
  const scope = effectScope()
  const subtitles = scope.run(() => useNativeSubtitles(bridge, snapshot, receive))!
  function available(preferenceScope = "server:file:assets") {
    snapshot.value = { ...snapshot.value, subtitles: { available: ["zh-CN", "ja"], display: { ...defaultSubtitleDisplay }, preferenceScope } }
  }
  return { snapshot, bridge, receive, scope, subtitles, available }
}

describe("native subtitle preference delivery", () => {
  const scopes: ReturnType<typeof effectScope>[] = []
  beforeEach(() => localStorage.clear())
  afterEach(() => { scopes.splice(0).forEach(scope => scope.stop()); localStorage.clear() })
  const setup = () => { const f = fixture(); scopes.push(f.scope); return f }

  it("automatically sends saved settings as cloneable data when the file's assets arrive", async () => {
    const settings = { ...defaultSubtitleDisplay, mode: "bilingual" as const, size: 32, offset: 1.5 }
    saveSubtitlePreferences(settings, "server:file:assets")
    const f = setup()
    f.available()
    await flushPromises()
    expect(() => serialize(f.subtitles.display.value)).toThrow()
    expect(f.bridge.command).toHaveBeenCalledExactlyOnceWith("one", { action: "subtitles", display: settings })
    expect(f.receive).toHaveBeenCalledOnce()
    expect(f.subtitles.error.value).toBeUndefined()
    // Ordinary playback samples must not reload the subtitles.
    f.snapshot.value = { ...f.snapshot.value, revision: 2 }
    await nextTick()
    expect(f.bridge.command).toHaveBeenCalledTimes(1)
  })

  it("sends reactive settings when disabling and re-enabling subtitles", async () => {
    const f = setup()
    f.available()
    await flushPromises()
    f.subtitles.display.value.mode = "off"
    await f.subtitles.update(f.subtitles.display.value)
    f.subtitles.display.value.mode = "ja"
    await f.subtitles.update(f.subtitles.display.value)
    expect(f.bridge.command.mock.calls.map(([, command]) => command.action === "subtitles" && command.display.mode)).toEqual(["zh-CN", "off", "ja"])
    expect(f.receive).toHaveBeenCalledTimes(3)
  })

  it("shows errors that never reach main and clears them after a successful retry", async () => {
    const f = setup()
    f.bridge.command.mockRejectedValueOnce(new Error("An object could not be cloned."))
    f.available()
    await flushPromises()
    expect(f.subtitles.error.value).toBe("SUBTITLE_LOAD_FAILED")
    expect(f.receive).not.toHaveBeenCalled()
    await f.subtitles.update(f.subtitles.display.value)
    expect(f.subtitles.error.value).toBeUndefined()
    expect(f.receive).toHaveBeenCalledOnce()
  })

  it("restores the next file's settings without leaking a delayed failure from the old file", async () => {
    const f = setup()
    let reject!: (error: Error) => void
    f.bridge.command.mockImplementationOnce(() => new Promise<void>((_resolve, fail) => { reject = fail }))
    f.available()
    await nextTick()
    saveSubtitlePreferences({ ...defaultSubtitleDisplay, mode: "ja", offset: -2 }, "server:next:assets")
    f.snapshot.value = { ...f.snapshot.value, sessionId: "two" }
    f.available("server:next:assets")
    await flushPromises()
    reject(new Error("old session failed"))
    await flushPromises()
    expect(f.bridge.command).toHaveBeenLastCalledWith("two", { action: "subtitles", display: { ...defaultSubtitleDisplay, mode: "ja", offset: -2 } })
    expect(f.subtitles.error.value).toBeUndefined()
  })
})
