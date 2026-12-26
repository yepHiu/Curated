<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import MediaImportPanel from "./MediaImportPanel.vue"
import { formatImportBytes, relativePathForFile } from "@/lib/media-import"
import { FilePlus2 } from "lucide-vue-next"
import { HttpClientError } from "@/api/http-client"
import type { LibraryPathStorageStatusDTO, MovieImportUploadProgress, ImportMovieCodeCheckItemDTO } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"
import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { isLtxFilename } from "@/lib/movie-number"
import { matchesMovieImportUploadFiles } from "@/lib/movie-import-upload-ledger"
import type { ResumableMovieImportSession } from "@/services/contracts/library-service"
import { useLibraryService } from "@/services/library-service"

const { t } = useI18n()
const libraryService = useLibraryService()
const taskTracker = useScanTaskTracker()

const props = withDefaults(defineProps<{ embedded?: boolean }>(), { embedded: false })
const emit = defineEmits<{ busy: [value: boolean]; completed: [] }>()
const open = defineModel<boolean>("open", { default: false })
const selectedFiles = ref<File[]>([])
const busy = ref(false)
watch(busy, (value) => emit("busy", value), { flush: "sync" })
const resumableSessions = ref<ResumableMovieImportSession[]>([])
const abandonConfirmId = ref("")
const abandonBusyId = ref("")
const uploadProgress = ref<MovieImportUploadProgress | null>(null)
const importError = ref("")
const skippedCount = ref(0)
const checking = ref(false)
const keepBoth = ref(false)
const checkItems = ref<ImportMovieCodeCheckItemDTO[]>([])
let codeCheckSeq = 0

// Mirrors backend/internal/contracts.SupportedVideoExtensions (scanner / watch /
// import share one whitelist). Keep both lists in sync.
const videoExtensions = new Set([
  ".mp4",
  ".m4v",
  ".mkv",
  ".avi",
  ".mov",
  ".wmv",
  ".webm",
  ".ts",
  ".m2ts",
  ".flv",
  ".mpeg",
  ".mpg",
  ".ogv",
  ".rmvb",
  ".iso",
])

const defaultImportPathId = computed(() => libraryService.defaultImportLibraryPathId.value.trim())
const targetLibraryPath = computed(() =>
  libraryService.libraryPaths.value.find((path) => path.id === defaultImportPathId.value),
)
const targetStorageStatus = computed<LibraryPathStorageStatusDTO | undefined>(() =>
  libraryService.libraryPathStorageStatuses.value.find(
    (status) => status.libraryPathId === defaultImportPathId.value,
  ),
)
const hasDefaultImportPath = computed(() => Boolean(targetLibraryPath.value))
const targetStorageReady = computed(() => targetStorageStatus.value?.canImport !== false)
const hasConflict = computed(/* 预览按输入顺序逐一返回，同名行不能按名称查找。 */ () =>
  checkItems.value.some(/* 重名时服务器会建议相对路径。 */ item => Boolean(item.suggestedPath)))
const uploadFiles = computed(/* 只对明确保留的副本改上传文件名，不改用户原文件。 */ () =>
  selectedFiles.value.map(/* 续传、分块和普通上传共享同一目标路径与时间戳。 */ (file, index) => {
    const path = keepBoth.value && checkItems.value[index]?.suggestedPath
    if (!path) return file
    const copy = new File([file], path.split("/").pop()!, { type: file.type, lastModified: file.lastModified })
    Object.defineProperty(copy, "webkitRelativePath", { value: path })
    return copy
  }))
const canSubmit = computed(() =>
  selectedFiles.value.length > 0 && !checking.value && (!hasConflict.value || keepBoth.value) &&
  hasDefaultImportPath.value &&
  targetStorageReady.value &&
  !busy.value,
)
const targetStorageUnavailableMessage = computed(() => {
  const status = targetStorageStatus.value
  if (!status || status.canImport !== false) return ""
  return status.message?.trim() || t("import.storageUnavailable")
})
const progressValue = computed(() => {
  if (!busy.value) return selectedFiles.value.length > 0 ? 100 : 0
  return uploadProgress.value?.percent ?? 0
})
const triggerProgressDashOffset = computed(() => {
  const clamped = Math.min(100, Math.max(0, progressValue.value))
  return String(100 - clamped)
})

