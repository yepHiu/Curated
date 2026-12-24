import { describe, expect, it, vi } from "vitest"
import { nextTick, ref } from "vue"
import {
  formatImmersiveSeekFeedbackLabel,
  formatImmersiveVolumeFeedbackLabel,
  usePlayerImmersiveChrome,
} from "@/lib/player-immersive-chrome"

describe("player immersive chrome", () => {
  it("formats compact seek feedback labels", () => {
    expect(formatImmersiveSeekFeedbackLabel(10)).toBe("+10s")
    expect(formatImmersiveSeekFeedbackLabel(-7)).toBe("-7s")
    expect(formatImmersiveSeekFeedbackLabel(0)).toBe("+0s")
  })

  it("formats compact volume feedback labels", () => {
    expect(formatImmersiveVolumeFeedbackLabel(55)).toBe("55%")
    expect(formatImmersiveVolumeFeedbackLabel(100.4)).toBe("100%")
    expect(formatImmersiveVolumeFeedbackLabel(-8)).toBe("0%")
    expect(formatImmersiveVolumeFeedbackLabel(140)).toBe("100%")
  })

  it("only hides overlays after three uninterrupted seconds, including after a layout change", async () => {
    vi.useFakeTimers()
    const outside = ref(false)
    const chrome = usePlayerImmersiveChrome({ hasPlayback: ref(true), isPlaying: ref(true), outside })
    try {
      vi.advanceTimersByTime(2500)
      chrome.onPageMouseMove()
      vi.advanceTimersByTime(2999)
      expect(chrome.chromeVisible.value).toBe(true)
      vi.advanceTimersByTime(1)
      expect(chrome.chromeVisible.value).toBe(false)
      outside.value = true
      await nextTick()
      expect(chrome.chromeVisible.value).toBe(true)
      chrome.onPageMouseMove()
      vi.advanceTimersByTime(10000)
      expect(chrome.chromeVisible.value).toBe(true)
      outside.value = false
      await nextTick()
      vi.advanceTimersByTime(2999)
      expect(chrome.chromeVisible.value).toBe(true)
      vi.advanceTimersByTime(1)
      expect(chrome.chromeVisible.value).toBe(false)
    } finally {
      chrome.dispose()
      vi.useRealTimers()
    }
  })

  it("keeps chrome hidden while showing transient seek feedback", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.showSeekFeedback(-10)
    expect(immersiveChrome.chromeVisible.value).toBe(false)
    expect(immersiveChrome.feedback.value).toMatchObject({
      kind: "seek",
      label: "-10s",
      direction: "backward",
    })

    vi.advanceTimersByTime(649)
    expect(immersiveChrome.feedback.value?.label).toBe("-10s")

    vi.advanceTimersByTime(1)
    expect(immersiveChrome.feedback.value).toBeNull()
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.dispose()
    vi.useRealTimers()
  })

  it("shows curated feedback with its own visual kind while chrome stays hidden", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.showCuratedFeedback("Curated +1")
    expect(immersiveChrome.chromeVisible.value).toBe(false)
    expect(immersiveChrome.feedback.value?.kind).toBe("curated")
    expect(immersiveChrome.feedback.value?.label).toBe("Curated +1")

    vi.advanceTimersByTime(650)
    expect(immersiveChrome.feedback.value).toBeNull()

    immersiveChrome.dispose()
    vi.useRealTimers()
  })

  it("keeps chrome hidden while showing transient playback feedback", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.showPlaybackFeedback("pause", "Paused")
    expect(immersiveChrome.chromeVisible.value).toBe(false)
    expect(immersiveChrome.feedback.value).toMatchObject({
      kind: "playback",
      label: "Paused",
      action: "pause",
    })

    vi.advanceTimersByTime(650)
    expect(immersiveChrome.feedback.value).toBeNull()
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.dispose()
    vi.useRealTimers()
  })

  it("keeps chrome hidden while showing transient volume feedback", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.showVolumeFeedback(42)
    expect(immersiveChrome.chromeVisible.value).toBe(false)
    expect(immersiveChrome.feedback.value).toMatchObject({
      kind: "volume",
      label: "42%",
      volumePercent: 42,
    })

    vi.advanceTimersByTime(650)
    expect(immersiveChrome.feedback.value).toBeNull()
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.dispose()
    vi.useRealTimers()
  })

  it("reveals chrome again only when the mouse moves", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.showSeekFeedback(10)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.onPageMouseMove()
    expect(immersiveChrome.chromeVisible.value).toBe(true)

    immersiveChrome.dispose()
    vi.useRealTimers()
  })

  it("does not re-show chrome just because playback pauses", () => {
    vi.useFakeTimers()

    const hasPlayback = ref(true)
    const isPlaying = ref(true)
    const immersiveChrome = usePlayerImmersiveChrome({
      hasPlayback,
      isPlaying,
      hideDelayMs: 5000,
      feedbackDurationMs: 650,
    })

    immersiveChrome.onPageMouseMove()
    vi.advanceTimersByTime(5000)
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    isPlaying.value = false
    expect(immersiveChrome.chromeVisible.value).toBe(false)

    immersiveChrome.dispose()
    vi.useRealTimers()
  })
})
