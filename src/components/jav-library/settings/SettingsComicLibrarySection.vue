<script setup lang="ts">
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { HttpClientError } from "@/api/http-client"
import type { ComicCacheStatusDTO } from "@/api/types"
import type {
  ComicCacheSettings,
  ComicReaderSettings,
} from "@/domain/comic/types"
import { useComicLibraryService } from "@/services/comic-library-service"
import { Switch } from "@/components/ui/switch"
import SettingsComicCacheSection from "./SettingsComicCacheSection.vue"
import SettingsComicReaderSection from "./SettingsComicReaderSection.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const comicService = useComicLibraryService()

const { hasComicPaths } = comicService
const autoComicLibraryWatch = computed(() => comicService.autoComicLibraryWatch.value)
const comicReader = computed(() => comicService.comicReader.value)
const comicCache = computed(() => comicService.comicCache.value)

const autoWatchBusy = ref(false)
const readerBusy = ref(false)
const cacheBusy = ref(false)
const cacheCleanupBusy = ref(false)
const loadError = ref("")
const autoWatchError = ref("")
const readerError = ref("")
const cacheError = ref("")
const comicCacheStatus = ref<ComicCacheStatusDTO | null>(null)

function errorMessage(err: unknown, fallbackKey = "settings.errSaveTitle"): string {
  if (err instanceof HttpClientError && err.apiError?.message) {
    return err.apiError.message
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return t(fallbackKey)
}

onMounted(() => {
  void comicService.refreshSettings().catch((err) => {
    loadError.value = errorMessage(err)
  })
})

async function changeAutoComicLibraryWatch(value: boolean) {
  autoWatchError.value = ""
  try {
    autoWatchBusy.value = true
    await comicService.setAutoComicLibraryWatch(value)
  } catch (err) {
    autoWatchError.value = errorMessage(err)
  } finally {
    autoWatchBusy.value = false
  }
}

async function patchReader(patch: Partial<ComicReaderSettings>) {
  readerError.value = ""
  try {
    readerBusy.value = true
    await comicService.patchComicReader(patch)
  } catch (err) {
    readerError.value = errorMessage(err)
  } finally {
    readerBusy.value = false
  }
}

async function patchCache(maxBytes: number) {
  cacheError.value = ""
  const patch: Partial<ComicCacheSettings> = { maxBytes }
  try {
    cacheBusy.value = true
    await comicService.patchComicCache(patch)
  } catch (err) {
    cacheError.value = errorMessage(err)
  } finally {
    cacheBusy.value = false
  }
}

async function cleanupCache() {
  cacheError.value = ""
  try {
    cacheCleanupBusy.value = true
    comicCacheStatus.value = await comicService.cleanupComicCache()
  } catch (err) {
    cacheError.value = errorMessage(err)
  } finally {
    cacheCleanupBusy.value = false
  }
}
</script>

<template>
  <p v-if="loadError" role="alert" class="text-sm text-destructive">{{ loadError }}</p>
  <details v-if="isServerLocal && hasComicPaths" class="glass-card space-y-4 rounded-3xl border border-border px-6 py-4">
    <summary class="cursor-pointer text-sm font-semibold leading-8">
      {{ t('settings.comicPreferences') }} <SettingsScopeBadge class="ml-1" scope="server" />
    </summary>
    <div
      data-comic-auto-watch
      class="flex items-center justify-between gap-3 rounded-2xl border border-border/50 bg-muted/5 p-4"
      :aria-busy="autoWatchBusy"
    >
      <div class="flex min-w-0 flex-col gap-1">
        <SettingsHint :text="t('settings.comicAutoWatchDesc')">
          <p class="text-sm font-semibold text-foreground">
            {{ t("settings.comicAutoWatchTitle") }}
          </p>
        </SettingsHint>
        <p
          v-if="autoWatchBusy"
          class="text-xs text-muted-foreground motion-safe:animate-pulse"
        >
          {{ t("settings.comicAutoWatchSyncing") }}
        </p>
      </div>
      <Switch
        data-comic-auto-watch-switch
        class="motion-safe:transition-colors motion-safe:duration-200"
        :model-value="autoComicLibraryWatch"
        :disabled="autoWatchBusy"
        :aria-label="t('settings.comicAutoWatchTitle')"
        @update:model-value="changeAutoComicLibraryWatch"
      />
    </div>
    <p v-if="autoWatchError" class="text-sm text-destructive">{{ autoWatchError }}</p>
    <SettingsComicReaderSection
      :reader="comicReader"
      :saving="readerBusy"
      :error="readerError"
      @patch-reader="patchReader"
    />
    <SettingsComicCacheSection
      :max-bytes="comicCache.maxBytes"
      :status="comicCacheStatus"
      :saving="cacheBusy"
      :cleanup-busy="cacheCleanupBusy"
      :error="cacheError"
      @change-max-bytes="patchCache"
      @cleanup="cleanupCache"
    />
  </details>
</template>