const matchedResumeSession = computed<ResumableMovieImportSession | null>(() => {
  if (!selectedFiles.value.length) return null
  const fingerprints = uploadFiles.value.map((file) => ({
    relativePath: relativePathForFile(file),
    size: file.size,
    lastModified: file.lastModified,
  }))
  for (const session of resumableSessions.value) {
    if (matchesMovieImportUploadFiles(session.files, fingerprints)) return session
  }
  return null
})

watch(open, (next) => {
  if (next) {
    importError.value = ""
    abandonConfirmId.value = ""
    void libraryService.refreshSettings().then(() => {
      const id = defaultImportPathId.value
      if (id) {
        void libraryService.checkLibraryPathStorageStatus([id])
      }
    })
    void refreshResumableSessions()
  }
}, { immediate: true })

async function refreshResumableSessions() {
  try {
    resumableSessions.value = await libraryService.listResumableMovieImports()
  } catch {
    // 列表加载失败不阻塞导入主流程
    resumableSessions.value = []
  }
}

function sessionPercent(session: ResumableMovieImportSession): number {
  if (session.totalBytes <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((session.bytesReceived / session.totalBytes) * 100)))
}

function formatSessionExpiry(session: ResumableMovieImportSession): string {
  const expiresAtMs = session.expiresAt ? Date.parse(session.expiresAt) : Number.NaN
  if (!Number.isFinite(expiresAtMs)) return ""
  const remainingMs = expiresAtMs - Date.now()
  if (remainingMs <= 0) return t("import.resumableExpiresMinutes", { minutes: 0 })
  const hours = Math.floor(remainingMs / 3_600_000)
  if (hours >= 1) return t("import.resumableExpiresHours", { hours })
  const minutes = Math.max(1, Math.ceil(remainingMs / 60_000))
  return t("import.resumableExpiresMinutes", { minutes })
}

async function finishCommit(session: ResumableMovieImportSession) {
  if (busy.value) return
  busy.value = true
  importError.value = ""
  try {
    const task = await libraryService.importMovies([], { resumeUploadId: session.uploadId })
    if (task?.taskId) taskTracker.start(task.taskId)
    emit("completed")
    open.value = false
  } catch (err) {
    importError.value = errorMessage(err)
    await refreshResumableSessions()
  } finally {
    busy.value = false
  }
}

async function abandonSession(session: ResumableMovieImportSession) {
  if (busy.value || abandonBusyId.value) return
  if (abandonConfirmId.value !== session.uploadId) {
    abandonConfirmId.value = session.uploadId
    return
  }
  abandonConfirmId.value = ""
  abandonBusyId.value = session.uploadId
  try {
    await libraryService.abandonMovieImportUpload(session.uploadId)
    resumableSessions.value = resumableSessions.value.filter(
      (item) => item.uploadId !== session.uploadId,
    )
  } catch (err) {
    pushAppToast(errorMessage(err), { variant: "destructive", durationMs: 6500 })
  } finally {
    abandonBusyId.value = ""
  }
}

function fileExtension(name: string): string {
  const idx = name.lastIndexOf(".")
  return idx >= 0 ? name.slice(idx).toLowerCase() : ""
}

function isVideoFile(file: File): boolean {
  return videoExtensions.has(fileExtension(relativePathForFile(file)))
}

/** 精确番号可追加文件，近似番号仍需核对。兼容旧版查重响应。 */
function importHint(item?: ImportMovieCodeCheckItemDTO) {
  if (!item?.matches.length) return ""
  if (!item.matches.some(/* 不能把相似番号当作已有作品。 */ match => match.matchKind === "exact")) return t("ltx.similar")
  if (item.ltxAuto !== undefined) return t(item.fileStatus === "new-part" ? "import.newPart" : "ltx.append")
  return t(item.fileStatus === "new-part" ? "import.newPart" : item.fileStatus === "part-exists" ? "import.partExists" : "import.alreadyImported")
}

