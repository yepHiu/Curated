<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { ComicReaderSettings } from "@/domain/comic/types"
import SettingsMediaViewerDefaultsCard from "./SettingsMediaViewerDefaultsCard.vue"

const props = defineProps<{
  reader: ComicReaderSettings
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  patchReader: [patch: Partial<ComicReaderSettings>]
}>()

const { t } = useI18n()
</script>

<template>
  <SettingsMediaViewerDefaultsCard
    kind="comic"
    :mode="props.reader.mode"
    :fit="props.reader.fit"
    :direction="props.reader.direction"
    :saving="props.saving"
    :error="props.error"
    :title="t('settings.comicReaderTitle')"
    :desc="t('settings.comicReaderDesc')"
    :mode-label="t('settings.comicReaderMode')"
    :mode-page-label="t('settings.comicReaderModePage')"
    :mode-scroll-label="t('settings.comicReaderModeScroll')"
    :fit-label="t('settings.comicReaderFit')"
    :fit-contain-label="t('settings.comicReaderFitContain')"
    :fit-width-label="t('settings.comicReaderFitWidth')"
    :direction-label="t('settings.comicReaderDirection')"
    :direction-ltr-label="t('settings.comicReaderDirectionLtr')"
    :direction-rtl-label="t('settings.comicReaderDirectionRtl')"
    :syncing-text="t('settings.comicReaderSyncing')"
    @patch="emit('patchReader', $event)"
  />
</template>
