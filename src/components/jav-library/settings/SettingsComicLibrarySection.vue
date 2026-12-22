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
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import SettingsComicCacheSection from "./SettingsComicCacheSection.vue"
import SettingsComicReaderSection from "./SettingsComicReaderSection.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const comicService = useComicLibraryService()

const comicLibraryEnabled = computed(() => comicService.comicLibraryEnabled.value)
const autoComicLibraryWatch = computed(() => comicService.autoComicLibraryWatch.value)
const comicReader = computed(() => comicService.comicReader.value)
const comicCache = computed(() => comicService.comicCache.value)

const enableBusy = ref(false)
const autoWatchBusy = ref(false)
const readerBusy = ref(false)
const cacheBusy = ref(false)
const cacheCleanupBusy = ref(false)
const enableError = ref("")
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
    enableError.value = errorMessage(err)
  })
})

async function setComicLibraryEnabled(value: boolean) {
  if (enableBusy.value) return
  enableError.value = ""
  try {
    enableBusy.value = true
    await comicService.setComicLibraryEnabled(value)
  } catch (err) {
    enableError.value = errorMessage(err)
  } finally {
    enableBusy.value = false
  }
}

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
  <div class="flex flex-col gap-4">
    <section
      class="glass-card rounded-3xl border border-border p-6"
      data-comic-enable-section
      :aria-busy="enableBusy"
    >
      <FieldGroup>
        <Field orientation="horizontal" class="items-center justify-between">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <SettingsHint :text="comicLibraryEnabled ? t('settings.comicLibraryEnabledDesc') : t('settings.comicLibraryDisabledDesc')">
              <FieldLabel for="comic-library-enabled" class="text-lg font-semibold">
                {{ t("settings.comicLibraryEnable") }}
              </FieldLabel>
            </SettingsHint>
            <SettingsScopeBadge scope="server" />
            <Badge variant="secondary">Beta</Badge>
          </div>
          <Switch
            v-if="isServerLocal"
            id="comic-library-enabled"
            data-comic-beta-switch
            :model-value="comicLibraryEnabled"
            :disabled="enableBusy"
            :aria-label="t('settings.comicLibraryEnable')"
            @update:model-value="setComicLibraryEnabled"
          />
        </Field>
      </FieldGroup>
      <p v-if="enableBusy" class="mt-3 text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ t("settings.comicLibrarySyncing") }}
      </p>
      <p v-if="enableError" role="alert" class="mt-3 text-sm text-destructive">{{ enableError }}</p>
      <template v-if="isServerLocal && comicLibraryEnabled">
        <div
          data-comic-auto-watch
          class="mt-4 flex items-center justify-between gap-3 border-t border-border/50 pt-4"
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
      </template>
    </section>

    <details v-if="comicLibraryEnabled && isServerLocal" class="space-y-4">
      <summary class="cursor-pointer px-2 text-sm font-medium text-muted-foreground">{{ t('settings.comicPreferences') }}</summary>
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
  </div>
</template>
