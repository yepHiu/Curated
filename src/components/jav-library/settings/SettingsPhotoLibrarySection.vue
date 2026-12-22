<script setup lang="ts">
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { HttpClientError } from "@/api/http-client"
import type { PhotoCacheSettings, PhotoViewerSettings } from "@/domain/photo/types"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import { Switch } from "@/components/ui/switch"
import SettingsPhotoCacheSection from "./SettingsPhotoCacheSection.vue"
import SettingsPhotoViewerSection from "./SettingsPhotoViewerSection.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const photoService = usePhotoLibraryService()

const { hasPhotoPaths } = photoService
const autoPhotoLibraryWatch = computed(() => photoService.autoPhotoLibraryWatch.value)
const photoViewer = computed(() => photoService.photoViewer.value)
const photoCache = computed(() => photoService.photoCache.value)

const autoWatchBusy = ref(false)
const viewerBusy = ref(false)
const cacheBusy = ref(false)
const loadError = ref("")
const autoWatchError = ref("")
const viewerError = ref("")
const cacheError = ref("")

function errorMessage(err: unknown): string {
  if (err instanceof HttpClientError && err.apiError?.message) {
    return err.apiError.message
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return t("settings.errSaveTitle")
}

onMounted(() => {
  void photoService.refreshSettings().catch((err) => {
    loadError.value = errorMessage(err)
  })
})

async function changeAutoPhotoLibraryWatch(value: boolean) {
  autoWatchError.value = ""
  try {
    autoWatchBusy.value = true
    await photoService.setAutoPhotoLibraryWatch(value)
  } catch (err) {
    autoWatchError.value = errorMessage(err)
  } finally {
    autoWatchBusy.value = false
  }
}

async function patchViewer(patch: Partial<PhotoViewerSettings>) {
  viewerError.value = ""
  try {
    viewerBusy.value = true
    await photoService.patchPhotoViewer(patch)
  } catch (err) {
    viewerError.value = errorMessage(err)
  } finally {
    viewerBusy.value = false
  }
}

async function patchCache(maxBytes: number) {
  cacheError.value = ""
  const patch: Partial<PhotoCacheSettings> = { maxBytes }
  try {
    cacheBusy.value = true
    await photoService.patchPhotoCache(patch)
  } catch (err) {
    cacheError.value = errorMessage(err)
  } finally {
    cacheBusy.value = false
  }
}

</script>

<template>
  <p v-if="loadError" role="alert" class="text-sm text-destructive">{{ loadError }}</p>
  <details v-if="isServerLocal && hasPhotoPaths" class="glass-card space-y-4 rounded-3xl border border-border px-6 py-4">
    <summary class="cursor-pointer text-sm font-semibold leading-8">
      {{ t('settings.photoPreferences') }} <SettingsScopeBadge class="ml-1" scope="server" />
    </summary>
    <div
      data-photo-auto-watch
      class="flex items-center justify-between gap-3 rounded-2xl border border-border/50 bg-muted/5 p-4"
      :aria-busy="autoWatchBusy"
    >
      <div class="flex min-w-0 flex-col gap-1">
        <SettingsHint :text="t('settings.photoAutoWatchDesc')">
          <p class="text-sm font-semibold text-foreground">
            {{ t("settings.photoAutoWatchTitle") }}
          </p>
        </SettingsHint>
        <p
          v-if="autoWatchBusy"
          class="text-xs text-muted-foreground motion-safe:animate-pulse"
        >
          {{ t("settings.photoAutoWatchSyncing") }}
        </p>
      </div>
      <Switch
        data-photo-auto-watch-switch
        class="motion-safe:transition-colors motion-safe:duration-200"
        :model-value="autoPhotoLibraryWatch"
        :disabled="autoWatchBusy"
        :aria-label="t('settings.photoAutoWatchTitle')"
        @update:model-value="changeAutoPhotoLibraryWatch"
      />
    </div>
    <p v-if="autoWatchError" class="text-sm text-destructive">{{ autoWatchError }}</p>
    <SettingsPhotoViewerSection
      :viewer="photoViewer"
      :saving="viewerBusy"
      :error="viewerError"
      @patch-viewer="patchViewer"
    />
    <SettingsPhotoCacheSection
      :max-bytes="photoCache.maxBytes"
      :saving="cacheBusy"
      :error="cacheError"
      @change-max-bytes="patchCache"
    />
  </details>
</template>
