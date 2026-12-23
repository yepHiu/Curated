import { mount } from "@vue/test-utils"
import { defineComponent, nextTick, ref } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"
import { usePlayerMediaSession } from "./use-player-media-session"

describe("use-player-media-session", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it("syncs metadata, playback state, position, handlers, and cleans up on unmount", async () => {
    const handlers = new Map<string, MediaSessionActionHandler | null>()
    const setPositionState = vi.fn()
    const session = {
      metadata: null as unknown,
      playbackState: "none",
      setActionHandler: vi.fn((action: string, handler: MediaSessionActionHandler | null) => {
        handlers.set(action, handler)
      }),
      setPositionState,
    }
    vi.stubGlobal("MediaMetadata", class FakeMediaMetadata {
      init: MediaMetadataInit
      constructor(init: MediaMetadataInit) {
        this.init = init
      }
    })
    vi.stubGlobal("navigator", { mediaSession: session })

    const onPlay = vi.fn()
    const onPause = vi.fn()
    const onSeekDelta = vi.fn()
    const onSeekTo = vi.fn()
    const onNext = vi.fn()
    const currentTime = ref(12)
    const isPlaying = ref(true)

    const Host = defineComponent({
      setup() {
        usePlayerMediaSession({
          active: ref(true),
          title: ref("DEMO-001"),
          artist: ref("Actor A"),
          album: ref("Studio X"),
          artworkUrl: ref("https://example.test/cover.jpg"),
          isPlaying,
          currentTime,
          duration: ref(120),
          playbackRate: ref(1),
          canNext: ref(true),
          onPlay,
          onPause,
          onSeekDelta,
          onSeekTo,
          onNext,
        })
        return () => null
      },
    })

    const wrapper = mount(Host)
    expect((session.metadata as { init: MediaMetadataInit }).init).toMatchObject({
      title: "DEMO-001",
      artist: "Actor A",
      album: "Studio X",
    })
    expect(session.playbackState).toBe("playing")

    currentTime.value = 25
    await nextTick()
    expect(setPositionState).toHaveBeenCalledWith({ duration: 120, position: 25, playbackRate: 1 })

    handlers.get("seekforward")?.({ action: "seekforward", seekOffset: 15 })
    expect(onSeekDelta).toHaveBeenCalledWith(15)
    handlers.get("seekto")?.({ action: "seekto", seekTime: 44 })
    expect(onSeekTo).toHaveBeenCalledWith(44)
    handlers.get("nexttrack")?.({ action: "nexttrack" })
    expect(onNext).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    expect(handlers.get("play")).toBeNull()
    expect(session.playbackState).toBe("none")
  })
})
