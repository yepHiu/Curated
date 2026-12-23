<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Images } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import { useImageSettingsService } from "@/services/image-settings-service"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import type { ImageCacheStatusDTO } from "@/api/types"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import SettingsHint from "./SettingsHint.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const images = useImageSettingsService()
const { hasComicPaths, autoComicLibraryWatch, comicReader, comicCache } = useComicLibraryService()
const { hasPhotoPaths, autoPhotoLibraryWatch, photoViewer } = usePhotoLibraryService()
const visible = computed(() => isServerLocal.value && (hasComicPaths.value || hasPhotoPaths.value))
const busy = ref(false)
const error = ref("")
const cacheError = ref("")
const cache = ref<ImageCacheStatusDTO>()
const cleaning = ref(false)
const cleaned = ref(false)
const GB = 1024 ** 3
const diskLimits = computed(() => {
  const presets = [1, 2, 5, 10, 20].map(n => n * GB)
  const current = comicCache.value.maxBytes
  if (current >= 0 && !presets.includes(current)) presets.push(current)
  return [...presets, -1]
})

function size(bytes: number) {
  const units = ["B", "KB", "MB", "GB", "TB"]
  let index = 0
  while (bytes >= 1024 && index < units.length - 1) {
    bytes /= 1024
    index++
  }
  return Number(bytes.toFixed(1)) + " " + units[index]
}

async function save(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ""
  try {
    await action()
  } catch (err) {
    error.value = err instanceof Error ? err.message : t("settings.errSaveTitle")
  } finally {
    busy.value = false
  }
}

onMounted(() => save(images.refresh))

let request = 0
async function loadCache(cleanup: boolean) {
  const id = ++request
  cleaning.value = cleanup
  cleaned.value = false
  cacheError.value = ""
  try {
    const result = await images.cacheStatus(cleanup)
    if (request === id) {
      cache.value = result
      cleaned.value = cleanup
    }
  } catch (err) {
    if (request === id) cacheError.value = err instanceof Error ? err.message : t("settings.errSaveTitle")
  } finally {
    if (request === id) cleaning.value = false
  }
}
watch(visible, show => { if (show) void loadCache(false) }, { immediate: true })

// Keep differing defaults intact until the user edits that specific field.
function shared<T>(comic: T, photo: T) {
  if (!hasComicPaths.value) return photo
  if (!hasPhotoPaths.value || comic === photo) return comic
  return undefined
}
const autoWatch = computed(() => shared(autoComicLibraryWatch.value, autoPhotoLibraryWatch.value))
const rows = computed(() => {
  const result = [
    { key: "mode", label: t("settings.imageMode"), options: { page: t("settings.comicReaderModePage"), scroll: t("settings.comicReaderModeScroll") } },
    { key: "fit", label: t("settings.imageFit"), options: { contain: t("settings.comicReaderFitContain"), width: t("settings.comicReaderFitWidth") } },
    { key: "direction", label: t("settings.comicReaderDirection"), options: { rtl: t("settings.comicReaderDirectionRtl"), ltr: t("settings.comicReaderDirectionLtr") } },
  ] as const
  return result.map(({ key, label, options }) => {
    const comic = comicReader.value[key]
    const photo = photoViewer.value[key]
    const labels: Record<string, string> = options
    return {
      key, label, options: labels, value: shared(comic, photo),
      description: t("settings.imageSeparate", { comic: labels[comic], photo: labels[photo] }),
    }
  })
})
function setReader(key: string, value: unknown) {
  if (key === "mode" && (value === "page" || value === "scroll")) return save(() => images.setReader({ mode: value }))
  if (key === "fit" && (value === "contain" || value === "width")) return save(() => images.setReader({ fit: value }))
  if (key === "direction" && (value === "ltr" || value === "rtl")) return save(() => images.setReader({ direction: value }))
}
function setWatch(value: boolean) {
  return save(() => images.setAutoWatch(value))
}
function setLimit(value: unknown) {
  const limit = Number(value)
  if (diskLimits.value.includes(limit)) void save(() => images.setDiskLimit(limit))
}
</script>

