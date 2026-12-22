import { describe, expect, it } from "vitest"
import type { SubtitleCue } from "../../electron/subtitle-format"
import { formatWebVTT } from "./subtitle-vtt"

const zh: SubtitleCue[] = [
  { begin: 1, end: 3.5, text: "你好", maxEnd: 3.5 },
  { begin: 5, end: 7, text: "再见", maxEnd: 7 },
]
const ja: SubtitleCue[] = [
  { begin: 1.05, end: 3.45, text: "こんにちは", maxEnd: 3.45 },
  { begin: 10, end: 12, text: "お元気で", maxEnd: 12 },
]

describe("formatWebVTT", () => {
  it("returns empty string when disabled or empty", () => {
    expect(formatWebVTT(zh, ja, "off")).toBe("")
    expect(formatWebVTT([], [], "zh-CN")).toBe("")
  })

  it("formats zh-CN and ja tracks with offset shifting and clamps negative starts", () => {
    const outZh = formatWebVTT(zh, ja, "zh-CN", -1.5)
    expect(outZh).toContain("WEBVTT\n\n")
    expect(outZh).toContain("00:00:00.000 --> 00:00:02.000\n你好")
    expect(outZh).toContain("00:00:03.500 --> 00:00:05.500\n再见")

    const outJa = formatWebVTT(zh, ja, "ja", 1)
    expect(outJa).toContain("00:00:02.050 --> 00:00:04.450\nこんにちは")
    expect(outJa).toContain("00:00:11.000 --> 00:00:13.000\nお元気で")
  })

  it("merges overlapping bilingual cues and keeps unmatched cues sorted", () => {
    const out = formatWebVTT(zh, ja, "bilingual")
    expect(out).toContain("00:00:01.000 --> 00:00:03.500\n你好\nこんにちは")
    expect(out).toContain("00:00:05.000 --> 00:00:07.000\n再见")
    expect(out).toContain("00:00:10.000 --> 00:00:12.000\nお元気で")
  })
})
