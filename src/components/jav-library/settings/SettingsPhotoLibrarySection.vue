<script setup lang="ts">
import { Button } from "@/components/ui/button"
import { useLibraryService } from "@/services/library-service"
import { usePhotoStitchPreference } from "@/composables/use-photo-stitch"
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed, nextTick, onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Database } from "lucide-vue-next"
import { HttpClientError } from "@/api/http-client"
import type { PhotoCacheSettings, PhotoLibrarySetting, PhotoViewerSettings } from "@/domain/photo/types"
import { isAbsoluteLibraryPath } from "@/lib/path-validation"
import { pickLibraryDirectory } from "@/lib/pick-directory"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Switch } from "@/components/ui/switch"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import SettingsMediaAutoWatchCard from "./SettingsMediaAutoWatchCard.vue"
import SettingsBookAIOrganizationCard from "./SettingsBookAIOrganizationCard.vue"
import SettingsPhotoCacheSection from "./SettingsPhotoCacheSection.vue"
import SettingsPhotoLibraryPathsSection from "./SettingsPhotoLibraryPathsSection.vue"
import SettingsPhotoViewerSection from "./SettingsPhotoViewerSection.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const photoService = usePhotoLibraryService()
const autoStitch = usePhotoStitchPreference()

const photoLibraryEnabled = computed(() => photoService.photoLibraryEnabled.value)
const autoPhotoLibraryWatch = computed(() => photoService.autoPhotoLibraryWatch.value)
const photoLibraryPaths = computed(() => photoService.photoLibraryPaths.value)
const photoLibraryPathStorageStatuses = computed(
  () => photoService.photoLibraryPathStorageStatuses.value,
)
const defaultPhotoImportLibraryPathId = computed(
  () => photoService.defaultPhotoImportLibraryPathId.value,
)
const photoViewer = computed(() => photoService.photoViewer.value)
const photoCache = computed(() => photoService.photoCache.value)

const linking = ref(false)
const linkStatus = ref("")
async function linkModels() {
  if (linking.value) return
  linking.value = true
  let after = ""
  let checked = 0
  let linked = 0
  linkStatus.value = t("common.loading")
  try {
    const library = useLibraryService()
    do {
      const page = await library.linkPhotoModels(after)
      after = page.next
      checked += page.checked
      linked += page.linked
      linkStatus.value = t("actors.curation.result", { checked, linked })
    } while (after)
  } catch {
    linkStatus.value = t("actors.curation.result", { checked, linked }) + " · " + t("actors.curation.failed")
  } finally {
    linking.value = false
  }
}

const enableBusy = ref(false)
const autoWatchBusy = ref(false)
const pathBusy = ref(false)
const pathScanBusy = ref<string | null>(null)
const defaultPathBusy = ref(false)
const viewerBusy = ref(false)
const cacheBusy = ref(false)
const enableError = ref("")
const autoWatchError = ref("")
const pathError = ref("")
const pathActionError = ref("")
const storageStatusBusy = ref(false)
const storageStatusError = ref("")
const editingLibraryPathId = ref<string | null>(null)
const editLibraryTitleDraft = ref("")
const editTitleBusy = ref(false)
const editTitleError = ref("")
const removePathDialogOpen = ref(false)
const removePathPending = ref<PhotoLibrarySetting | null>(null)
const removePathBusy = ref(false)
const viewerError = ref("")
const cacheError = ref("")
const addPathDialogOpen = ref(false)
const newPath = ref("")
const newPathTitle = ref("")
const directoryHint = ref("")
const pickDirectoryBusy = ref(false)

