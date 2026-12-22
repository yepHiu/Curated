import { computed, ref, type ComputedRef } from "vue"
import { HttpClientError } from "@/api/http-client"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UseSettingsGeneralTogglesOptions {
  libraryService: Pick<
    LibraryService,
    | "organizeLibrary"
    | "autoLibraryWatch"
    | "autoActorProfileScrape"
    | "autoDownloadUpdates"
    | "launchAtLogin"
    | "launchAtLoginSupported"
    | "setOrganizeLibrary"
    | "setAutoLibraryWatch"
    | "setAutoActorProfileScrape"
    | "setAutoDownloadUpdates"
    | "setLaunchAtLogin"
    | "setDefaultImportLibraryPathId"
  >
  defaultImportLibraryPathId: ComputedRef<string>
  useWebApi: boolean
  t: (key: string, params?: Record<string, unknown>) => string
  withPreservedScroll: <T>(fn: () => Promise<T>) => Promise<T>
}

export function useSettingsGeneralToggles(options: UseSettingsGeneralTogglesOptions) {
  /** 后台保存中：仅作轻提示，不禁用开关以免打断动画、体感卡顿 */
  const organizeLibrary = computed(() => options.libraryService.organizeLibrary.value)
  const organizeLibrarySaving = ref(false)
  const organizeLibraryError = ref("")

  const autoLibraryWatch = computed(() => options.libraryService.autoLibraryWatch.value)
  const autoLibraryWatchSaving = ref(false)
  const autoLibraryWatchError = ref("")

  const autoActorProfileScrape = computed(() => options.libraryService.autoActorProfileScrape.value)
  const autoActorProfileScrapeSaving = ref(false)
  const autoActorProfileScrapeError = ref("")

  const autoDownloadUpdates = computed(() => options.libraryService.autoDownloadUpdates.value)
  const autoDownloadUpdatesSaving = ref(false)
  const autoDownloadUpdatesError = ref("")

  const launchAtLogin = computed(() => options.libraryService.launchAtLogin.value)
  const launchAtLoginSupported = computed(() => options.libraryService.launchAtLoginSupported.value)
  const launchAtLoginDisabled = computed(
    () => !options.useWebApi || (!launchAtLoginSupported.value && !launchAtLogin.value),
  )
  const launchAtLoginSaving = ref(false)
  const launchAtLoginError = ref("")

  const defaultImportPathSaving = ref(false)
  const defaultImportPathError = ref("")

  async function onOrganizeLibraryChange(next: boolean) {
    organizeLibraryError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        organizeLibrarySaving.value = true
        try {
          await options.libraryService.setOrganizeLibrary(next)
        } finally {
          organizeLibrarySaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] organize library toggle failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        organizeLibraryError.value = err.apiError.message
      } else {
        organizeLibraryError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onDefaultImportLibraryPathChange(next: string) {
    if (defaultImportPathSaving.value || !next || next === options.defaultImportLibraryPathId.value) return
    defaultImportPathError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        defaultImportPathSaving.value = true
        try {
          await options.libraryService.setDefaultImportLibraryPathId(next)
        } finally {
          defaultImportPathSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] default import library path change failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        defaultImportPathError.value = err.apiError.message
      } else {
        defaultImportPathError.value = options.t("settings.defaultImportPathSaveError")
      }
    }
  }

  async function onAutoLibraryWatchChange(next: boolean) {
    autoLibraryWatchError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        autoLibraryWatchSaving.value = true
        try {
          await options.libraryService.setAutoLibraryWatch(next)
        } finally {
          autoLibraryWatchSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] auto library watch toggle failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        autoLibraryWatchError.value = err.apiError.message
      } else {
        autoLibraryWatchError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onAutoActorProfileScrapeChange(next: boolean) {
    autoActorProfileScrapeError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        autoActorProfileScrapeSaving.value = true
        try {
          await options.libraryService.setAutoActorProfileScrape(next)
        } finally {
          autoActorProfileScrapeSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] auto actor profile scrape toggle failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        autoActorProfileScrapeError.value = err.apiError.message
      } else {
        autoActorProfileScrapeError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onAutoDownloadUpdatesChange(next: boolean) {
    autoDownloadUpdatesError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        autoDownloadUpdatesSaving.value = true
        try {
          await options.libraryService.setAutoDownloadUpdates(next)
        } finally {
          autoDownloadUpdatesSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] auto download updates toggle failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        autoDownloadUpdatesError.value = err.apiError.message
      } else {
        autoDownloadUpdatesError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onLaunchAtLoginChange(next: boolean) {
    launchAtLoginError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        launchAtLoginSaving.value = true
        try {
          await options.libraryService.setLaunchAtLogin(next)
        } finally {
          launchAtLoginSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] launch-at-login toggle failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        launchAtLoginError.value = err.apiError.message
      } else {
        launchAtLoginError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  return {
    organizeLibrary,
    organizeLibrarySaving,
    organizeLibraryError,
    onOrganizeLibraryChange,
    autoLibraryWatch,
    autoLibraryWatchSaving,
    autoLibraryWatchError,
    onAutoLibraryWatchChange,
    autoActorProfileScrape,
    autoActorProfileScrapeSaving,
    autoActorProfileScrapeError,
    onAutoActorProfileScrapeChange,
    autoDownloadUpdates,
    autoDownloadUpdatesSaving,
    autoDownloadUpdatesError,
    onAutoDownloadUpdatesChange,
    launchAtLogin,
    launchAtLoginSupported,
    launchAtLoginDisabled,
    launchAtLoginSaving,
    launchAtLoginError,
    onLaunchAtLoginChange,
    defaultImportPathSaving,
    defaultImportPathError,
    onDefaultImportLibraryPathChange,
  }
}
