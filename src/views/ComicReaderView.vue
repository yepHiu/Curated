<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink, useRoute } from "vue-router"
import ComicReader from "@/components/jav-library/comics/ComicReader.vue"
import type { ComicBook } from "@/domain/comic/types"
import { clampComicPageIndex } from "@/lib/comic-reader-controls"
import { resolveNavigationBackLink } from "@/lib/navigation-intent"
import { useComicLibraryService } from "@/services/comic-library-service"

const { t } = useI18n()
const route = useRoute()
const comicService = useComicLibraryService()
const backIntent = computed(() => resolveNavigationBackLink(route))

const comicId = computed(() =>
  typeof route.params.id === "string" ? route.params.id : undefined,
)
const initialPageIndex = computed(() => {
  const raw = typeof route.params.pageIndex === "string" ? Number(route.params.pageIndex) : 0
  return Number.isFinite(raw) ? Math.max(0, Math.floor(raw)) : 0
})
const comic = shallowRef<ComicBook | undefined>()
const loading = ref(false)
const loadError = ref("")

watch(
  () => comicId.value,
  /** 路由漫画变化时加载详情；离开时丢弃过期结果。 */
  async (id, _, onCleanup) => {
    let stale = false
    onCleanup(() => { stale = true })
    comic.value = undefined
    loadError.value = ""
    if (!id) return
    loading.value = true
    try {
      const loaded = await comicService.loadComicDetail(id)
      if (stale) return
      comic.value = loaded
      if (!comic.value) {
        loadError.value = t("comics.detailNotFound")
      }
    } catch (error) {
      if (stale) return
      loadError.value = error instanceof Error ? error.message : t("comics.detailLoadError")
    } finally {
      if (!stale) loading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="h-full min-h-0 min-w-0">
    <div
      v-if="loading"
      class="flex h-full items-center justify-center text-sm text-muted-foreground"
    >
      {{ t("comics.detailLoading") }}
    </div>
    <ComicReader
      v-else-if="comic"
      :key="comic.id + '/' + initialPageIndex"
      :comic="comic"
      :reader-defaults="comicService.comicReader.value"
      :initial-page-index="clampComicPageIndex(initialPageIndex, comic.pageCount)"
      :load-preferences="id => comicService.getComicPreferences(id)"
      :save-preferences="(id, prefs) => comicService.saveComicPreferences(id, prefs)"
      :save-progress="(id, index, completed) => comicService.saveComicProgress(id, index, completed)"
      :back-to="backIntent.to"
      :back-label="t(backIntent.labelKey)"
    />
    <div
      v-else
      class="flex h-full items-center justify-center gap-4 p-6 text-sm text-muted-foreground"
    >
      <RouterLink :to="backIntent.to" class="text-primary underline">{{ t(backIntent.labelKey) }}</RouterLink>
      {{ loadError || t("comics.detailNotFound") }}
    </div>
  </div>
</template>
