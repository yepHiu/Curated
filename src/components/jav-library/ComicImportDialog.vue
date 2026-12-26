<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import MediaImportPanel from "./MediaImportPanel.vue"
import { relativePathForFile } from "@/lib/media-import"
import { BookOpen } from "lucide-vue-next"
import { HttpClientError } from "@/api/http-client"
import type { ComicImportUploadProgress, LibraryPathStorageStatusDTO } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { useComicLibraryService } from "@/services/comic-library-service"

const { t } = useI18n()
const comicService = useComicLibraryService()
const taskTracker = useScanTaskTracker()

const props = withDefaults(defineProps<{ embedded?: boolean }>(), { embedded: false })
const emit = defineEmits<{ busy: [value: boolean]; completed: [] }>()
const open = defineModel<boolean>("open", { default: false })
const selectedFiles = ref<File[]>([])
const skippedCount = ref(0)
const importError = ref("")
const busy = ref(false)
watch(busy, (value) => emit("busy", value), { flush: "sync" })
const uploadProgress = ref<ComicImportUploadProgress | null>(null)

const archiveExtensions = new Set([".zip", ".cbz"])

const defaultImportPathId = computed(() =>
  comicService.defaultComicImportLibraryPathId.value.trim(),
)
const targetLibraryPath = computed(() =>
  comicService.comicLibraryPaths.value.find((path) => path.id === defaultImportPathId.value),
)
const targetStorageStatus = computed<LibraryPathStorageStatusDTO | undefined>(() =>
  comicService.comicLibraryPathStorageStatuses.value.find(
    (status) => status.libraryPathId === defaultImportPathId.value,
  ),
)
const hasDefaultImportPath = computed(() => Boolean(targetLibraryPath.value))
const targetStorageReady = computed(() => targetStorageStatus.value?.canImport !== false)
const targetStorageUnavailableMessage = computed(() => {
  const status = targetStorageStatus.value
  if (!status || status.canImport !== false) return ""
  return status.message?.trim() || t("import.storageUnavailable")
})
const canSubmit = computed(() =>
  selectedFiles.value.length > 0 &&
  hasDefaultImportPath.value &&
  targetStorageReady.value &&
  !busy.value,
)
const progressValue = computed(() => {
  if (!busy.value) return selectedFiles.value.length > 0 ? 100 : 0
  return uploadProgress.value?.percent ?? 0
})
const triggerProgressDashOffset = computed(() => {
  const clamped = Math.min(100, Math.max(0, progressValue.value))
  return String(100 - clamped)
})

watch(open, (next) => {
  if (next) {
    importError.value = ""
    void Promise.resolve(comicService.refreshSettings()).then(() => {
      const id = defaultImportPathId.value
      if (id) {
        void comicService.checkComicLibraryPathStorageStatus([id])
      }
    }).catch((error) => {
      console.warn("[comic-import] comic settings refresh failed", error)
    })
  }
}, { immediate: true })

function fileExtension(name: string): string {
  const idx = name.lastIndexOf(".")
  return idx >= 0 ? name.slice(idx).toLowerCase() : ""
}

function isComicArchiveFile(file: File): boolean {
  return archiveExtensions.has(fileExtension(relativePathForFile(file)))
}

function addFiles(files: File[]) {
  importError.value = ""
  const next = [...selectedFiles.value]
  const seen = new Set(next.map((file) => `${relativePathForFile(file)}:${file.size}`))
  let skipped = 0
  for (const file of files) {
    const key = `${relativePathForFile(file)}:${file.size}`
    if (!isComicArchiveFile(file) || seen.has(key)) {
      skipped += 1
      continue
    }
    next.push(file)
    seen.add(key)
  }
  selectedFiles.value = next
  skippedCount.value = skipped
}

function clearSelection() {
  selectedFiles.value = []
  skippedCount.value = 0
  uploadProgress.value = null
  importError.value = ""
}

function removeFile(index: number) {
  selectedFiles.value = selectedFiles.value.filter((_, i) => i !== index)
}

function errorMessage(err: unknown): string {
  if (err instanceof HttpClientError) {
    return err.apiError?.message || err.message
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return t("import.failedMessage")
}

async function submitImport() {
  if (!canSubmit.value) return
  const id = defaultImportPathId.value
  if (id) {
    await comicService.checkComicLibraryPathStorageStatus([id])
    if (!targetStorageReady.value) {
      importError.value = targetStorageUnavailableMessage.value || t("import.storageUnavailable")
      pushAppToast(importError.value, { variant: "warning", durationMs: 6500 })
      return
    }
  }

  importError.value = ""
  busy.value = true
  uploadProgress.value = null
  try {
    const task = await comicService.importComics(selectedFiles.value, {
      onUploadProgress(progress) {
        uploadProgress.value = progress
      },
    })
    if (task?.taskId) {
      taskTracker.start(task.taskId)
    }
    pushAppToast(t("import.queuedToast"), { variant: "success", durationMs: 2600 })
    clearSelection()
    emit("completed")
    open.value = false
  } catch (err) {
    importError.value = errorMessage(err)
    pushAppToast(importError.value, { variant: "destructive", durationMs: 6500 })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <component :is="props.embedded ? 'div' : Dialog" v-model:open="open">
    <DialogTrigger v-if="!props.embedded" as-child>
      <Button
        data-comic-import-trigger
        type="button"
        variant="secondary"
        class="rounded-full"
        :aria-label="t('import.comicTrigger')"
      >
        <svg
          v-if="busy"
          data-comic-import-trigger-progress
          data-icon="inline-start"
          class="size-4 -rotate-90 text-primary-foreground"
          viewBox="0 0 36 36"
          role="progressbar"
          :aria-valuenow="progressValue"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="t('import.importing')"
        >
          <circle
            class="text-primary-foreground/35"
            cx="18"
            cy="18"
            r="15.9155"
            fill="none"
            stroke="currentColor"
            stroke-width="3"
          />
          <circle
            cx="18"
            cy="18"
            r="15.9155"
            fill="none"
            stroke="currentColor"
            stroke-width="3"
            stroke-linecap="round"
            stroke-dasharray="100"
            :stroke-dashoffset="triggerProgressDashOffset"
          />
        </svg>
        <BookOpen v-else data-icon="inline-start" />
        {{ t("import.comicTrigger") }}
      </Button>
    </DialogTrigger>

    <component :is="props.embedded ? 'div' : DialogContent"
      :class="props.embedded ? 'min-w-0' : 'max-h-[calc(100dvh-2rem)] min-w-0 overflow-y-auto rounded-3xl border-border/50 sm:max-w-2xl'"
    >
      <DialogHeader v-if="!props.embedded" class="min-w-0">
        <DialogTitle>{{ t("import.comicDialogTitle") }}</DialogTitle>
        <DialogDescription>
          {{ t("import.comicDialogDescription") }}
        </DialogDescription>
      </DialogHeader>

      <MediaImportPanel
        kind="comic"
        :path="targetLibraryPath?.path"
        :storage-warning="targetStorageUnavailableMessage"
        :files="selectedFiles"
        :skipped="skippedCount"
        :busy="busy"
        :progress="uploadProgress"
        :error="importError"
        :can-submit="canSubmit"
        @add="addFiles"
        @remove="removeFile"
        @clear="clearSelection"
        @submit="submitImport"
      />
    </component>
  </component>
</template>
