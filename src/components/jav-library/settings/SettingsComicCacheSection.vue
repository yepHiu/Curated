<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import type { ComicCacheStatusDTO } from "@/api/types"
import SettingsMediaCacheCard from "./SettingsMediaCacheCard.vue"

const GB = 1024 * 1024 * 1024

const props = defineProps<{
  maxBytes: number
  status: ComicCacheStatusDTO | null
  saving: boolean
  cleanupBusy: boolean
  error: string
}>()

const emit = defineEmits<{
  changeMaxBytes: [maxBytes: number]
  cleanup: []
}>()

const { t } = useI18n()

const presets = computed(() => [
  { maxBytes: 1 * GB, label: t("settings.comicCachePreset1gb") },
  { maxBytes: 2 * GB, label: t("settings.comicCachePreset2gb") },
  { maxBytes: 5 * GB, label: t("settings.comicCachePreset5gb") },
  { maxBytes: 10 * GB, label: t("settings.comicCachePreset10gb") },
  { maxBytes: 20 * GB, label: t("settings.comicCachePreset20gb") },
  { maxBytes: -1, label: t("settings.comicCachePresetUnlimited") },
])

const usageText = computed(() =>
  props.status
    ? t("settings.comicCacheUsage", {
        used: props.status.usedBytes,
        entries: props.status.entryCount,
      })
    : t("settings.comicCacheUsageUnknown"),
)
</script>

<template>
  <SettingsMediaCacheCard
    kind="comic"
    :max-bytes="props.maxBytes"
    :presets="presets"
    :saving="props.saving"
    :error="props.error"
    :title="t('settings.comicCacheTitle')"
    :desc="t('settings.comicCacheDesc')"
    :limit-label="t('settings.comicCacheLimit')"
    :limit-desc="t('settings.comicCacheLimitDesc')"
    :syncing-text="t('settings.comicCacheSyncing')"
    show-cleanup
    :usage-text="usageText"
    :cleanup-label="t('settings.comicCacheCleanup')"
    :cleaning-label="t('settings.comicCacheCleaning')"
    :cleanup-busy="props.cleanupBusy"
    @change-max-bytes="emit('changeMaxBytes', $event)"
    @cleanup="emit('cleanup')"
  />
</template>
