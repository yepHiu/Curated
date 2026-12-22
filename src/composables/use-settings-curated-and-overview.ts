import { computed, ref, watch, type Ref } from "vue"
import { HttpClientError } from "@/api/http-client"
import type { CuratedFrameExportFormat, CuratedFrameExportMode, HealthDTO } from "@/api/types"
import type { CuratedFrameSaveMode } from "@/domain/curated-frame/types"
import { formatAboutBackendVersion } from "@/lib/about-version"
import {
  getStoredDirectoryHandle,
  setStoredDirectoryHandle,
  supportsFileSystemAccess,
} from "@/lib/curated-frames/db"
import {
  getCuratedCaptureFeedbackSoundEnabled,
  getCuratedCaptureKeyCode,
  getCuratedFrameSaveMode,
  setCuratedCaptureFeedbackSoundEnabled,
  setCuratedFrameSaveMode,
} from "@/lib/curated-frames/settings-storage"
import { listDailyWatchTime, watchTimeRevision } from "@/lib/playback-watch-time-storage"
import { formatCuratedCaptureKeyLabel } from "@/lib/player-shortcuts"
import type { SettingsSectionSlug } from "@/lib/settings-nav"
import { createEmptyDailyWatchTimeSummary, type DailyWatchTimeSummary } from "@/lib/watch-time-heatmap"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UseSettingsCuratedAndOverviewOptions {
  libraryService: Pick<
    LibraryService,
    | "health"
    | "libraryStats"
    | "curatedFrameExportFormat"
    | "curatedFrameExportMode"
    | "setCuratedFrameExportFormat"
    | "setCuratedFrameExportMode"
  >
  activeSlug: Ref<SettingsSectionSlug>
  useWebApi: boolean
  t: (key: string, params?: Record<string, unknown>) => string
  withPreservedScroll: <T>(fn: () => Promise<T>) => Promise<T>
}