<template>
  <p v-if="error && !visible" role="alert" class="text-sm text-destructive">{{ error }}</p>
  <Card v-if="visible" data-image-settings class="gap-3" :aria-busy="busy || cleaning">
    <CardHeader class="flex items-center gap-2.5">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary">
        <Images aria-hidden="true" class="size-4" />
      </span>
      <CardTitle class="flex flex-wrap items-center gap-2 text-lg tracking-tight">
        {{ t("settings.imagePreferences") }} <SettingsScopeBadge scope="server" />
      </CardTitle>
    </CardHeader>
    <CardContent class="flex flex-col gap-3 text-sm font-medium">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-3">
        <div class="min-w-0" :class="{ 'flex-1': autoWatch !== undefined }">
          <SettingsHint :text="t('settings.imageWatchHint')">
            <span>{{ t("settings.imageWatch") }}</span>
          </SettingsHint>
          <p v-if="autoWatch === undefined" class="mt-1 text-xs text-muted-foreground">
            {{ t("settings.imageSeparate", { comic: t(autoComicLibraryWatch ? 'settings.imageOn' : 'settings.imageOff'), photo: t(autoPhotoLibraryWatch ? 'settings.imageOn' : 'settings.imageOff') }) }}
          </p>
        </div>
        <Switch v-if="autoWatch !== undefined" data-image-watch class="relative after:absolute after:-inset-x-1.5 after:-inset-y-3.5" :model-value="autoWatch" :disabled="busy"
          :aria-label="t('settings.imageWatch')" @update:model-value="setWatch" />
        <Select v-else :disabled="busy" @update:model-value="value => setWatch(value === 'on')">
          <SelectTrigger data-settings-comfortable-control data-image-watch :aria-label="t('settings.imageWatch')" class="w-full rounded-xl max-sm:min-h-11 sm:w-48 sm:data-[size=default]:h-8">
            <SelectValue :placeholder="t('settings.imagePerType')" />
          </SelectTrigger>
          <SelectContent><SelectItem value="on">{{ t('settings.imageOn') }}</SelectItem><SelectItem value="off">{{ t('settings.imageOff') }}</SelectItem></SelectContent>
        </Select>
      </div>
      <div v-for="row in rows" :key="row.key" class="flex flex-wrap items-center justify-between gap-2">
        <div class="min-w-0">
          {{ row.label }}
          <p v-if="!row.value" class="mt-1 text-xs font-normal text-muted-foreground">{{ row.description }}</p>
        </div>
        <Select :model-value="row.value ?? ''" :disabled="busy" @update:model-value="setReader(row.key, $event)">
          <SelectTrigger data-settings-comfortable-control :data-image-field="row.key" :aria-label="row.label" class="w-full rounded-xl max-sm:min-h-11 sm:w-48 sm:data-[size=default]:h-8">
            <SelectValue :placeholder="t('settings.imagePerType')" />
          </SelectTrigger>
          <SelectContent align="end">
            <SelectItem v-for="(label, value) in row.options" :key="value" :value="value">{{ label }}</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div class="flex flex-col gap-3 border-t border-border/60 pt-3">
        <div v-if="hasComicPaths" class="flex flex-wrap items-center justify-between gap-2">
          <SettingsHint :text="t('settings.imageDiskHint')"><span>{{ t("settings.imageDiskLimit") }}</span></SettingsHint>
          <Select :model-value="String(comicCache.maxBytes)" :disabled="busy || cleaning" @update:model-value="setLimit">
            <SelectTrigger data-settings-comfortable-control data-image-field="limit" :aria-label="t('settings.imageDiskLimit')" class="w-full rounded-xl max-sm:min-h-11 sm:w-48 sm:data-[size=default]:h-8">
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
              <SelectItem v-for="limit in diskLimits" :key="limit" :value="String(limit)">
                {{ limit < 0 ? t('settings.comicCachePresetUnlimited') : size(limit) }}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="min-w-0" role="status">
            <SettingsHint :text="t('settings.imageCacheHint')"><span>{{ t('settings.imageCache') }}</span></SettingsHint>
            <p v-if="cache" class="mt-1 text-xs font-normal text-muted-foreground">
              <span v-if="cleaned">{{ t('settings.imageCleared') }} · </span>
              {{ t('settings.imageUsage', { disk: size(cache.disk.usedBytes), memory: size(cache.memory.usedBytes) }) }}
            </p>
          </div>
          <Button variant="outline" size="sm" class="w-full rounded-xl max-sm:min-h-11 sm:w-48 sm:data-[size=default]:h-8" data-settings-comfortable-control data-image-cleanup
            :disabled="busy || cleaning" @click="loadCache(true)">
            {{ cleaning ? t('settings.comicCacheCleaning') : t('settings.comicCacheCleanup') }}
          </Button>
        </div>
      </div>
      <p v-if="cacheError" role="alert" class="text-sm text-destructive">{{ cacheError }}</p>
      <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
    </CardContent>
  </Card>
</template>
