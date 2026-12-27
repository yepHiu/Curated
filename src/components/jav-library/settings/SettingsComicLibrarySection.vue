<script setup lang="ts">
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed, nextTick, onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Database } from "lucide-vue-next"
import { HttpClientError } from "@/api/http-client"
import type { ComicCacheStatusDTO } from "@/api/types"
import type {
  ComicCacheSettings,
  ComicLibrarySetting,
  ComicReaderSettings,
} from "@/domain/comic/types"
import { isAbsoluteLibraryPath } from "@/lib/path-validation"
import { pickLibraryDirectory } from "@/lib/pick-directory"
import { useComicLibraryService } from "@/services/comic-library-service"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Switch } from "@/components/ui/switch"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import SettingsComicCacheSection from "./SettingsComicCacheSection.vue"
import SettingsComicLibraryPathsSection from "./SettingsComicLibraryPathsSection.vue"
import SettingsComicReaderSection from "./SettingsComicReaderSection.vue"
import SettingsBookAIOrganizationCard from "./SettingsBookAIOrganizationCard.vue"
import SettingsMediaAutoWatchCard from "./SettingsMediaAutoWatchCard.vue"

const { t } = useI18n()
const { isServerLocal } = useServerLocalAccess()
const comicService = useComicLibraryService()

const comicLibraryEnabled = computed(() => comicService.comicLibraryEnabled.value)
const autoComicLibraryWatch = computed(() => comicService.autoComicLibraryWatch.value)
const comicLibraryPaths = computed(() => comicService.comicLibraryPaths.value)
const comicLibraryPathStorageStatuses = computed(
  () => comicService.comicLibraryPathStorageStatuses.value,
)
const defaultComicImportLibraryPathId = computed(
  () => comicService.defaultComicImportLibraryPathId.value,
)
const comicReader = computed(() => comicService.comicReader.value)
const comicCache = computed(() => comicService.comicCache.value)

const enableBusy = ref(false)
const autoWatchBusy = ref(false)
const pathBusy = ref(false)
const pathScanBusy = ref<string | null>(null)
const defaultPathBusy = ref(false)
const readerBusy = ref(false)
const cacheBusy = ref(false)
const cacheCleanupBusy = ref(false)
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
const removePathPending = ref<ComicLibrarySetting | null>(null)
const removePathBusy = ref(false)
const readerError = ref("")
const cacheError = ref("")
const comicCacheStatus = ref<ComicCacheStatusDTO | null>(null)
const addPathDialogOpen = ref(false)
const newPath = ref("")
const newPathTitle = ref("")
const directoryHint = ref("")
const pickDirectoryBusy = ref(false)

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