async function refreshCodeCheck(files: File[]) {
  const seq = ++codeCheckSeq
  keepBoth.value = false
  checkItems.value = []
  checking.value = files.length > 0
  if (files.length === 0) {
    checkItems.value = []
    return
  }
  try {
    const result = await libraryService.checkImportMovieCodes(
      files.map((file) => relativePathForFile(file)),
    )
    if (seq !== codeCheckSeq) return
    checkItems.value = result.items
  } catch {
    if (seq !== codeCheckSeq) return
    checkItems.value = []
  } finally {
    if (seq === codeCheckSeq) checking.value = false
  }
}

function addFiles(files: File[]) {
  importError.value = ""
  const next = [...selectedFiles.value]
  const seen = new Set(next)
  let skipped = 0
  for (const file of files) {
    if (!isVideoFile(file) || seen.has(file)) {
      skipped += 1
      continue
    }
    seen.add(file)
    next.push(file)
  }
  selectedFiles.value = next
  skippedCount.value = skipped
  void refreshCodeCheck(next)
}

function clearSelection() {
  selectedFiles.value = []
  skippedCount.value = 0
  uploadProgress.value = null
  importError.value = ""
  checkItems.value = []
  codeCheckSeq += 1
  checking.value = false
  keepBoth.value = false
}

