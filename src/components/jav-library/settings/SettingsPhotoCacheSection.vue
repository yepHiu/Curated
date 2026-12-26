<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import SettingsMediaCacheCard from "./SettingsMediaCacheCard.vue"

const GB = 1024 * 1024 * 1024

const props = defineProps<{
  maxBytes: number
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  changeMaxBytes: [maxBytes: number]
}>()

const { t } = useI18n()

const presets = computed(() => [
  { maxBytes: 1 * GB, label: t("settings.photoCachePreset1gb") },
  { maxBytes: 2 * GB, label: t("settings.photoCachePreset2gb") },
  { maxBytes: 5 * GB, label: t("settings.photoCachePreset5gb") },
  { maxBytes: 10 * GB, label: t("settings.photoCachePreset10gb") },
  { maxBytes: 20 * GB, label: t("settings.photoCachePreset20gb") },
  { maxBytes: -1, label: t("settings.photoCachePresetUnlimited") },
])
</script>

<template>
  <SettingsMediaCacheCard
    kind="photo"
    :max-bytes="props.maxBytes"
    :presets="presets"
    :saving="props.saving"
    :error="props.error"
    :title="t('settings.photoCacheTitle')"
    :desc="t('settings.photoCacheDesc')"
    :limit-label="t('settings.photoCacheLimit')"
    :limit-desc="t('settings.photoCacheLimitDesc')"
    :syncing-text="t('settings.photoCacheSyncing')"
    @change-max-bytes="emit('changeMaxBytes', $event)"
  />
</template>
