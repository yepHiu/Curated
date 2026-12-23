import { computed, ref, type ComputedRef, type Ref } from "vue"
import { watchDebounced } from "@vueuse/core"
import { HttpClientError } from "@/api/http-client"
import type { ProviderHealthDTO } from "@/api/types"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UseSettingsMetadataOptions {
  libraryService: Pick<
    LibraryService,
    | "metadataMovieProvider"
    | "metadataMovieProviders"
    | "metadataMovieProviderChain"
    | "metadataMovieScrapeMode"
    | "setMetadataMovieProvider"
    | "setMetadataMovieProviderChain"
    | "setMetadataMovieScrapeMode"
    | "pingAllProviders"
    | "pingProvider"
    | "refreshMetadataForLibraryPaths"
  >
  libraryPathsList: ComputedRef<readonly { path: string }[]>
  isServerLocal: Ref<boolean>
  useWebApi: boolean
  t: (key: string, params?: Record<string, unknown>) => string
  withPreservedScroll: <T>(fn: () => Promise<T>) => Promise<T>
  withSyncPreservedScroll: (fn: () => void) => void
}

export function useSettingsMetadata(options: UseSettingsMetadataOptions) {
  const metadataMovieSaving = ref(false)
  const metadataMovieError = ref("")

  const metadataMovieProvider = computed(() => options.libraryService.metadataMovieProvider.value.trim())
  const metadataMovieProviders = computed(() => [...options.libraryService.metadataMovieProviders.value])
  const metadataMovieOrphan = computed(() => {
    const cur = metadataMovieProvider.value
    if (!cur) return ""
    return metadataMovieProviders.value.some((p) => p.toLowerCase() === cur.toLowerCase()) ? "" : cur
  })
  const metadataMovieSelectOptions = computed(() => {
    const list = metadataMovieProviders.value
    const o = metadataMovieOrphan.value
    if (o) {
      const rest = list.filter((p) => p.toLowerCase() !== o.toLowerCase())
      return [o, ...rest]
    }
    return list
  })
  const canPickSpecifiedMetadata = computed(() => metadataMovieSelectOptions.value.length > 0)
  /** 有站点列表，或已有保存的链时，允许进入「多源链式」并展示链管理（避免仅有链配置却无列表时整块 UI 被隐藏） */
  const canUseMetadataChainMode = computed(
    () => canPickSpecifiedMetadata.value || options.libraryService.metadataMovieProviderChain.value.length > 0,
  )
  const metadataMovieMode = computed(() => options.libraryService.metadataMovieScrapeMode.value)

  /**
   * 刮削策略在界面上的选中态：须与「用户当前点的单选项」一致。
   * 仅用服务端推导的 metadataMovieMode 时，在「已指定站点 + 链尚未保存」场景下会一直是 specified，
   * 导致多源链面板永远不出现。
   */
  const metadataMovieModeUi = ref<"auto" | "specified" | "chain">(metadataMovieMode.value)

  function syncMetadataMovieModeUiFromServer() {
    metadataMovieModeUi.value = metadataMovieMode.value
  }

  // Provider Chain management
  const providerChainDraft = ref<string[]>([])
  const availableProvidersForChain = computed(() => {
    const all = metadataMovieProviders.value
    const selected = new Set(providerChainDraft.value.map((p) => p.toLowerCase()))
    return all.filter((p) => !selected.has(p.toLowerCase()))
  })
  const selectedProviderToAdd = ref<string>("")
  const metadataMovieChainSaving = ref(false)
  const metadataMovieChainError = ref("")

  const providerHealthByName = ref<Record<string, ProviderHealthDTO>>({})
  const providerPingAllBusy = ref(false)
  const providerPingOneName = ref<string | null>(null)
  const providerHealthPingAllSummary = ref("")
  const providerHealthPingError = ref("")

  async function pingAllMetadataProviders() {
    if (!options.useWebApi) return
    providerHealthPingError.value = ""
    providerHealthPingAllSummary.value = ""
    try {
      await options.withPreservedScroll(async () => {
        providerPingAllBusy.value = true
        try {
          const res = await options.libraryService.pingAllProviders()
          const next: Record<string, ProviderHealthDTO> = { ...providerHealthByName.value }
          for (const p of res.providers) {
            next[p.name] = p
          }
          providerHealthByName.value = next
          providerHealthPingAllSummary.value = options.t("settings.providerHealthPingAllSummary", {
            total: res.total,
            ok: res.ok,
            fail: res.fail,
          })
        } finally {
          providerPingAllBusy.value = false
        }
      })
    } catch (err) {
      console.error("[settings] ping all providers failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        providerHealthPingError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        providerHealthPingError.value = err.message
      } else {
        providerHealthPingError.value = options.t("settings.providerHealthPingError")
      }
    }
  }

  async function pingOneMetadataProvider(name: string) {
    if (!options.useWebApi || !name.trim()) return
    providerHealthPingError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        providerPingOneName.value = name
        try {
          const dto = await options.libraryService.pingProvider(name.trim())
          providerHealthByName.value = { ...providerHealthByName.value, [dto.name]: dto }
        } finally {
          providerPingOneName.value = null
        }
      })
    } catch (err) {
      console.error("[settings] ping provider failed", name, err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        providerHealthPingError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        providerHealthPingError.value = err.message
      } else {
        providerHealthPingError.value = options.t("settings.providerHealthPingError")
      }
    }
  }

  function initProviderChainDraft() {
    providerChainDraft.value = [...options.libraryService.metadataMovieProviderChain.value]
  }

  const chainDragFromIndex = ref<number | null>(null)

  function reorderProviderChainDrag(from: number, to: number) {
    if (from === to || from < 0 || to < 0) return
    const draft = [...providerChainDraft.value]
    if (from >= draft.length || to >= draft.length) return
    options.withSyncPreservedScroll(() => {
      const next = [...draft]
      const [moved] = next.splice(from, 1)
      next.splice(to, 0, moved)
      providerChainDraft.value = next
    })
  }

  function onChainDragStart(e: DragEvent, index: number) {
    chainDragFromIndex.value = index
    e.dataTransfer?.setData("text/plain", String(index))
    e.dataTransfer!.effectAllowed = "move"
  }

  function onChainDragOver(e: DragEvent) {
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move"
  }

  function onChainDrop(toIndex: number) {
    const from = chainDragFromIndex.value
    if (from == null) return
    reorderProviderChainDrag(from, toIndex)
    chainDragFromIndex.value = null
  }

  function onChainDragEnd() {
    chainDragFromIndex.value = null
  }

  const triggerScrapeCardBusy = ref(false)
  const triggerScrapeCardSuccess = ref("")
  const triggerScrapeCardError = ref("")

  async function runTriggerScrapeAllLibraryRoots() {
    triggerScrapeCardSuccess.value = ""
    triggerScrapeCardError.value = ""
    if (!options.useWebApi) {
      triggerScrapeCardError.value = options.t("settings.triggerScrapeMockHint")
      return
    }
    const paths = options.libraryPathsList.value.map((p) => p.path.trim()).filter(Boolean)
    if (paths.length === 0) {
      triggerScrapeCardError.value = options.t("settings.triggerScrapeNoPaths")
      return
    }
    try {
      await options.withPreservedScroll(async () => {
        triggerScrapeCardBusy.value = true
        try {
          const dto = await options.libraryService.refreshMetadataForLibraryPaths(paths)
          const parts: string[] = [options.t("settings.metadataQueued", { n: dto.queued })]
          if (dto.skipped > 0) {
            parts.push(options.t("settings.metadataSkipped", { n: dto.skipped }))
          }
          if (dto.invalidPaths.length > 0) {
            parts.push(options.t("settings.metadataInvalid", { paths: dto.invalidPaths.join("；") }))
          }
          triggerScrapeCardSuccess.value = parts.join(" ")
        } finally {
          triggerScrapeCardBusy.value = false
        }
      })
    } catch (err) {
      console.error("[settings] trigger scrape all roots failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        triggerScrapeCardError.value = err.apiError.message
      } else {
        triggerScrapeCardError.value = options.t("settings.errMetadataBatch")
      }
    }
  }

  function removeProviderFromChain(index: number) {
    options.withSyncPreservedScroll(() => {
      providerChainDraft.value = providerChainDraft.value.filter((_, i) => i !== index)
    })
  }

  function addProviderToChain() {
    const name = selectedProviderToAdd.value.trim()
    if (!name) return
    if (providerChainDraft.value.some((p) => p.toLowerCase() === name.toLowerCase())) {
      return
    }
    options.withSyncPreservedScroll(() => {
      providerChainDraft.value = [...providerChainDraft.value, name]
      selectedProviderToAdd.value = ""
    })
  }

  function providerChainsEqual(a: readonly string[], b: readonly string[]): boolean {
    if (a.length !== b.length) return false
    for (let i = 0; i < a.length; i++) {
      if (a[i] !== b[i]) return false
    }
    return true
  }

  async function saveProviderChain() {
    if (providerChainsEqual(providerChainDraft.value, options.libraryService.metadataMovieProviderChain.value)) {
      metadataMovieChainError.value = ""
      return
    }
    metadataMovieChainError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        metadataMovieChainSaving.value = true
        try {
          await options.libraryService.setMetadataMovieProviderChain(providerChainDraft.value)
          syncMetadataMovieModeUiFromServer()
        } finally {
          metadataMovieChainSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] save provider chain failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        metadataMovieChainError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        metadataMovieChainError.value = err.message
      } else {
        metadataMovieChainError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  watchDebounced(
    providerChainDraft,
    async () => {
      if (!options.isServerLocal.value || metadataMovieModeUi.value !== "chain") return
      if (providerChainsEqual(providerChainDraft.value, options.libraryService.metadataMovieProviderChain.value)) {
        return
      }
      await saveProviderChain()
    },
    { deep: true, debounce: 450 },
  )

  async function onMetadataMovieModeChain() {
    if (metadataMovieModeUi.value === "chain") return
    metadataMovieChainError.value = ""
    metadataMovieError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        await options.libraryService.setMetadataMovieScrapeMode("chain")
        metadataMovieModeUi.value = "chain"
        initProviderChainDraft()
        syncMetadataMovieModeUiFromServer()
      })
    } catch (err) {
      console.error("[settings] metadata scrape mode (chain) failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        metadataMovieChainError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        metadataMovieChainError.value = err.message
      } else {
        metadataMovieChainError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onMetadataMovieModeAuto() {
    if (metadataMovieModeUi.value === "auto") return
    metadataMovieError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        metadataMovieSaving.value = true
        try {
          await options.libraryService.setMetadataMovieProvider("")
          syncMetadataMovieModeUiFromServer()
        } finally {
          metadataMovieSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] metadata movie provider (auto) failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        metadataMovieError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        metadataMovieError.value = err.message
      } else {
        metadataMovieError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onMetadataMovieModeSpecified() {
    if (!canPickSpecifiedMetadata.value) return
    if (metadataMovieModeUi.value === "specified") return
    metadataMovieError.value = ""
    const first = metadataMovieSelectOptions.value[0]
    try {
      await options.withPreservedScroll(async () => {
        metadataMovieSaving.value = true
        try {
          if (first) {
            await options.libraryService.setMetadataMovieProvider(first)
          }
          syncMetadataMovieModeUiFromServer()
        } finally {
          metadataMovieSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] metadata movie provider (specified) failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        metadataMovieError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        metadataMovieError.value = err.message
      } else {
        metadataMovieError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  async function onMetadataMovieSelect(next: unknown) {
    if (typeof next !== "string" || next === metadataMovieProvider.value) return
    metadataMovieError.value = ""
    try {
      await options.withPreservedScroll(async () => {
        metadataMovieSaving.value = true
        try {
          await options.libraryService.setMetadataMovieProvider(next)
          syncMetadataMovieModeUiFromServer()
        } finally {
          metadataMovieSaving.value = false
        }
      })
    } catch (err) {
      console.error("[settings] metadata movie provider select failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        metadataMovieError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        metadataMovieError.value = err.message
      } else {
        metadataMovieError.value = options.t("settings.errSaveTitle")
      }
    }
  }

  return {
    metadataMovieSaving,
    metadataMovieError,
    metadataMovieProvider,
    metadataMovieProviders,
    metadataMovieOrphan,
    metadataMovieSelectOptions,
    canPickSpecifiedMetadata,
    canUseMetadataChainMode,
    metadataMovieModeUi,
    syncMetadataMovieModeUiFromServer,
    providerChainDraft,
    availableProvidersForChain,
    selectedProviderToAdd,
    metadataMovieChainSaving,
    metadataMovieChainError,
    providerHealthByName,
    providerPingAllBusy,
    providerPingOneName,
    providerHealthPingAllSummary,
    providerHealthPingError,
    pingAllMetadataProviders,
    pingOneMetadataProvider,
    initProviderChainDraft,
    chainDragFromIndex,
    onChainDragStart,
    onChainDragOver,
    onChainDrop,
    onChainDragEnd,
    triggerScrapeCardBusy,
    triggerScrapeCardSuccess,
    triggerScrapeCardError,
    runTriggerScrapeAllLibraryRoots,
    removeProviderFromChain,
    addProviderToChain,
    saveProviderChain,
    onMetadataMovieModeAuto,
    onMetadataMovieModeSpecified,
    onMetadataMovieModeChain,
    onMetadataMovieSelect,
  }
}
