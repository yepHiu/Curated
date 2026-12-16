<script setup lang="ts">
import { ref } from "vue"
import type { RouteLocationRaw } from "vue-router"
import type { PhotoBook, PhotoViewerSettings } from "@/domain/photo/types"
import BookReaderSurface from "@/components/jav-library/books/BookReaderSurface.vue"

const props = withDefaults(
  defineProps<{
    photo: PhotoBook
    viewerDefaults: PhotoViewerSettings
    initialPageIndex?: number
    savePreferences?: (prefs: PhotoViewerSettings) => Promise<unknown>
    backTo?: RouteLocationRaw | string
    backLabel?: string
  }>(),
  {
    initialPageIndex: 0,
    savePreferences: undefined,
    backTo: undefined,
    backLabel: "",
  },
)

const emit = defineEmits<{ turn: [index: number] }>()
/** 规范化查看器模式、适配和方向，忽略未知值。 */
function normalizeViewerSettings(settings: PhotoViewerSettings): PhotoViewerSettings {
  return {
    mode: settings.mode === "scroll" ? "scroll" : "page",
    fit: settings.fit === "width" ? "width" : "contain",
    direction: settings.direction === "rtl" ? "rtl" : "ltr",
  }
}

const preferences = ref(normalizeViewerSettings(props.viewerDefaults))

function updatePreferences(value: PhotoViewerSettings) {
  preferences.value = value
  void props.savePreferences?.(value)
    .catch(error => console.warn("[PhotoViewer] could not save preferences", error))
}
</script>

<template>
  <BookReaderSurface :key="photo.id" kind="photos" :book="photo" :initial-page-index="initialPageIndex"
    :preferences="preferences" :back-to="backTo" :back-label="backLabel"
    @preferences="updatePreferences" @turn="emit('turn', $event)" />
</template>