function removeFile(index: number) {
  const file = selectedFiles.value[index]
  selectedFiles.value = selectedFiles.value.filter((_, i) => i !== index)
  if (!file) return
  void refreshCodeCheck(selectedFiles.value)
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
    await libraryService.checkLibraryPathStorageStatus([id])
    if (!targetStorageReady.value) {
      importError.value = targetStorageUnavailableMessage.value || t("import.storageUnavailable")
      pushAppToast(importError.value, {
        variant: "warning",
        durationMs: 6500,
        notification: {
          messageId: "MSG-0010",
          type: "storage",
          title: t("notificationCenter.titles.storageOffline"),
          source: { route: "/settings?section=library", libraryPathId: id },
        },
      })
      return
    }
  }
  importError.value = ""
  busy.value = true
  const resumeSession = matchedResumeSession.value
  if (resumeSession) {
    uploadProgress.value = {
      loaded: resumeSession.bytesReceived,
      total: resumeSession.totalBytes,
      percent: sessionPercent(resumeSession),
    }
  } else {
    uploadProgress.value = null
  }
  try {
    const task = await libraryService.importMovies(uploadFiles.value, {
      onUploadProgress(progress) {
        uploadProgress.value = progress
      },
      resumeUploadId: resumeSession?.uploadId,
    })
    if (task?.taskId) {
      taskTracker.start(task.taskId)
    }
    if (resumeSession) {
      resumableSessions.value = resumableSessions.value.filter(
        (item) => item.uploadId !== resumeSession.uploadId,
      )
    }
    pushAppToast(t("import.queuedToast"), { variant: "success", durationMs: 2600 })
    clearSelection()
    emit("completed")
    open.value = false
  } catch (err) {
    importError.value = errorMessage(err)
    pushAppToast(importError.value, { variant: "destructive", durationMs: 6500 })
    // 失败后核对一次会话状态：终态会话会被服务层从账本剔除
    void refreshResumableSessions()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <component :is="props.embedded ? 'div' : Dialog" v-model:open="open">
    <DialogTrigger v-if="!props.embedded" as-child>
      <Button
        data-import-trigger
        type="button"
        variant="ghost"
        class="min-h-11 rounded-full text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:min-h-9"
        :aria-label="t('import.trigger')"
      >
        <svg
          v-if="busy"
          data-import-trigger-progress
          data-icon="inline-start"
          class="size-4 -rotate-90 text-foreground"
          viewBox="0 0 36 36"
          role="progressbar"
          :aria-valuenow="progressValue"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="t('import.importing')"
        >
          <circle
            class="text-foreground/35"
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
        <FilePlus2 v-else data-icon="inline-start" />
        {{ t("import.trigger") }}
      </Button>
    </DialogTrigger>

    <component :is="props.embedded ? 'div' : DialogContent" :class="props.embedded ? 'min-w-0' : 'max-h-[calc(100dvh-2rem)] min-w-0 overflow-y-auto rounded-3xl border-border/50 sm:max-w-2xl'">
      <DialogHeader v-if="!props.embedded">
        <DialogTitle>{{ t("import.dialogTitle") }}</DialogTitle>
        <DialogDescription>
          {{ t("import.dialogDescription") }}
        </DialogDescription>
      </DialogHeader>

      <MediaImportPanel
        kind="movie"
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
      >
        <template #beforeDrop>
          <div
            v-if="resumableSessions.length"
            data-import-resumable
            class="flex flex-col gap-2 rounded-xl border border-border/70 bg-muted/25 px-3 py-2.5"
          >
            <span class="text-xs font-medium text-muted-foreground">
              {{ t("import.resumableTitle") }}
            </span>
            <div
              v-for="session in resumableSessions"
              :key="session.uploadId"
              data-import-resumable-item
              class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border/50 bg-background/60 px-2.5 py-2"
            >
              <div class="flex min-w-0 flex-col gap-0.5">
                <span class="truncate text-sm">
                  {{ t("import.resumableSummary", {
                    count: session.files.length,
                    size: formatImportBytes(session.totalBytes),
                  }) }}
                </span>
                <span class="text-xs text-muted-foreground">
                  {{ t("import.resumableProgress", { percent: sessionPercent(session) }) }}
                  <template v-if="formatSessionExpiry(session)"> · {{ formatSessionExpiry(session) }}</template>
                </span>
              </div>
              <Button v-if="session.committing" type="button" size="sm" :disabled="busy" data-import-finish-commit @click="finishCommit(session)">
                {{ t("import.finishCommit") }}
              </Button>
              <Button
                v-else
                type="button"
                variant="ghost"
                size="sm"
                class="h-8 shrink-0 rounded-lg px-2 text-xs text-muted-foreground hover:text-destructive"
                :disabled="busy || abandonBusyId === session.uploadId"
                :data-import-resumable-abandon="session.uploadId"
                @click="abandonSession(session)"
              >
                {{ abandonConfirmId === session.uploadId
                  ? t("import.abandonConfirm")
                  : t("import.abandon") }}
              </Button>
            </div>
            <p v-if="resumableSessions.some(session => !session.committing)" class="text-xs text-muted-foreground">
              {{ t("import.resumableHint") }}
            </p>
          </div>
        </template>
        <template #selectionOptions>
          <label v-if="hasConflict" class="flex items-center gap-2 text-sm">
            <Checkbox v-model="keepBoth" data-import-keep-both :disabled="busy" />
            <span>{{ t("ltx.keepBoth") }} · {{ t("ltx.keepHint") }}</span>
          </label>
        </template>
        <template #fileDetails="{ file, index }">
          <Badge v-if="checkItems[index]?.ltxAuto ?? isLtxFilename(file.name)" variant="secondary" class="max-w-full whitespace-normal wrap-anywhere">LTX</Badge>
          <Badge v-if="checkItems[index]?.matches.length" data-import-already-imported variant="outline" class="max-w-full whitespace-normal wrap-anywhere">
            {{ importHint(checkItems[index]) }}
          </Badge>
          <span v-if="checkItems[index]?.suggestedPath" class="w-full break-all text-xs text-muted-foreground">→ {{ checkItems[index]?.suggestedPath }}</span>
        </template>
        <template #afterSelection>
          <p
            v-if="matchedResumeSession"
            data-import-resume-match
            class="rounded-lg border border-border/70 bg-muted/40 px-3 py-2 text-xs text-foreground"
          >
            {{ t("import.resumableMatched", { percent: sessionPercent(matchedResumeSession) }) }}
          </p>
        </template>
      </MediaImportPanel>
    </component>
  </component>
</template>
