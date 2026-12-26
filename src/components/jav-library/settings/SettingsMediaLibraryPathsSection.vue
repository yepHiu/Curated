<script setup lang="ts">
import { computed } from "vue"
import { RefreshCw } from "lucide-vue-next"
import type { LibraryPathStorageStatusDTO } from "@/api/types"
import SettingsHint from "./SettingsHint.vue"
import { useLibraryPathAccess } from "@/composables/use-library-path-access"
import { useI18n } from "vue-i18n"
import { cn } from "@/lib/utils"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import SettingsLibraryPathAddDialog from "@/components/jav-library/settings/SettingsLibraryPathAddDialog.vue"
import SettingsLibraryPathRemoveDialog from "@/components/jav-library/settings/SettingsLibraryPathRemoveDialog.vue"
import SettingsMediaLibraryPathActions from "@/components/jav-library/settings/SettingsMediaLibraryPathActions.vue"

type MediaLibraryPathItem = {
  id: string
  title: string
  path: string
}

const props = withDefaults(
  defineProps<{
    kind: "comic" | "photo"
    paths: readonly MediaLibraryPathItem[]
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
    removePathPending?: MediaLibraryPathItem | null
    removePathBusy?: boolean
    emptyText: string
    scanLabel: string
    removeLabel: string
    addTriggerLabel: string
    addDialogTitle: string
    addDialogDescription: string
    pathLabel: string
    pathPlaceholder: string
    pathInputId: string
    titleLabel: string
    titlePlaceholder: string
    titleInputId: string
    examplePaths: readonly string[]
  }>(),
  {
    pathActionError: "",
    storageStatuses: () => [],
    storageStatusBusy: false,
    storageStatusError: "",
    editingLibraryPathId: null,
    editLibraryTitleDraft: "",
    editTitleBusy: false,
    editTitleError: "",
    removePathDialogOpen: false,
    removePathPending: null,
    removePathBusy: false,
  },
)

const emit = defineEmits<{
  "update:addPathDialogOpen": [open: boolean]
  "update:newPath": [path: string]
  "update:newPathTitle": [title: string]
  "update:editLibraryTitleDraft": [title: string]
  "update:removePathDialogOpen": [open: boolean]
  clearError: []
  browse: []
  submit: []
  editPath: [path: MediaLibraryPathItem]
  saveTitle: [id: string]
  cancelEdit: []
  scanPath: [path: MediaLibraryPathItem]
  removePath: [id: string]
  confirmRemove: []
  checkStorage: []
  changeDefaultImportPath: [id: string]
}>()

const { t } = useI18n()
const { canManagePaths } = useLibraryPathAccess()

const storageStatusByPathId = computed(() => {
  const map = new Map<string, LibraryPathStorageStatusDTO>()
  for (const status of props.storageStatuses) {
    if (status.libraryPathId) {
      map.set(status.libraryPathId, status)
    }
  }
  return map
})

function storageStatusFor(path: MediaLibraryPathItem): LibraryPathStorageStatusDTO | undefined {
  return storageStatusByPathId.value.get(path.id)
}

function storageStatusLabelKey(status: LibraryPathStorageStatusDTO["status"]): string {
  switch (status) {
    case "online":
      return "settings.storageStatusOnline"
    case "offline":
      return "settings.storageStatusOffline"
    case "volume_mismatch":
      return "settings.storageStatusVolumeMismatch"
    case "path_missing":
      return "settings.storageStatusPathMissing"
    case "permission_denied":
      return "settings.storageStatusPermissionDenied"
    default:
      return "settings.storageStatusUnknown"
  }
}

function storageStatusAllowsRescan(path: MediaLibraryPathItem): boolean {
  const status = storageStatusFor(path)
  return !status || status.canRescan
}

function updateTitleDraft(value: unknown) {
  emit("update:editLibraryTitleDraft", typeof value === "string" ? value : String(value ?? ""))
}
</script>

