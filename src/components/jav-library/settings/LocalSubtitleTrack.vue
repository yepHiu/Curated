<script setup lang="ts">
import { ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { plainSubtitleSRT } from "../../../../electron/subtitle-format"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"

const props = defineProps<{ movie: LocalMovie }>()
const emit = defineEmits<{ unavailable: [] }>()
const service = useLocalLibraryService()
const { t } = useI18n()
const url = ref("")

// Use a same-origin track even when the API is served from a different port.
watch(() => props.movie, async (movie, _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => {
    controller.abort()
    if (url.value) URL.revokeObjectURL(url.value)
    url.value = ""
  })
  try {
    const { format, text } = await service.subtitle(movie, controller.signal)
    if (controller.signal.aborted) return
    let content = text
    if (format === "srt") {
      const cues = plainSubtitleSRT(text)
      if (!cues.trim()) return emit("unavailable")
      content = "WEBVTT\n\n" + cues.replace(/^(\d+:\d+:\d+),(\d+ --> \d+:\d+:\d+),(\d+)$/gm, "$1.$2.$3")
    }
    url.value = URL.createObjectURL(new Blob([content], { type: "text/vtt" }))
  } catch {
    if (!controller.signal.aborted) emit("unavailable")
  }
}, { immediate: true })
</script>

<template>
  <track v-if="url" kind="subtitles" srclang="und" :label="t('localLibrary.subtitles')" :src="url" default @error="emit('unavailable')" />
</template>
