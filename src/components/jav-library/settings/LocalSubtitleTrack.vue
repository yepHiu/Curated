<script setup lang="ts">
import { ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { plainSubtitleSRT } from "../../../../electron/subtitle-format"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"

const props = defineProps<{ movie: LocalMovie }>()
const emit = defineEmits<{ unavailable: [] }>()
const service = useLocalLibraryService()
const { t } = useI18n()
const tracks = ref<{ url: string, language: string, label: string }[]>([])

// Use a same-origin track even when the API is served from a different port.
watch(() => props.movie, async (movie, _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => {
    controller.abort()
    for (const track of tracks.value) URL.revokeObjectURL(track.url)
    tracks.value = []
  })
  try {
    const { items } = await service.subtitles(movie, controller.signal)
    if (controller.signal.aborted) return
    for (const { format, text, language } of items) {
      let content = text
      if (format === "srt") {
        const cues = plainSubtitleSRT(text)
        if (!cues.trim()) continue
        content = "WEBVTT\n\n" + cues.replace(/^(\d+:\d+:\d+),(\d+ --> \d+:\d+:\d+),(\d+)$/gm, "$1.$2.$3")
      }
      const url = URL.createObjectURL(new Blob([content], { type: "text/vtt" }))
      tracks.value.push({ url, language: language || "und", label: `${language || t("localLibrary.subtitles")} · ${format.toUpperCase()}` })
    }
    if (!tracks.value.length) emit("unavailable")
  } catch {
    if (!controller.signal.aborted) emit("unavailable")
  }
}, { immediate: true })
</script>

<template>
  <track v-for="(track, i) in tracks" :key="track.url" kind="subtitles" :srclang="track.language" :label="track.label" :src="track.url" :default="i === 0" @error="emit('unavailable')" />
</template>