function errorMessage(err: unknown): string {
  if (err instanceof HttpClientError && err.apiError?.message) {
    return err.apiError.message
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return t("settings.errSaveTitle")
}

const canSaveNewPath = computed(() => {
  const trimmed = newPath.value.trim()
  return trimmed.length > 0 && isAbsoluteLibraryPath(trimmed)
})

const directoryHintDisplay = computed(() => {
  const hint = directoryHint.value.trim()
  if (!hint) return ""
  if (!canSaveNewPath.value) {
    return `${hint}\n\n${t("settings.pickFolderHintSaveSuffix")}`
  }
  return hint
})

onMounted(() => {
  void photoService
    .refreshSettings()
    .then(() => {
      if (photoLibraryEnabled.value && photoLibraryPaths.value.length > 0) {
        void checkStorageStatus()
      }
    })
    .catch((err) => {
      enableError.value = errorMessage(err)
    })
})

watch(addPathDialogOpen, (open) => {
  if (!open) {
    newPath.value = ""
    newPathTitle.value = ""
    pathError.value = ""
    directoryHint.value = ""
  }
})

watch(removePathDialogOpen, (open) => {
  if (!open) {
    removePathPending.value = null
    removePathBusy.value = false
  }
})

/** 持久化写真 Beta 开关；保存失败时保留当前状态。 */
async function setPhotoLibraryEnabled(value: boolean) {
  if (enableBusy.value) return
  enableError.value = ""
  try {
    enableBusy.value = true
    await photoService.setPhotoLibraryEnabled(value)
    if (value && photoLibraryPaths.value.length > 0) {
      void checkStorageStatus()
    }
  } catch (err) {
    enableError.value = errorMessage(err)
  } finally {
    enableBusy.value = false
  }
}

function clearPathAddError() {
  pathError.value = ""
}

async function browseForDirectory() {
  directoryHint.value = ""
  pickDirectoryBusy.value = true
  try {
    const outcome = await pickLibraryDirectory()
    if (outcome.status === "ok") {
      newPath.value = outcome.path
      clearPathAddError()
      return
    }
    if (outcome.status === "hint") {
      directoryHint.value = outcome.message
      if (outcome.suggestedTitle && !newPathTitle.value.trim()) {
        newPathTitle.value = outcome.suggestedTitle
      }
      await nextTick()
      document.getElementById("new-photo-lib-path")?.focus()
    }
  } finally {
    pickDirectoryBusy.value = false
  }
}

async function checkStorageStatus(libraryPathIds?: string[]) {
  if (storageStatusBusy.value) return
  storageStatusError.value = ""
  try {
    storageStatusBusy.value = true
    await photoService.checkPhotoLibraryPathStorageStatus(libraryPathIds)
  } catch (err) {
    storageStatusError.value = errorMessage(err)
  } finally {
    storageStatusBusy.value = false
  }
}

async function submitAddPath() {
  pathError.value = ""
  const trimmed = newPath.value.trim()
  if (!trimmed) {
    pathError.value = t("settings.photoLibraryPathRequired")
    return
  }
  if (!isAbsoluteLibraryPath(trimmed)) {
    pathError.value = t("settings.photoLibraryPathAbsoluteRequired")
    return
  }
  try {
    pathBusy.value = true
    await photoService.addPhotoLibraryPath(trimmed, newPathTitle.value.trim() || undefined)
    await photoService.refreshSettings()
    void checkStorageStatus()
    newPath.value = ""
    newPathTitle.value = ""
    addPathDialogOpen.value = false
  } catch (err) {
    pathError.value = errorMessage(err)
  } finally {
    pathBusy.value = false
  }
}

function startEditLibraryTitle(path: PhotoLibrarySetting) {
  editingLibraryPathId.value = path.id
  editLibraryTitleDraft.value = path.title
  editTitleError.value = ""
}

function cancelEditLibraryTitle() {
  editingLibraryPathId.value = null
  editLibraryTitleDraft.value = ""
  editTitleError.value = ""
}

async function saveLibraryPathTitle(id: string) {
  editTitleError.value = ""
  try {
    editTitleBusy.value = true
    await photoService.updatePhotoLibraryPathTitle(id, editLibraryTitleDraft.value)
    cancelEditLibraryTitle()
  } catch (err) {
    editTitleError.value = errorMessage(err)
  } finally {
    editTitleBusy.value = false
  }
}

function openRemovePathConfirm(id: string) {
  const entry = photoLibraryPaths.value.find((item) => item.id === id) ?? null
  if (!entry) return
  pathActionError.value = ""
  removePathPending.value = entry
  removePathDialogOpen.value = true
}

async function confirmRemovePhotoPath() {
  const pending = removePathPending.value
  if (!pending) return
  pathActionError.value = ""
  try {
    removePathBusy.value = true
    await photoService.removePhotoLibraryPath(pending.id)
    if (editingLibraryPathId.value === pending.id) {
      cancelEditLibraryTitle()
    }
    removePathDialogOpen.value = false
    await photoService.refreshSettings()
  } catch (err) {
    pathActionError.value = errorMessage(err)
  } finally {
    removePathBusy.value = false
  }
}

async function scanPhotoPath(path: PhotoLibrarySetting) {
  pathActionError.value = ""
  const target = path.path.trim()
  if (!target) return
  try {
    pathScanBusy.value = target
    await photoService.scanPhotos([target])
  } catch (err) {
    pathActionError.value = errorMessage(err)
  } finally {
    pathScanBusy.value = null
  }
}

async function changeDefaultPath(id: string) {
  pathActionError.value = ""
  try {
    defaultPathBusy.value = true
    await photoService.setDefaultPhotoImportLibraryPathId(id)
  } catch (err) {
    pathActionError.value = errorMessage(err)
  } finally {
    defaultPathBusy.value = false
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
  <div class="flex w-full flex-col gap-6">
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
        <Field v-if="photoLibraryEnabled" orientation="horizontal" class="min-h-11 items-center justify-between">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <FieldLabel for="photo-auto-stitch">{{ t('settings.photoAutoStitch') }}</FieldLabel>
            <SettingsScopeBadge scope="client" />
          </div>
          <Switch id="photo-auto-stitch" v-model="autoStitch" data-photo-auto-stitch :aria-label="t('settings.photoAutoStitch')" />
        </Field>
        <Field v-if="photoLibraryEnabled && isServerLocal" orientation="horizontal" class="items-center justify-between">
          <div class="min-w-0 space-y-1">
            <FieldLabel for="link-models">{{ t('actors.curation.batchTitle') }}</FieldLabel>
            <p class="text-xs text-muted-foreground" aria-live="polite">{{ linkStatus || t('actors.curation.batchHint') }}</p>
          </div>
          <Button id="link-models" variant="outline" :disabled="linking" @click="linkModels">{{ t(linking ? 'common.loading' : 'actors.curation.check') }}</Button>
        </Field>
      </FieldGroup>
      <p v-if="enableBusy" class="mt-3 text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ t("settings.photoLibrarySyncing") }}
      </p>
      <p v-if="enableError" role="alert" class="mt-3 text-sm text-destructive">{{ enableError }}</p>
    </section>

    <Card v-if="photoLibraryEnabled" data-photo-storage-settings class="gap-2">
      <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
        <span
          class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"
          aria-hidden="true"
        >
          <Database class="size-[1.15rem]" />
        </span>
        <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
          <span>{{ t("settings.storageCardTitle") }}</span>
          <SettingsScopeBadge scope="server" />
        </CardTitle>
      </CardHeader>
      <CardContent class="flex flex-col gap-3 pt-0">
        <SettingsPhotoLibraryPathsSection
          :paths="photoLibraryPaths"
          :storage-statuses="photoLibraryPathStorageStatuses"
          :storage-status-busy="storageStatusBusy"
          :storage-status-error="storageStatusError"
          :default-import-library-path-id="defaultPhotoImportLibraryPathId"
          v-model:add-path-dialog-open="addPathDialogOpen"
          v-model:new-path="newPath"
          v-model:new-path-title="newPathTitle"
          v-model:edit-library-title-draft="editLibraryTitleDraft"
          v-model:remove-path-dialog-open="removePathDialogOpen"
          :pick-directory-busy="pickDirectoryBusy"
          :directory-hint-display="directoryHintDisplay"
          :add-busy="pathBusy"
          :can-save-new-path="canSaveNewPath"
          :default-saving="defaultPathBusy"
          :scan-path-busy="pathScanBusy"
          :path-add-error="pathError"
          :path-action-error="pathActionError"
          :editing-library-path-id="editingLibraryPathId"
          :edit-title-busy="editTitleBusy"
          :edit-title-error="editTitleError"
          :remove-path-pending="removePathPending"
          :remove-path-busy="removePathBusy"
          dialog-content-class="rounded-3xl border-border/50 sm:max-w-md"
          @clear-error="clearPathAddError"
          @browse="browseForDirectory"
          @submit="submitAddPath"
          @edit-path="startEditLibraryTitle"
          @save-title="saveLibraryPathTitle"
          @cancel-edit="cancelEditLibraryTitle"
          @scan-path="scanPhotoPath"
          @remove-path="openRemovePathConfirm"
          @confirm-remove="confirmRemovePhotoPath"
          @check-storage="checkStorageStatus()"
          @change-default-import-path="changeDefaultPath"
        />
      </CardContent>
    </Card>

    <SettingsBookAIOrganizationCard v-if="photoLibraryEnabled" kind="photo" />

    <template v-if="photoLibraryEnabled && isServerLocal">
      <SettingsMediaAutoWatchCard
        kind="photo"
        :enabled="autoPhotoLibraryWatch"
        :busy="autoWatchBusy"
        :error="autoWatchError"
        :switch-title="t('settings.photoAutoWatchTitle')"
        :switch-desc="t('settings.photoAutoWatchDesc')"
        :syncing-text="t('settings.photoAutoWatchSyncing')"
        @change="changeAutoPhotoLibraryWatch"
      />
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
    </template>
  </div>
</template>
