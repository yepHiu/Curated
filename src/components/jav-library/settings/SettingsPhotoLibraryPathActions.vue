<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { PhotoLibrarySetting } from "@/domain/photo/types"
import SettingsMediaLibraryPathActions from "@/components/jav-library/settings/SettingsMediaLibraryPathActions.vue"

const props = defineProps<{
  path: PhotoLibrarySetting
  scanBusy?: boolean
  isDefault?: boolean
  defaultImportPathSaving?: boolean
}>()

const emit = defineEmits<{
  edit: [path: PhotoLibrarySetting]
  scan: [path: PhotoLibrarySetting]
  remove: [id: string]
  setDefault: [id: string]
}>()

const { t } = useI18n()
</script>

<template>
  <SettingsMediaLibraryPathActions
    kind="photo"
    :path="props.path"
    :scan-busy="props.scanBusy"
    :is-default="props.isDefault"
    :default-import-path-saving="props.defaultImportPathSaving"
    :scan-label="t('settings.photoLibraryPathScan')"
    :remove-label="t('settings.photoLibraryPathRemove')"
    @edit="emit('edit', $event)"
    @scan="emit('scan', $event)"
    @remove="emit('remove', $event)"
    @set-default="emit('setDefault', $event)"
  />
</template>
