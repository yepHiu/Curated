import type { SubtitleCue, SubtitleDisplayMode } from "../../electron/subtitle-format"

function vttStamp(sec: number): string {
  const ms = Math.max(0, Math.round(sec * 1000))
  const hh = String(Math.floor(ms / 3600000)).padStart(2, "0")
  const mm = String(Math.floor(ms / 60000) % 60).padStart(2, "0")
  const ss = String(Math.floor(ms / 1000) % 60).padStart(2, "0")
  const mmm = String(ms % 1000).padStart(3, "0")
  return `${hh}:${mm}:${ss}.${mmm}`
}

interface NormalizedCue {
  begin: number
  end: number
  text: string
}

function shiftCues(cues: readonly SubtitleCue[], offsetSec: number): NormalizedCue[] {
  const out: NormalizedCue[] = []
  for (const cue of cues) {
    const begin = Math.max(0, cue.begin + offsetSec)
    const end = cue.end + offsetSec
    const text = cue.text.trim()
    if (Number.isFinite(begin) && Number.isFinite(end) && end > begin && text) {
      out.push({ begin, end, text })
    }
  }
  return out
}

function mergeBilingualCues(zh: readonly NormalizedCue[], ja: readonly NormalizedCue[]): NormalizedCue[] {
  if (!zh.length) return [...ja]
  if (!ja.length) return [...zh]

  const matchedJa = new Set<number>()
  const merged: NormalizedCue[] = []
  for (const z of zh) {
    let bestIdx = -1
    let bestOverlap = 0
    for (let i = 0; i < ja.length; i++) {
      if (matchedJa.has(i)) continue
      const j = ja[i]!
      const overlap = Math.min(z.end, j.end) - Math.max(z.begin, j.begin)
      if (overlap > bestOverlap) {
        bestOverlap = overlap
        bestIdx = i
      }
    }
    if (bestIdx >= 0 && bestOverlap > 0.05) {
      matchedJa.add(bestIdx)
      const j = ja[bestIdx]!
      merged.push({
        begin: Math.min(z.begin, j.begin),
        end: Math.max(z.end, j.end),
        text: `${z.text}\n${j.text}`,
      })
    } else {
      merged.push(z)
    }
  }
  for (let i = 0; i < ja.length; i++) {
    if (!matchedJa.has(i)) merged.push(ja[i]!)
  }
  merged.sort((a, b) => a.begin - b.begin || a.end - b.end)
  return merged
}

export function formatWebVTT(
  zh: readonly SubtitleCue[],
  ja: readonly SubtitleCue[],
  mode: SubtitleDisplayMode,
  offsetSec = 0,
): string {
  if (mode === "off") return ""
  const shift = Number.isFinite(offsetSec) ? offsetSec : 0
  let cues: NormalizedCue[] = []
  if (mode === "zh-CN") {
    cues = shiftCues(zh, shift)
  } else if (mode === "ja") {
    cues = shiftCues(ja, shift)
  } else {
    cues = mergeBilingualCues(shiftCues(zh, shift), shiftCues(ja, shift))
  }
  if (cues.length === 0) return ""
  const body = cues.map((cue) => `${vttStamp(cue.begin)} --> ${vttStamp(cue.end)}\n${cue.text}`).join("\n\n")
  return `WEBVTT\n\n${body}\n`
}
