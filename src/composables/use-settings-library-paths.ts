import { computed, nextTick, ref, watch } from "vue"
import { HttpClientError } from "@/api/http-client"
import type { LibraryPathStorageStatusDTO } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { triggerDownloadBlob } from "@/lib/curated-frames/export-file"
import { buildMovieCsvBlob, buildMovieCsvFilename } from "@/lib/movie-csv-export"
import { isAbsoluteLibraryPath } from "@/lib/path-validation"
import { pickLibraryDirectory } from "@/lib/pick-directory"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UseSettingsLibraryPathsOptions {
  libraryService: Pick<
    LibraryService,
    | "libraryPaths"
    | "libraryPathStorageStatuses"
    | "defaultImportLibraryPathId"
    | "addLibraryPath"
    | "updateLibraryPathTitle"
    | "removeLibraryPath"
    | "checkLibraryPathStorageStatus"
    | "rebindLibraryPathStorage"
    | "scanLibraryPaths"
    | "revealLibraryPathInFileManager"
    | "listMoviesForExport"
  >
  scanTaskTracker: {
    start: (
      taskId: string,
      opts?: { hideProgressDock?: boolean; notifyScanStart?: boolean },
    ) => void
  }
  t: (key: string, params?: Record<string, unknown>) => string
  withPreservedScroll: <T>(fn: () => Promise<T>) => Promise<T>
}

