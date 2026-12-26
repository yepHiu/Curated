<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { PhotoViewerSettings } from "@/domain/photo/types"
import SettingsMediaViewerDefaultsCard from "./SettingsMediaViewerDefaultsCard.vue"

const props = defineProps<{
  viewer: PhotoViewerSettings
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  patchViewer: [patch: Partial<PhotoViewerSettings>]
}>()

const { t } = useI18n()
</script>

<template>
  <SettingsMediaViewerDefaultsCard
    kind="photo"
    :mode="props.viewer.mode"
    :fit="props.viewer.fit"
    :direction="props.viewer.direction"
    :saving="props.saving"
    :error="props.error"
    :title="t('settings.photoViewerTitle')"
    :desc="t('settings.photoViewerDesc')"
    :mode-label="t('settings.photoViewerMode')"
    :mode-page-label="t('settings.photoViewerModePage')"
    :mode-scroll-label="t('settings.photoViewerModeScroll')"
    :fit-label="t('settings.photoViewerFit')"
    :fit-contain-label="t('settings.photoViewerFitContain')"
    :fit-width-label="t('settings.photoViewerFitWidth')"
    :direction-label="t('settings.photoViewerDirection')"
    :direction-ltr-label="t('settings.photoViewerDirectionLtr')"
    :direction-rtl-label="t('settings.photoViewerDirectionRtl')"
    :syncing-text="t('settings.photoViewerSyncing')"
    @patch="emit('patchViewer', $event)"
  />
</template>
