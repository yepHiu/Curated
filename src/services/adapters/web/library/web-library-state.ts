import { ref, type Ref } from "vue"
import type { LibraryPathStorageStatusDTO, SavedViewDTO } from "@/api/types"
import { HttpClientError } from "@/api/http-client"
import type { LibrarySetting } from "@/domain/library/types"
import { i18n } from "@/i18n"
import { createMovieListCache } from "../movie-list-cache"

export function createWebLibraryState() {
  const activeCache = createMovieListCache()
  const trashCache = createMovieListCache("trash")
  const moviesState = activeCache.movies
  const moviesLoadedState = activeCache.visible
  const loadErrorState = ref<string | null>(null)
  const detailErrorState = ref<string | null>(null)
  const trashedMoviesState = trashCache.movies
  const libraryPathsState: Ref<LibrarySetting[]> = ref([])
  const libraryPathStorageStatusesState: Ref<LibraryPathStorageStatusDTO[]> = ref([])
  const savedViewsState: Ref<SavedViewDTO[]> = ref([])
  const defaultImportLibraryPathIdState = ref("")
  const backupDirectoryState = ref("")
  /** 设置页概览第三卡：萃取帧条数（GET /curated-frames 列表长度） */
  const curatedFramesCountState = ref(0)

  return {
    activeCache,
    trashCache,
    moviesState,
    moviesLoadedState,
    loadErrorState,
    detailErrorState,
    trashedMoviesState,
    libraryPathsState,
    libraryPathStorageStatusesState,
    savedViewsState,
    defaultImportLibraryPathIdState,
    backupDirectoryState,
    curatedFramesCountState,
  }
}

export type WebLibraryState = ReturnType<typeof createWebLibraryState>

export function mapLibraryPathsFromSettings(
  paths: { id: string; path: string; title: string; firstLibraryScanPending?: boolean }[],
): LibrarySetting[] {
  return paths.map((p) => ({
    id: p.id,
    path: p.path,
    title: p.title,
    firstLibraryScanPending: p.firstLibraryScanPending,
  }))
}

export function mergeLibraryPathStorageStatuses(
  state: WebLibraryState,
  items: readonly LibraryPathStorageStatusDTO[],
) {
  const next = new Map(state.libraryPathStorageStatusesState.value.map((item) => [item.libraryPathId, item]))
  for (const item of items) {
    next.set(item.libraryPathId, item)
  }
  state.libraryPathStorageStatusesState.value = [...next.values()]
}

export function isTrashHashRoute(): boolean {
  if (typeof window === "undefined") {
    return false
  }
  const hash = window.location.hash || ""
  return hash === "#/trash" || hash.startsWith("#/trash?")
}

export function formatLoadError(err: unknown, fallback: string): string {
  if (err instanceof HttpClientError) {
    return err.apiError?.message?.trim() || err.message || fallback
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return fallback
}

export function setLoadError(state: WebLibraryState, err: unknown, fallbackKey: string) {
  state.loadErrorState.value = formatLoadError(err, i18n.global.t(fallbackKey))
}