export function useSettingsLibraryPaths(options: UseSettingsLibraryPathsOptions) {
  /** Plain object services don't unwrap nested ComputedRefs in templates */
  const libraryPathsList = computed(() => options.libraryService.libraryPaths.value)
  const libraryPathStorageStatuses = computed(() => options.libraryService.libraryPathStorageStatuses.value)
  const defaultImportLibraryPathId = computed(() => options.libraryService.defaultImportLibraryPathId.value)

  const addPathDialogOpen = ref(false)
  const removePathDialogOpen = ref(false)
  const removePathPending = ref<{ id: string; title: string; path: string } | null>(null)
  const removePathBusy = ref(false)
  const newPath = ref("")
  const newPathTitle = ref("")
  const addBusy = ref(false)
  const scanPathBusy = ref<string | null>(null)
  const revealPathBusy = ref<string | null>(null)
  const fullScanBusy = ref(false)
  const pathAddError = ref("")
  const directoryHint = ref("")
  const pickDirectoryBusy = ref(false)
  const editingLibraryPathId = ref<string | null>(null)
  const editLibraryTitleDraft = ref("")
  const editTitleBusy = ref(false)
  const editTitleError = ref("")
  const scanFeedbackError = ref("")
  const storageStatusBusy = ref(false)
  const storageStatusError = ref("")
  const storageBindingBusy = ref<string | null>(null)
  const movieCsvExportBusy = ref(false)
  const movieCsvExportError = ref("")

  const canSaveNewPath = computed(() => {
    const trimmed = newPath.value.trim()
    return trimmed.length > 0 && isAbsoluteLibraryPath(trimmed)
  })

  /** 选文件夹后的说明与「保存」状态合并为一条，避免重复段落 */
  const directoryHintDisplay = computed(() => {
    const h = directoryHint.value.trim()
    if (!h) return ""
    if (!canSaveNewPath.value) {
      return `${h}\n\n${options.t("settings.pickFolderHintSaveSuffix")}`
    }
    return h
  })

  watch(addPathDialogOpen, (open) => {
    if (!open) {
      newPath.value = ""
      newPathTitle.value = ""
      pathAddError.value = ""
      directoryHint.value = ""
    }
  })

  function clearPathAddError() {
    pathAddError.value = ""
  }

  function startEditLibraryTitle(path: { id: string; title: string }) {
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
      await options.withPreservedScroll(async () => {
        editTitleBusy.value = true
        try {
          await options.libraryService.updateLibraryPathTitle(id, editLibraryTitleDraft.value)
          cancelEditLibraryTitle()
        } finally {
          editTitleBusy.value = false
        }
      })
    } catch (err) {
      console.error("[settings] update library title failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        editTitleError.value = err.apiError.message
      } else {
        editTitleError.value = options.t("settings.errSaveTitle")
      }
    }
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
        document.getElementById("new-lib-path")?.focus()
        return
      }
      if (outcome.status === "unsupported") {
        directoryHint.value = options.t("settings.errPickUnsupported")
      }
    } finally {
      pickDirectoryBusy.value = false
    }
  }

  async function submitAddPath() {
    pathAddError.value = ""
    const trimmed = newPath.value.trim()
    if (!isAbsoluteLibraryPath(trimmed)) {
      pathAddError.value = options.t("settings.errAbsoluteRequired")
      return
    }
    try {
      await options.withPreservedScroll(async () => {
        addBusy.value = true
        try {
          const scanTask = await options.libraryService.addLibraryPath(
            newPath.value,
            newPathTitle.value || undefined,
          )
          if (scanTask?.taskId) {
            options.scanTaskTracker.start(scanTask.taskId)
          }
          newPath.value = ""
          newPathTitle.value = ""
          addPathDialogOpen.value = false
        } finally {
          addBusy.value = false
        }
      })
    } catch (err) {
      console.error("[settings] add library path failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        pathAddError.value = err.apiError.message
      }
    }
  }

  function openRemovePathConfirm(entry: { id: string; title: string; path: string }) {
    removePathPending.value = entry
    removePathDialogOpen.value = true
  }

  watch(removePathDialogOpen, (open) => {
    if (!open) {
      removePathPending.value = null
      removePathBusy.value = false
    }
  })

  async function confirmRemoveLibraryPath() {
    const pending = removePathPending.value
    if (!pending) {
      return
    }
    removePathBusy.value = true
    try {
      await options.withPreservedScroll(() => options.libraryService.removeLibraryPath(pending.id))
      if (editingLibraryPathId.value === pending.id) {
        editingLibraryPathId.value = null
      }
      removePathDialogOpen.value = false
    } catch (err) {
      console.error("[settings] remove library path failed", err)
      const message =
        err instanceof HttpClientError && err.apiError?.message
          ? err.apiError.message
          : err instanceof Error && err.message.trim()
            ? err.message
            : options.t("settings.removePathFailed")
      pushAppToast(message, { variant: "destructive" })
    } finally {
      removePathBusy.value = false
    }
  }

  function storageStatusForPath(path: string): LibraryPathStorageStatusDTO | undefined {
    return libraryPathStorageStatuses.value.find((status) => status.path === path)
  }

  function abnormalStorageStatuses(): LibraryPathStorageStatusDTO[] {
    return libraryPathStorageStatuses.value.filter((status) => status.status !== "online")
  }

  function storageBlockedMessage(status: LibraryPathStorageStatusDTO): string {
    return status.message?.trim() || options.t("settings.storageStatusActionBlocked")
  }

  function notifyStorageBlocked(status: LibraryPathStorageStatusDTO) {
    const message = storageBlockedMessage(status)
    scanFeedbackError.value = message
    pushAppToast(message, {
      variant: "warning",
      durationMs: 6500,
      notification: {
        messageId: "MSG-0010",
        type: "storage",
        title: options.t("notificationCenter.titles.storageOffline"),
        source: {
          route: "/settings?section=library",
          libraryPathId: status.libraryPathId,
        },
      },
    })
  }

  async function checkLibraryStorageStatus(ids?: string[]) {
    storageStatusError.value = ""
    storageStatusBusy.value = true
    try {
      await options.libraryService.checkLibraryPathStorageStatus(ids)
    } catch (err) {
      console.error("[settings] check library path storage status failed", err)
      storageStatusError.value =
        err instanceof HttpClientError && err.apiError?.message
          ? err.apiError.message
          : err instanceof Error && err.message.trim()
            ? err.message
            : options.t("settings.storageStatusCheckFailed")
    } finally {
      storageStatusBusy.value = false
    }
  }

  async function exportMovieLibraryCsv() {
    if (movieCsvExportBusy.value) return
    movieCsvExportError.value = ""
    movieCsvExportBusy.value = true
    try {
      const movies = await options.libraryService.listMoviesForExport()
      const blob = buildMovieCsvBlob(movies)
      triggerDownloadBlob(blob, buildMovieCsvFilename())
      pushAppToast(options.t("settings.movieCsvExportSuccess", { count: movies.length }), {
        variant: "success",
        durationMs: 3200,
      })
    } catch (err) {
      console.error("[settings] export movie csv failed", err)
      movieCsvExportError.value =
        err instanceof HttpClientError && err.apiError?.message
          ? err.apiError.message
          : options.t("settings.movieCsvExportFailed")
    } finally {
      movieCsvExportBusy.value = false
    }
  }

  async function rebindLibraryPathStorage(path: { id: string }) {
    storageStatusError.value = ""
    storageBindingBusy.value = path.id
    try {
      await options.libraryService.rebindLibraryPathStorage(path.id)
      pushAppToast(options.t("settings.storageStatusRebindSuccess"), {
        variant: "success",
        durationMs: 3200,
      })
    } catch (err) {
      console.error("[settings] rebind library path storage failed", err)
      storageStatusError.value =
        err instanceof HttpClientError && err.apiError?.message
          ? err.apiError.message
          : err instanceof Error && err.message.trim()
            ? err.message
            : options.t("settings.storageStatusRebindFailed")
    } finally {
      storageBindingBusy.value = null
    }
  }

  async function rescanPath(path: string) {
    scanFeedbackError.value = ""
    const status = storageStatusForPath(path)
    if (status && !status.canRescan) {
      notifyStorageBlocked(status)
      return
    }
    try {
      await options.withPreservedScroll(async () => {
        scanPathBusy.value = path
        try {
          const task = await options.libraryService.scanLibraryPaths([path])
          if (task?.taskId) {
            options.scanTaskTracker.start(task.taskId, {
              hideProgressDock: true,
              notifyScanStart: true,
            })
          }
        } finally {
          scanPathBusy.value = null
        }
      })
    } catch (err) {
      console.error("[settings] rescan path failed", err)
      if (err instanceof HttpClientError && err.status === 409) {
        scanFeedbackError.value = options.t("settings.errScanConflict")
      } else if (err instanceof HttpClientError && err.apiError?.message) {
        scanFeedbackError.value = err.apiError.message
      } else {
        scanFeedbackError.value = options.t("settings.errScanStart")
      }
    }
  }

  async function revealLibraryPath(path: { id: string; title: string }) {
    scanFeedbackError.value = ""
    revealPathBusy.value = path.id
    try {
      await options.libraryService.revealLibraryPathInFileManager(path.id)
      pushAppToast(options.t("detail.revealSuccess"), {
        variant: "success",
        durationMs: 2400,
      })
    } catch (err) {
      console.error("[settings] reveal library path failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        scanFeedbackError.value = err.apiError.message
      } else if (err instanceof Error && err.message === "MOCK_REVEAL_NOT_SUPPORTED") {
        scanFeedbackError.value = options.t("detail.revealMockMode")
      } else {
        scanFeedbackError.value = options.t("detail.revealFailGeneric")
      }
    } finally {
      revealPathBusy.value = null
    }
  }

  async function runFullScan() {
    scanFeedbackError.value = ""
    try {
      try {
        await options.libraryService.checkLibraryPathStorageStatus()
        const blocked = abnormalStorageStatuses().find((status) => !status.canRescan)
        if (blocked) {
          notifyStorageBlocked(blocked)
          return
        }
      } catch (err) {
        console.warn("[settings] storage status check before full scan failed", err)
      }
      await options.withPreservedScroll(async () => {
        fullScanBusy.value = true
        try {
          const task = await options.libraryService.scanLibraryPaths()
          if (task?.taskId) {
            options.scanTaskTracker.start(task.taskId, {
              hideProgressDock: true,
              notifyScanStart: true,
            })
          }
        } finally {
          fullScanBusy.value = false
        }
      })
    } catch (err) {
      console.error("[settings] full scan failed", err)
      if (err instanceof HttpClientError && err.status === 409) {
        scanFeedbackError.value = options.t("settings.errScanConflict")
      } else if (err instanceof HttpClientError && err.apiError?.message) {
        scanFeedbackError.value = err.apiError.message
      } else {
        scanFeedbackError.value = options.t("settings.errScanStart")
      }
    }
  }

  return {
    libraryPathsList,
    libraryPathStorageStatuses,
    defaultImportLibraryPathId,
    addPathDialogOpen,
    removePathDialogOpen,
    removePathPending,
    removePathBusy,
    newPath,
    newPathTitle,
    addBusy,
    scanPathBusy,
    revealPathBusy,
    fullScanBusy,
    pathAddError,
    directoryHint,
    pickDirectoryBusy,
    editingLibraryPathId,
    editLibraryTitleDraft,
    editTitleBusy,
    editTitleError,
    scanFeedbackError,
    storageStatusBusy,
    storageStatusError,
    storageBindingBusy,
    movieCsvExportBusy,
    movieCsvExportError,
    canSaveNewPath,
    directoryHintDisplay,
    clearPathAddError,
    startEditLibraryTitle,
    cancelEditLibraryTitle,
    saveLibraryPathTitle,
    browseForDirectory,
    submitAddPath,
    openRemovePathConfirm,
    confirmRemoveLibraryPath,
    checkLibraryStorageStatus,
    exportMovieLibraryCsv,
    rebindLibraryPathStorage,
    rescanPath,
    revealLibraryPath,
    runFullScan,
  }
}
