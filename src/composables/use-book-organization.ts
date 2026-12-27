import { computed, ref, type Ref } from "vue"
import { randomUuid } from "@/lib/random-uuid"
import { HttpClientError } from "@/api/http-client"
import { pushAppToast } from "@/composables/use-app-toast"
import { i18n } from "@/i18n"
import { useBookOrganizationService } from "@/services/book-organization-service"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import type {
  BookKind,
  BookOrganizationJob,
  BookOrganizationScope,
  BookOrganizationStats,
} from "@/services/contracts/book-organization-service"

interface BookOrganizationState {
  stats: Ref<BookOrganizationStats | null>
  statsLoading: Ref<boolean>
  statsError: Ref<boolean>
  jobs: Ref<BookOrganizationJob[]>
  dialogOpen: Ref<boolean>
  busy: Ref<boolean>
  error: Ref<string>
  initialized: boolean
  statsRequest?: Promise<void>
  jobsRequest?: Promise<void>
  timer?: ReturnType<typeof setInterval>
  generation: number
}

const states = new Map<BookKind, BookOrganizationState>()

function ensureState(kind: BookKind): BookOrganizationState {
  let state = states.get(kind)
  if (!state) {
    state = {
      stats: ref<BookOrganizationStats | null>(null),
      statsLoading: ref(false),
      statsError: ref(false),
      jobs: ref<BookOrganizationJob[]>([]),
      dialogOpen: ref(false),
      busy: ref(false),
      error: ref(""),
      initialized: false,
      generation: 0,
    }
    states.set(kind, state)
  }
  return state
}

export function isBookOrganizationActive(job: BookOrganizationJob) {
  return job.status === "queued" || job.status === "running"
}

export function bookOrganizationProgressValue(job: BookOrganizationJob) {
  return job.total > 0 ? Math.max(0, Math.min(100, job.processed * 100 / job.total)) : 0
}

export function bookOrganizationErrorText(code: string): string {
  const map: Record<string, string> = {
    BOOK_ORGANIZATION_NO_BOOKS: "bookAI.errors.noBooks",
    BOOK_APPLY_FAILED: "bookAI.errors.applyFailed",
    AI_ORGANIZATION_ACTIVE: "topics.errors.AI_ORGANIZATION_ACTIVE",
    AI_WRITE_CONFLICT: "bookAI.sourceConflict",
    AI_ORGANIZATION_ENGINE_UNAVAILABLE: "topics.errors.AI_ORGANIZATION_ENGINE_UNAVAILABLE",
    AI_CONTEXT_TOO_LARGE: "topics.errors.AI_CONTEXT_TOO_LARGE",
    BOOK_METADATA_INVALID_RESULT: "bookAI.invalidResult",
    BOOK_METADATA_PROVIDER_FAILED: "bookAI.providerFailed",
    BOOK_METADATA_TRUNCATED: "bookAI.truncatedResult",
  }
  const key = map[code]
  if (key && i18n.global.te(key)) return i18n.global.t(key)
  if (code && i18n.global.te(`topics.errors.${code}`)) return i18n.global.t(`topics.errors.${code}`)
  return i18n.global.t("bookAI.recognitionFailed")
}

function reloadLibrary(kind: BookKind) {
  if (kind === "comic") {
    return useComicLibraryService().reloadComicsFromApi().catch(() => {})
  }
  return usePhotoLibraryService().reloadPhotosFromApi().catch(() => {})
}

function syncPolling(kind: BookKind, state: BookOrganizationState) {
  const hasActive = state.jobs.value.some(isBookOrganizationActive)
  if (hasActive && !state.timer) {
    state.timer = setInterval(() => {
      void refreshJobs(kind)
      void refreshStats(kind)
    }, 5_000)
  } else if (!hasActive && state.timer) {
    clearInterval(state.timer)
    state.timer = undefined
  }
}

async function refreshStats(kind: BookKind) {
  const state = ensureState(kind)
  if (state.statsRequest) return state.statsRequest
  const currentGeneration = state.generation
  state.statsLoading.value = true
  state.statsError.value = false
  state.statsRequest = (async () => {
    try {
      const next = await useBookOrganizationService().stats(kind)
      if (currentGeneration === state.generation) state.stats.value = next
    } catch {
      if (currentGeneration === state.generation) {
        state.statsError.value = true
        state.stats.value = null
      }
    } finally {
      if (currentGeneration === state.generation) {
        state.statsLoading.value = false
        state.statsRequest = undefined
      }
    }
  })()
  return state.statsRequest
}