function errorMessage(err: unknown, fallbackKey = "settings.errSaveTitle"): string {
  if (err instanceof HttpClientError && err.apiError?.message) {
    return err.apiError.message
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return t(fallbackKey)
}

onMounted(() => {
  void comicService
    .refreshSettings()
    .then(() => {
      if (comicLibraryEnabled.value && comicLibraryPaths.value.length > 0) {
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

/** 持久化漫画 Beta 开关；允许先启用再配置资料库路径。 */
async function setComicLibraryEnabled(value: boolean) {
  if (enableBusy.value) return
  enableError.value = ""
  try {
    enableBusy.value = true
    await comicService.setComicLibraryEnabled(value)
    if (value && comicLibraryPaths.value.length > 0) {
      void checkStorageStatus()
    }
  } catch (err) {
    enableError.value = errorMessage(err)
  } finally {
    enableBusy.value = false
  }
}

async function changeAutoComicLibraryWatch(value: boolean) {
  autoWatchError.value = ""
  try {
    autoWatchBusy.value = true
    await comicService.setAutoComicLibraryWatch(value)
  } catch (err) {
    autoWatchError.value = errorMessage(err)
  } finally {
    autoWatchBusy.value = false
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
      document.getElementById("new-comic-lib-path")?.focus()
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
    await comicService.checkComicLibraryPathStorageStatus(libraryPathIds)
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
    pathError.value = t("settings.comicLibraryPathRequired")
    return
  }
  if (!isAbsoluteLibraryPath(trimmed)) {
    pathError.value = t("settings.comicLibraryPathAbsoluteRequired")
    return
  }
  try {
    pathBusy.value = true
    await comicService.addComicLibraryPath(trimmed, newPathTitle.value.trim() || undefined)
    await comicService.refreshSettings()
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

function startEditLibraryTitle(path: ComicLibrarySetting) {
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
    await comicService.updateComicLibraryPathTitle(id, editLibraryTitleDraft.value)
    cancelEditLibraryTitle()
  } catch (err) {
    editTitleError.value = errorMessage(err)
  } finally {
    editTitleBusy.value = false
  }
}

function openRemovePathConfirm(id: string) {
  const entry = comicLibraryPaths.value.find((item) => item.id === id) ?? null
  if (!entry) return
  pathActionError.value = ""
  removePathPending.value = entry
  removePathDialogOpen.value = true
}

async function confirmRemoveComicPath() {
  const pending = removePathPending.value
  if (!pending) return
  pathActionError.value = ""
  try {
    removePathBusy.value = true
    await comicService.removeComicLibraryPath(pending.id)
    if (editingLibraryPathId.value === pending.id) {
      cancelEditLibraryTitle()
    }
    removePathDialogOpen.value = false
    await comicService.refreshSettings()
  } catch (err) {
    pathActionError.value = errorMessage(err)
  } finally {
    removePathBusy.value = false
  }
}

async function scanComicPath(path: ComicLibrarySetting) {
  pathActionError.value = ""
  const target = path.path.trim()
  if (!target) return
  try {
    pathScanBusy.value = target
    await comicService.scanComics([target])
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
    await comicService.setDefaultComicImportLibraryPathId(id)
  } catch (err) {
    pathActionError.value = errorMessage(err)
  } finally {
    defaultPathBusy.value = false
  }
}

async function patchReader(patch: Partial<ComicReaderSettings>) {
  readerError.value = ""
  try {
    readerBusy.value = true
    await comicService.patchComicReader(patch)
  } catch (err) {
    readerError.value = errorMessage(err)
  } finally {
    readerBusy.value = false
  }
}

async function patchCache(maxBytes: number) {
  cacheError.value = ""
  const patch: Partial<ComicCacheSettings> = { maxBytes }
  try {
    cacheBusy.value = true
    await comicService.patchComicCache(patch)
  } catch (err) {
    cacheError.value = errorMessage(err)
  } finally {
    cacheBusy.value = false
  }
}

async function cleanupCache() {
  cacheError.value = ""
  try {
    cacheCleanupBusy.value = true
    comicCacheStatus.value = await comicService.cleanupComicCache()
  } catch (err) {
    cacheError.value = errorMessage(err)
  } finally {
    cacheCleanupBusy.value = false
  }
}
</script>

<template>
  <div class="flex w-full flex-col gap-6">
    <section
      class="glass-card rounded-3xl border border-border p-6"
      data-comic-enable-section
      :aria-busy="enableBusy"
    >
      <FieldGroup>
        <Field orientation="horizontal" class="items-center justify-between">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <SettingsHint :text="comicLibraryEnabled ? t('settings.comicLibraryEnabledDesc') : t('settings.comicLibraryDisabledDesc')">
              <FieldLabel for="comic-library-enabled" class="text-lg font-semibold">
                {{ t("settings.comicLibraryEnable") }}
              </FieldLabel>
            </SettingsHint>
            <SettingsScopeBadge scope="server" />
          </div>
          <Switch
            v-if="isServerLocal"
            id="comic-library-enabled"
            data-comic-beta-switch
            :model-value="comicLibraryEnabled"
            :disabled="enableBusy"
            :aria-label="t('settings.comicLibraryEnable')"
            @update:model-value="setComicLibraryEnabled"
          />
        </Field>
      </FieldGroup>
      <p v-if="enableBusy" class="mt-3 text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ t("settings.comicLibrarySyncing") }}
      </p>
      <p v-if="enableError" role="alert" class="mt-3 text-sm text-destructive">{{ enableError }}</p>
    </section>

    <Card v-if="comicLibraryEnabled" data-comic-storage-settings class="gap-2">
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
        <SettingsComicLibraryPathsSection
          :paths="comicLibraryPaths"
          :storage-statuses="comicLibraryPathStorageStatuses"
          :storage-status-busy="storageStatusBusy"
          :storage-status-error="storageStatusError"
          :default-import-library-path-id="defaultComicImportLibraryPathId"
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
          @scan-path="scanComicPath"
          @remove-path="openRemovePathConfirm"
          @confirm-remove="confirmRemoveComicPath"
          @check-storage="checkStorageStatus()"
          @change-default-import-path="changeDefaultPath"
        />
      </CardContent>
    </Card>

    <SettingsBookAIOrganizationCard v-if="comicLibraryEnabled" kind="comic" />

    <template v-if="comicLibraryEnabled && isServerLocal">
      <SettingsMediaAutoWatchCard
        kind="comic"
        :enabled="autoComicLibraryWatch"
        :busy="autoWatchBusy"
        :error="autoWatchError"
        :switch-title="t('settings.comicAutoWatchTitle')"
        :switch-desc="t('settings.comicAutoWatchDesc')"
        :syncing-text="t('settings.comicAutoWatchSyncing')"
        @change="changeAutoComicLibraryWatch"
      />
      <SettingsComicReaderSection
        :reader="comicReader"
        :saving="readerBusy"
        :error="readerError"
        @patch-reader="patchReader"
      />
      <SettingsComicCacheSection
        :max-bytes="comicCache.maxBytes"
        :status="comicCacheStatus"
        :saving="cacheBusy"
        :cleanup-busy="cacheCleanupBusy"
        :error="cacheError"
        @change-max-bytes="patchCache"
        @cleanup="cleanupCache"
      />
    </template>
  </div>
</template>
