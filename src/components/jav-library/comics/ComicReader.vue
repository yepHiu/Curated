<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"
import type { RouteLocationRaw } from "vue-router"
import { resolveComicReaderPreferences } from "@/lib/comic-reader-controls"
import BookReaderSurface from "@/components/jav-library/books/BookReaderSurface.vue"
import type { ComicBook, ComicReaderSettings } from "@/domain/comic/types"
import type {
  ComicReadingPreferencesDTO,
  ComicReadingProgressDTO,
  PutComicReadingPreferencesBody,
} from "@/api/types"
const PROGRESS_SAVE_DELAY_MS = 300

const props = withDefaults(
  defineProps<{
    comic: ComicBook
    readerDefaults: ComicReaderSettings
    initialPageIndex?: number
    loadPreferences?: (comicId: string) => Promise<ComicReadingPreferencesDTO | null | undefined>
    savePreferences?: (
      comicId: string,
      prefs: PutComicReadingPreferencesBody,
    ) => Promise<ComicReadingPreferencesDTO | unknown>
    saveProgress?: (
      comicId: string,
      pageIndex: number,
      completed: boolean,
    ) => Promise<ComicReadingProgressDTO | unknown>
    backTo?: RouteLocationRaw | string
    backLabel?: string
  }>(),
  {
    initialPageIndex: 0,
    loadPreferences: undefined,
    savePreferences: undefined,
    saveProgress: undefined,
    backTo: undefined,
    backLabel: "",
  },
)

const preferences = ref(resolveComicReaderPreferences(props.readerDefaults))
let pending: ReturnType<typeof setTimeout> | undefined
let current = props.initialPageIndex
let edited = false

/** 只记录真实翻页，离开前提交尚未发送的末次进度。 */
function flushProgress() {
  if (pending === undefined) return
  clearTimeout(pending)
  pending = undefined
  void props.saveProgress?.(props.comic.id, current, current === props.comic.pageCount - 1)
    .catch(error => console.warn("[ComicReader] could not save progress", error))
}

function scheduleProgress(index: number) {
  if (!props.saveProgress) return
  current = index
  clearTimeout(pending)
  pending = setTimeout(flushProgress, PROGRESS_SAVE_DELAY_MS)
}

function updatePreferences(value: ComicReaderSettings) {
  edited = true
  preferences.value = value
  void props.savePreferences?.(props.comic.id, value)
    .catch(error => console.warn("[ComicReader] could not save preferences", error))
}

onMounted(async () => {
  if (!props.loadPreferences) return
  try {
    const saved = await props.loadPreferences(props.comic.id)
    if (!edited) preferences.value = resolveComicReaderPreferences(props.readerDefaults, saved)
  } catch (error) {
    console.warn("[ComicReader] using default preferences", error)
  }
})
onBeforeUnmount(flushProgress)
</script>

<template>
  <BookReaderSurface :key="comic.id" kind="comics" :book="comic" :initial-page-index="initialPageIndex"
    :preferences="preferences" :back-to="backTo" :back-label="backLabel"
    @preferences="updatePreferences" @turn="scheduleProgress" />
</template>
