<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue"
import { RouterLink, useRoute } from "vue-router"
import { useI18n } from "vue-i18n"
import { rememberPhotoPosition } from "@/lib/photo-session-position"
import PhotoViewer from "@/components/jav-library/photos/PhotoViewer.vue"
import type { PhotoBook, PhotoViewerSettings } from "@/domain/photo/types"
import { resolveNavigationBackLink } from "@/lib/navigation-intent"
import { usePhotoLibraryService } from "@/services/photo-library-service"

const route = useRoute()
const { t } = useI18n()
const photoService = usePhotoLibraryService()
const backIntent = computed(() => resolveNavigationBackLink(route))

const photoId = computed(() =>
  typeof route.params.id === "string" ? route.params.id : undefined,
)
const pageIndex = computed(() =>
  typeof route.params.pageIndex === "string" ? Number(route.params.pageIndex) : 0,
)

const photo = shallowRef<PhotoBook | undefined>()
const loading = ref(false)
const loadError = ref("")

const initialPageIndex = computed(() => {
  const raw = pageIndex.value
  return Number.isFinite(raw) ? Math.max(0, Math.floor(raw)) : 0
})

/** 把查看器里改过的模式/适配/方向写回全局写真默认设置。 */
function saveViewerPreferences(prefs: PhotoViewerSettings) {
  return photoService.patchPhotoViewer(prefs)
}

function recordPosition(index: number) {
  if (photo.value) rememberPhotoPosition(photo.value, index)
}

watch([photo, initialPageIndex], () => recordPosition(initialPageIndex.value))

watch(
  () => photoId.value,
  async (id, _, onCleanup) => {
    let stale = false
    onCleanup(() => { stale = true })
    photo.value = undefined
    loadError.value = ""
    if (!id) return
    loading.value = true
    try {
      await photoService.refreshSettings()
      const loaded = await photoService.loadPhotoDetail(id)
      if (stale) return
      photo.value = loaded
      if (!photo.value) {
        loadError.value = t("photos.detailNotFound")
      }
    } catch (error) {
      if (stale) return
      loadError.value = error instanceof Error ? error.message : t("photos.detailLoadError")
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
      {{ t("photos.detailLoading") }}
    </div>
    <PhotoViewer
      v-else-if="photo"
      :key="photo.id + '/' + initialPageIndex"
      :photo="photo"
      :viewer-defaults="photoService.photoViewer.value"
      :initial-page-index="initialPageIndex"
      :save-preferences="saveViewerPreferences"
      @turn="recordPosition"
      :back-to="backIntent.to"
      :back-label="t(backIntent.labelKey)"
    />
    <div
      v-else
      class="flex h-full items-center justify-center gap-4 p-6 text-sm text-muted-foreground"
    >
      <RouterLink :to="backIntent.to" class="text-primary underline">{{ t(backIntent.labelKey) }}</RouterLink>
      {{ loadError || t("photos.detailNotFound") }}
    </div>
  </div>
</template>