async function refreshJobs(kind: BookKind) {
  const state = ensureState(kind)
  if (state.jobsRequest) return state.jobsRequest
  const currentGeneration = state.generation
  state.jobsRequest = (async () => {
    try {
      const next = await useBookOrganizationService().list(kind)
      if (currentGeneration !== state.generation) return
      const finished = state.initialized && next.some((job) => {
        const previous = state.jobs.value.find(item => item.id === job.id)
        return previous && isBookOrganizationActive(previous) && !isBookOrganizationActive(job)
      })
      state.jobs.value = next
      state.initialized = true
      syncPolling(kind, state)
      if (finished) {
        void refreshStats(kind)
        void reloadLibrary(kind)
      }
    } catch {
      // Keep the last known snapshot on transient poll errors.
    } finally {
      if (currentGeneration === state.generation) {
        state.jobsRequest = undefined
      }
    }
  })()
  return state.jobsRequest
}

let listenerAttached = false
function attachTaskCenterListener() {
  if (listenerAttached || typeof window === "undefined") return
  listenerAttached = true
  window.addEventListener("curated:task-center-updated", () => {
    for (const [kind, state] of states.entries()) {
      if (state.initialized || state.dialogOpen.value) {
        void refreshJobs(kind)
        void refreshStats(kind)
      }
    }
  })
}

export function resetBookOrganizationStateForTests() {
  for (const state of states.values()) {
    if (state.timer) clearInterval(state.timer)
    state.timer = undefined
    state.generation++
    state.stats.value = null
    state.statsLoading.value = false
    state.statsError.value = false
    state.jobs.value = []
    state.dialogOpen.value = false
    state.busy.value = false
    state.error.value = ""
    state.initialized = false
    state.statsRequest = undefined
    state.jobsRequest = undefined
  }
}

export function useBookOrganization(kind: BookKind) {
  attachTaskCenterListener()
  const state = ensureState(kind)
  const active = computed(() => state.jobs.value.find(isBookOrganizationActive))

  async function operate(action: () => Promise<unknown>, successKey?: string) {
    if (state.busy.value) return
    state.busy.value = true
    state.error.value = ""
    try {
      await action()
      if (state.jobsRequest) await state.jobsRequest
      await refreshJobs(kind)
      if (state.statsRequest) await state.statsRequest
      await refreshStats(kind)
      window.dispatchEvent(new Event("curated:task-center-updated"))
      void reloadLibrary(kind)
      if (successKey) pushAppToast(i18n.global.t(successKey), { variant: "success" })
    } catch (e) {
      const code = e instanceof HttpClientError ? e.apiError?.code : e instanceof Error ? e.message : ""
      state.error.value = code ? bookOrganizationErrorText(code) : i18n.global.t("bookAI.submitFailed")
    } finally {
      state.busy.value = false
    }
  }

  return {
    stats: state.stats,
    statsLoading: state.statsLoading,
    statsError: state.statsError,
    jobs: state.jobs,
    active,
    dialogOpen: state.dialogOpen,
    busy: state.busy,
    error: state.error,
    refreshStats: () => refreshStats(kind),
    refreshJobs: () => refreshJobs(kind),
    openDialog: () => {
      state.error.value = ""
      state.dialogOpen.value = true
      void refreshStats(kind)
      void refreshJobs(kind)
    },
    start: (scope: Exclude<BookOrganizationScope, "selected"> = "unorganized") => {
      if (state.jobs.value.some(isBookOrganizationActive)) return
      if (!state.stats.value || state.statsError.value || state.statsLoading.value) return
      const count = scope === "all"
        ? state.stats.value.total
        : scope === "issues"
          ? state.stats.value.needsAttention
          : state.stats.value.unorganized
      if (!count) {
        state.error.value = bookOrganizationErrorText("BOOK_ORGANIZATION_NO_BOOKS")
        return
      }
      return operate(
        () => useBookOrganizationService().start({
          kind,
          scope,
          locale: i18n.global.locale.value,
          requestId: randomUuid(),
        }),
        "organizationConfirm.submitted",
      )
    },
    cancel: (id: string) => operate(() => useBookOrganizationService().control(id, "cancel")),
    retry: (id: string) => operate(() => useBookOrganizationService().control(id, "retry"), "organizationConfirm.submitted"),
  }
}
