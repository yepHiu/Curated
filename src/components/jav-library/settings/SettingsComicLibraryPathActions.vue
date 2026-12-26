<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { ComicLibrarySetting } from "@/domain/comic/types"
import SettingsMediaLibraryPathActions from "@/components/jav-library/settings/SettingsMediaLibraryPathActions.vue"

const props = defineProps<{
  path: ComicLibrarySetting
  scanBusy?: boolean
  isDefault?: boolean
  defaultImportPathSaving?: boolean
}>()

const emit = defineEmits<{
  edit: [path: ComicLibrarySetting]
  scan: [path: ComicLibrarySetting]
  remove: [id: string]
  setDefault: [id: string]
}>()

const { t } = useI18n()
</script>

<template>
  <SettingsMediaLibraryPathActions
    kind="comic"
    :path="props.path"
    :scan-busy="props.scanBusy"
    :is-default="props.isDefault"
    :default-import-path-saving="props.defaultImportPathSaving"
    :scan-label="t('settings.comicLibraryPathScan')"
    :remove-label="t('settings.comicLibraryPathRemove')"
    @edit="emit('edit', $event)"
    @scan="emit('scan', $event)"
    @remove="emit('remove', $event)"
    @set-default="emit('setDefault', $event)"
  />
</template>
