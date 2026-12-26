<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { LibraryPathStorageStatusDTO } from "@/api/types"
import type { PhotoLibrarySetting } from "@/domain/photo/types"
import SettingsMediaLibraryPathsSection from "@/components/jav-library/settings/SettingsMediaLibraryPathsSection.vue"

const props = defineProps<{
  paths: readonly PhotoLibrarySetting[]
  storageStatuses?: readonly LibraryPathStorageStatusDTO[]
  storageStatusBusy?: boolean
  storageStatusError?: string
  defaultImportLibraryPathId: string
  addPathDialogOpen: boolean
  newPath: string
  newPathTitle: string
  pickDirectoryBusy: boolean
  directoryHintDisplay: string
  pathAddError: string
  pathActionError?: string
  addBusy: boolean
  canSaveNewPath: boolean
  defaultSaving: boolean
  scanPathBusy: string | null
  dialogContentClass: string
  editingLibraryPathId?: string | null
  editLibraryTitleDraft?: string
  editTitleBusy?: boolean
  editTitleError?: string
  removePathDialogOpen?: boolean
  removePathPending?: PhotoLibrarySetting | null
  removePathBusy?: boolean
}>()

const emit = defineEmits<{
  "update:addPathDialogOpen": [open: boolean]
  "update:newPath": [path: string]
  "update:newPathTitle": [title: string]
  "update:editLibraryTitleDraft": [title: string]
  "update:removePathDialogOpen": [open: boolean]
  clearError: []
  browse: []
  submit: []
  editPath: [path: PhotoLibrarySetting]
  saveTitle: [id: string]
  cancelEdit: []
  scanPath: [path: PhotoLibrarySetting]
  removePath: [id: string]
  confirmRemove: []
  checkStorage: []
  changeDefaultImportPath: [id: string]
}>()

const { t } = useI18n()
</script>

<template>
  <SettingsMediaLibraryPathsSection
    kind="photo"
    :paths="props.paths"
    :storage-statuses="props.storageStatuses"
    :storage-status-busy="props.storageStatusBusy"
    :storage-status-error="props.storageStatusError"
    :default-import-library-path-id="props.defaultImportLibraryPathId"
    :add-path-dialog-open="props.addPathDialogOpen"
    :new-path="props.newPath"
    :new-path-title="props.newPathTitle"
    :pick-directory-busy="props.pickDirectoryBusy"
    :directory-hint-display="props.directoryHintDisplay"
    :path-add-error="props.pathAddError"
    :path-action-error="props.pathActionError"
    :add-busy="props.addBusy"
    :can-save-new-path="props.canSaveNewPath"
    :default-saving="props.defaultSaving"
    :scan-path-busy="props.scanPathBusy"
    :dialog-content-class="props.dialogContentClass"
    :editing-library-path-id="props.editingLibraryPathId"
    :edit-library-title-draft="props.editLibraryTitleDraft"
    :edit-title-busy="props.editTitleBusy"
    :edit-title-error="props.editTitleError"
    :remove-path-dialog-open="props.removePathDialogOpen"
    :remove-path-pending="props.removePathPending"
    :remove-path-busy="props.removePathBusy"
    :empty-text="t('settings.photoLibraryPathsEmpty')"
    :scan-label="t('settings.photoLibraryPathScan')"
    :remove-label="t('settings.photoLibraryPathRemove')"
    :add-trigger-label="t('settings.photoLibraryPathAdd')"
    :add-dialog-title="t('settings.photoLibraryPathDialogTitle')"
    :add-dialog-description="t('settings.photoLibraryPathDialogDesc')"
    :path-label="t('settings.photoLibraryPathLabel')"
    :path-placeholder="t('settings.photoLibraryPathPlaceholder')"
    path-input-id="new-photo-lib-path"
    :title-label="t('settings.photoLibraryPathTitleLabel')"
    :title-placeholder="t('settings.photoLibraryPathTitlePlaceholder')"
    title-input-id="new-photo-lib-title"
    :example-paths="['D:\\Photos', '/home/user/Photos']"
    @update:add-path-dialog-open="emit('update:addPathDialogOpen', $event)"
    @update:new-path="emit('update:newPath', $event)"
    @update:new-path-title="emit('update:newPathTitle', $event)"
    @update:edit-library-title-draft="emit('update:editLibraryTitleDraft', $event)"
    @update:remove-path-dialog-open="emit('update:removePathDialogOpen', $event)"
    @clear-error="emit('clearError')"
    @browse="emit('browse')"
    @submit="emit('submit')"
    @edit-path="emit('editPath', $event)"
    @save-title="emit('saveTitle', $event)"
    @cancel-edit="emit('cancelEdit')"
    @scan-path="emit('scanPath', $event)"
    @remove-path="emit('removePath', $event)"
    @confirm-remove="emit('confirmRemove')"
    @check-storage="emit('checkStorage')"
    @change-default-import-path="emit('changeDefaultImportPath', $event)"
  />
</template>