<template>
  <div
    v-bind="props.kind === 'comic' ? { 'data-comic-paths': '' } : { 'data-photo-paths': '' }"
    class="flex flex-col gap-3"
  >
    <p
      v-if="canManagePaths && props.pathActionError"
      class="rounded-2xl border border-destructive/35 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      role="alert"
    >
      {{ props.pathActionError }}
    </p>
    <p v-if="props.storageStatusError" class="text-sm text-destructive" role="alert">
      {{ props.storageStatusError }}
    </p>

    <SettingsLibraryPathRemoveDialog
      v-if="canManagePaths"
      :open="props.removePathDialogOpen"
      :pending="props.removePathPending"
      :busy="props.removePathBusy"
      :content-class="props.dialogContentClass"
      @update:open="emit('update:removePathDialogOpen', $event)"
      @confirm="emit('confirmRemove')"
    />

    <div v-if="props.paths.length > 0" class="flex flex-col gap-2" :aria-busy="props.defaultSaving">
      <div
        v-for="path in props.paths"
        :key="path.id"
        :class="cn(
          'min-w-0 rounded-lg border bg-muted/5 px-3 py-1.5',
          path.id === props.defaultImportLibraryPathId ? 'border-success/70' : 'border-border/50',
          canManagePaths && props.editingLibraryPathId === path.id && 'py-3',
        )"
        :data-library-path="path.id"
        :data-default-import-path="path.id === props.defaultImportLibraryPathId || undefined"
      >
        <template v-if="canManagePaths && props.editingLibraryPathId === path.id">
          <div class="flex flex-col gap-3">
            <div class="flex flex-col gap-3">
              <p class="text-xs font-medium text-muted-foreground">{{ t("settings.pathReadonly") }}</p>
              <p class="break-all font-mono text-sm text-muted-foreground">{{ path.path }}</p>
            </div>
            <div class="flex flex-col gap-3">
              <SettingsHint :text="t('settings.editTitleHint')">
                <label class="text-sm font-medium" :for="`edit-title-${props.kind}-${path.id}`">
                  {{ t("settings.pathTitleLabel") }}
                </label>
              </SettingsHint>
              <Input
                :id="`edit-title-${props.kind}-${path.id}`"
                :model-value="props.editLibraryTitleDraft"
                class="rounded-xl"
                :placeholder="t('settings.displayName')"
                autocomplete="off"
                @update:model-value="updateTitleDraft"
                @keydown.enter.prevent="emit('saveTitle', path.id)"
              />
              <p v-if="props.editTitleError" class="text-sm text-destructive">
                {{ props.editTitleError }}
              </p>
            </div>
            <div class="flex flex-wrap gap-3">
              <Button
                type="button"
                class="rounded-2xl"
                :disabled="props.editTitleBusy"
                :data-save-library-path-title="path.id"
                @click="emit('saveTitle', path.id)"
              >
                {{ props.editTitleBusy ? t("common.saving") : t("settings.saveTitle") }}
              </Button>
              <Button
                type="button"
                variant="outline"
                class="rounded-2xl"
                :disabled="props.editTitleBusy"
                :data-cancel-library-path-title="path.id"
                @click="emit('cancelEdit')"
              >
                {{ t("common.cancel") }}
              </Button>
            </div>
          </div>
        </template>
        <template v-else>
          <div class="flex min-w-0 items-center gap-2">
            <div class="flex min-w-0 flex-1 items-center gap-3" :title="path.path">
              <p v-if="path.title && path.title !== path.path" class="max-w-[35%] truncate text-sm font-medium" :title="path.title">{{ path.title }}</p>
              <p class="min-w-0 flex-1 truncate text-sm text-muted-foreground">{{ path.path }}</p>
            </div>
            <span v-if="path.id === props.defaultImportLibraryPathId" class="sr-only">{{ t("settings.defaultImportPathLabel") }}</span>
            <Badge
              v-if="storageStatusFor(path)"
              :variant="storageStatusFor(path)!.status === 'online' ? 'success' : storageStatusFor(path)!.status === 'unknown' ? 'secondary' : 'warning'"
              :title="t(`settings.storageStatusMessages.${storageStatusFor(path)!.status}`)"
              :aria-label="t(`settings.storageStatusMessages.${storageStatusFor(path)!.status}`)"
            >
              {{ t(storageStatusLabelKey(storageStatusFor(path)!.status)) }}
            </Badge>
            <div v-if="canManagePaths" class="library-path-toolbar shrink-0">
              <SettingsMediaLibraryPathActions
                :kind="props.kind"
                :path="path"
                :is-default="path.id === props.defaultImportLibraryPathId"
                :default-import-path-saving="props.defaultSaving"
                :scan-busy="props.scanPathBusy === path.path"
                :scan-disabled="!storageStatusAllowsRescan(path)"
                :scan-label="props.scanLabel"
                :remove-label="props.removeLabel"
                @set-default="emit('changeDefaultImportPath', $event)"
                @edit="emit('editPath', $event)"
                @scan="emit('scanPath', $event)"
                @remove="emit('removePath', $event)"
              />
            </div>
          </div>
        </template>
      </div>
    </div>
    <p v-else-if="!canManagePaths" class="text-sm text-muted-foreground">
      {{ t("settings.libraryPathsReadOnlyEmpty") }}
    </p>
    <p v-else class="text-xs leading-relaxed text-muted-foreground sm:text-sm">
      {{ props.emptyText }}
    </p>

    <div v-if="canManagePaths" class="flex flex-wrap justify-end gap-2 pt-1">
      <SettingsLibraryPathAddDialog
        :open="props.addPathDialogOpen"
        :new-path="props.newPath"
        :new-path-title="props.newPathTitle"
        :pick-directory-busy="props.pickDirectoryBusy"
        :directory-hint-display="props.directoryHintDisplay"
        :path-add-error="props.pathAddError"
        :add-busy="props.addBusy"
        :can-save-new-path="props.canSaveNewPath"
        :content-class="props.dialogContentClass"
        :trigger-label="props.addTriggerLabel"
        :dialog-title="props.addDialogTitle"
        :dialog-description="props.addDialogDescription"
        :path-label="props.pathLabel"
        :path-placeholder="props.pathPlaceholder"
        :path-input-id="props.pathInputId"
        :title-label="props.titleLabel"
        :title-placeholder="props.titlePlaceholder"
        :title-input-id="props.titleInputId"
        :example-paths="props.examplePaths"
        @update:open="emit('update:addPathDialogOpen', $event)"
        @update:new-path="emit('update:newPath', $event)"
        @update:new-path-title="emit('update:newPathTitle', $event)"
        @clear-error="emit('clearError')"
        @browse="emit('browse')"
        @submit="emit('submit')"
      />
      <Button
        type="button"
        variant="outline"
        class="h-8 min-w-28 rounded-2xl px-3"
        :disabled="props.storageStatusBusy"
        data-check-storage-status
        @click="emit('checkStorage')"
      >
        <RefreshCw
          data-icon="inline-start"
          :class="props.storageStatusBusy ? 'animate-spin' : ''"
          aria-hidden="true"
        />
        {{
          props.storageStatusBusy
            ? t("settings.storageStatusChecking")
            : t("settings.storageStatusRecheck")
        }}
      </Button>
    </div>
  </div>
</template>