export function useSettingsCuratedAndOverview(options: UseSettingsCuratedAndOverviewOptions) {
  const curatedCaptureShortcutLabel = computed(() =>
    formatCuratedCaptureKeyLabel(getCuratedCaptureKeyCode()),
  )
  const curatedFrameExportFormat = computed(() => options.libraryService.curatedFrameExportFormat.value)
  const curatedFrameExportMode = computed(() => options.libraryService.curatedFrameExportMode.value)
  const curatedExportFormatOptions = computed(
    (): { value: CuratedFrameExportFormat; label: string }[] => [
      { value: "jpg", label: "JPG" },
      { value: "webp", label: "WebP" },
      { value: "png", label: "PNG" },
    ],
  )
  const curatedDirectorySupported = computed(() => supportsFileSystemAccess())
  const curatedExportFormatSaving = ref(false)
  const curatedExportFormatError = ref("")

  /** 萃取帧：保存策略 */
  const curatedSaveMode = ref<CuratedFrameSaveMode>("app")
  const curatedCaptureFeedbackSoundEnabled = ref(true)
  const curatedExportDirLabel = ref("")
  const curatedExportPickBusy = ref(false)
  const curatedExportError = ref("")

  async function refreshCuratedExportDirLabel() {
    try {
      const h = await getStoredDirectoryHandle()
      curatedExportDirLabel.value = h?.name ?? ""
    } catch {
      curatedExportDirLabel.value = ""
    }
  }

  function initCuratedLocalPreferences() {
    let mode = getCuratedFrameSaveMode()
    if (mode === "directory" && !supportsFileSystemAccess()) {
      mode = "app"
      setCuratedFrameSaveMode(mode)
    }
    curatedSaveMode.value = mode
    curatedCaptureFeedbackSoundEnabled.value = getCuratedCaptureFeedbackSoundEnabled()
    void refreshCuratedExportDirLabel()
  }

  watch(curatedSaveMode, (mode) => {
    setCuratedFrameSaveMode(mode)
  })

  watch(curatedCaptureFeedbackSoundEnabled, (enabled) => {
    setCuratedCaptureFeedbackSoundEnabled(enabled)
  })

  async function pickCuratedExportDirectory() {
    curatedExportError.value = ""
    if (!supportsFileSystemAccess()) {
      curatedExportError.value = options.t("settings.curatedExportNoApi")
      return
    }
    curatedExportPickBusy.value = true
    try {
      const handle = await window.showDirectoryPicker!({ mode: "readwrite" })
      await setStoredDirectoryHandle(handle)
      curatedExportDirLabel.value = handle.name
    } catch (err) {
      if (err instanceof DOMException && err.name === "AbortError") {
        return
      }
      console.error("[settings] curated export directory pick failed", err)
      curatedExportError.value =
        err instanceof DOMException && err.name === "NotAllowedError"
          ? options.t("settings.curatedExportDenied")
          : options.t("settings.curatedExportFail")
    } finally {
      curatedExportPickBusy.value = false
    }
  }

  async function clearCuratedExportDirectory() {
    curatedExportError.value = ""
    try {
      await setStoredDirectoryHandle(null)
      curatedExportDirLabel.value = ""
    } catch (err) {
      console.error("[settings] clear curated export directory failed", err)
      curatedExportError.value = options.t("settings.curatedExportClearFail")
    }
  }

  async function onCuratedExportFormatChange(next: CuratedFrameExportFormat) {
    if (next === curatedFrameExportFormat.value) return
    curatedExportFormatError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        curatedExportFormatSaving.value = true
        try {
          await options.libraryService.setCuratedFrameExportFormat(next)
        } finally {
          curatedExportFormatSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] curated export format change failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        curatedExportFormatError.value = err.apiError.message
      } else {
        curatedExportFormatError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  function onCuratedExportFormatSelect(next: unknown) {
    if (next !== "jpg" && next !== "webp" && next !== "png") return
    void onCuratedExportFormatChange(next)
  }

  async function onCuratedExportModeChange(next: CuratedFrameExportMode) {
    if (next === curatedFrameExportMode.value) return
    curatedExportFormatError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        curatedExportFormatSaving.value = true
        try {
          await options.libraryService.setCuratedFrameExportMode(next)
        } finally {
          curatedExportFormatSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] curated export mode change failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        curatedExportFormatError.value = err.apiError.message
      } else {
        curatedExportFormatError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  function onCuratedExportModeSelect(next: unknown) {
    if (next !== "raw" && next !== "watermarked") return
    void onCuratedExportModeChange(next)
  }

  const aboutHealth = ref<HealthDTO | null>(null)
  const aboutHealthLoading = ref(false)
  const aboutHealthError = ref("")
  const aboutHealthLoaded = ref(false)

  const aboutBackendVersionDisplay = computed(() => {
    if (!options.useWebApi) {
      return options.t("settings.aboutVersionMock")
    }
    if (aboutHealthLoading.value) {
      return options.t("settings.aboutVersionLoading")
    }
    if (aboutHealthError.value) {
      return aboutHealthError.value
    }
    if (aboutHealth.value) {
      return formatAboutBackendVersion(aboutHealth.value)
    }
    return "—"
  })

  const aboutBackendVersionStatus = computed<"default" | "loading" | "error">(() => {
    if (aboutHealthError.value) {
      return "error"
    }
    if (aboutHealthLoading.value) {
      return "loading"
    }
    return "default"
  })

  async function loadAboutHealth() {
    if (!options.useWebApi) return
    aboutHealthLoading.value = true
    aboutHealthError.value = ""
    try {
      aboutHealth.value = await options.libraryService.health()
    } catch (err) {
      aboutHealth.value = null
      if (err instanceof HttpClientError && err.apiError?.message) {
        aboutHealthError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        aboutHealthError.value = err.message
      } else {
        aboutHealthError.value = options.t("settings.aboutVersionFetchFailed")
      }
    } finally {
      aboutHealthLoading.value = false
    }
  }

  async function ensureAboutHealthLoaded() {
    if (!options.useWebApi || aboutHealthLoaded.value || aboutHealthLoading.value) {
      return
    }
    aboutHealthLoaded.value = true
    await loadAboutHealth()
  }

  const dashboardStats = computed(() => options.libraryService.libraryStats.value)
  const watchTimeSummary = ref<DailyWatchTimeSummary>(createEmptyDailyWatchTimeSummary())
  const watchTimeLoading = ref(false)
  const watchTimeError = ref("")
  let watchTimeLoadSeq = 0

  async function loadWatchTimeSummary() {
    const seq = ++watchTimeLoadSeq
    watchTimeLoading.value = true
    watchTimeError.value = ""
    try {
      const summary = await listDailyWatchTime()
      if (seq !== watchTimeLoadSeq) return
      watchTimeSummary.value = summary
    } catch (err) {
      console.error("[settings] load watch time summary failed", err)
      if (seq !== watchTimeLoadSeq) return
      watchTimeError.value = options.t("settings.watchTimeError")
    } finally {
      if (seq === watchTimeLoadSeq) {
        watchTimeLoading.value = false
      }
    }
  }

  watch(watchTimeRevision, () => {
    if (options.activeSlug.value === "overview") {
      void loadWatchTimeSummary()
    }
  })

  return {
    curatedCaptureShortcutLabel,
    curatedFrameExportFormat,
    curatedFrameExportMode,
    curatedExportFormatOptions,
    curatedDirectorySupported,
    curatedExportFormatSaving,
    curatedExportFormatError,
    curatedSaveMode,
    curatedCaptureFeedbackSoundEnabled,
    curatedExportDirLabel,
    curatedExportPickBusy,
    curatedExportError,
    initCuratedLocalPreferences,
    pickCuratedExportDirectory,
    clearCuratedExportDirectory,
    onCuratedExportFormatSelect,
    onCuratedExportModeSelect,
    aboutHealth,
    aboutHealthLoading,
    aboutHealthError,
    aboutBackendVersionDisplay,
    aboutBackendVersionStatus,
    loadAboutHealth,
    ensureAboutHealthLoaded,
    dashboardStats,
    watchTimeSummary,
    watchTimeLoading,
    watchTimeError,
    loadWatchTimeSummary,
  }
}
