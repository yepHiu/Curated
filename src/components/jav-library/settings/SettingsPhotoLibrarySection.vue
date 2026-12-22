<script setup lang="ts">
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { HttpClientError } from "@/api/http-client"
import type { PhotoCacheSettings, PhotoViewerSettings } from "@/domain/photo/types"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import SettingsPhotoCacheSection from "./SettingsPhotoCacheSection.vue"
import SettingsPhotoViewerSection from "./SettingsPhotoViewerSection.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const photoService = usePhotoLibraryService()

const photoLibraryEnabled = computed(() => photoService.photoLibraryEnabled.value)
const autoPhotoLibraryWatch = computed(() => photoService.autoPhotoLibraryWatch.value)
const photoViewer = computed(() => photoService.photoViewer.value)
const photoCache = computed(() => photoService.photoCache.value)

const enableBusy = ref(false)
const autoWatchBusy = ref(false)
const viewerBusy = ref(false)
const cacheBusy = ref(false)
const enableError = ref("")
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
    enableError.value = errorMessage(err)
  })
})

async function setPhotoLibraryEnabled(value: boolean) {
  if (enableBusy.value) return
  enableError.value = ""
  try {
    enableBusy.value = true
    await photoService.setPhotoLibraryEnabled(value)
  } catch (err) {
    enableError.value = errorMessage(err)
  } finally {
    enableBusy.value = false
  }
}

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
  <div class="flex flex-col gap-4">
    <section
      class="glass-card rounded-3xl border border-border p-6"
      data-photo-enable-section
      :aria-busy="enableBusy"
    >
      <FieldGroup>
        <Field orientation="horizontal" class="items-center justify-between">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <SettingsHint :text="photoLibraryEnabled ? t('settings.photoLibraryEnabledDesc') : t('settings.photoLibraryDisabledDesc')">
              <FieldLabel for="photo-library-enabled" class="text-lg font-semibold">
                {{ t("settings.photoLibraryEnable") }}
              </FieldLabel>
            </SettingsHint>
            <SettingsScopeBadge scope="server" />
            <Badge variant="secondary">Beta</Badge>
          </div>
          <Switch
            v-if="isServerLocal"
            id="photo-library-enabled"
            data-photo-beta-switch
            :model-value="photoLibraryEnabled"
            :disabled="enableBusy"
            :aria-label="t('settings.photoLibraryEnable')"
            @update:model-value="setPhotoLibraryEnabled"
          />
        </Field>
      </FieldGroup>
      <p v-if="enableBusy" class="mt-3 text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ t("settings.photoLibrarySyncing") }}
      </p>
      <p v-if="enableError" role="alert" class="mt-3 text-sm text-destructive">{{ enableError }}</p>
      <template v-if="isServerLocal && photoLibraryEnabled">
        <div
          data-photo-auto-watch
          class="mt-4 flex items-center justify-between gap-3 border-t border-border/50 pt-4"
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
      </template>
    </section>

    <details v-if="photoLibraryEnabled && isServerLocal" class="space-y-4">
      <summary class="cursor-pointer px-2 text-sm font-medium text-muted-foreground">{{ t('settings.photoPreferences') }}</summary>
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
  </div>
</template>
