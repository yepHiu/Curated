import { computed, ref, watch, type Ref } from "vue"
import { readSubtitlePreferences, saveSubtitlePreferences } from "@/lib/subtitle-preferences"
import { validateSubtitleDisplay, type SubtitleDisplay } from "../../electron/subtitle-format"
import type { DesktopPlayerBridge, DesktopPlaybackSnapshot } from "../../electron/playback-contract"

export function useNativeSubtitles(
  bridge: Pick<DesktopPlayerBridge, "command" | "snapshot"> | undefined,
  snapshot: Ref<DesktopPlaybackSnapshot | undefined>,
  receive: (value: DesktopPlaybackSnapshot) => void,
) {
  const display = ref(readSubtitlePreferences())
  const localError = ref<string>()
  const error = computed(() => localError.value ?? snapshot.value?.subtitles?.error)
  let revision = 0

  watch(() => `${snapshot.value?.sessionId ?? ""}:${snapshot.value?.subtitles?.preferenceScope ?? ""}`, () => {
    revision++
    localError.value = undefined
    display.value = readSubtitlePreferences(snapshot.value?.subtitles?.preferenceScope)
    const available = snapshot.value?.subtitles?.available ?? []
    const mode = display.value.mode
    if (snapshot.value?.sessionId && (mode === "off" || mode === "bilingual" && available.includes("zh-CN") && available.includes("ja") || available.includes(mode))) void update(display.value)
  })

  async function update(input: SubtitleDisplay) {
    const sessionId = snapshot.value?.sessionId
    const currentRevision = ++revision
    localError.value = undefined
    try {
      // Vue refs are proxies. Electron cannot clone them across contextBridge/IPC.
      // Validation projects only the supported primitive fields into a plain DTO.
      const settings = validateSubtitleDisplay(input)
      display.value = { ...settings }
      saveSubtitlePreferences(settings, snapshot.value?.subtitles?.preferenceScope)
      if (!bridge || !sessionId) return
      await bridge.command(sessionId, { action: "subtitles", display: settings })
      const next = await bridge.snapshot()
      if (snapshot.value?.sessionId === sessionId) receive(next)
    } catch {
      // Serialization/bridge failures happen before main can publish a subtitle error.
      if (currentRevision === revision && snapshot.value?.sessionId === sessionId) localError.value = "SUBTITLE_LOAD_FAILED"
    }
  }

  return { display, error, update }
}
