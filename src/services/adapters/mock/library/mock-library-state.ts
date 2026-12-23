import { ref } from "vue"
import type {
  LibraryPathStorageStatusDTO,
  RecommendationFeedbackDTO,
  SavedViewDTO,
} from "@/api/types"
import type { LibrarySetting } from "@/domain/library/types"
import type { Movie } from "@/domain/movie/types"
import { normalizeActorIdentity } from "@/lib/actor-identity"
import {
  loadLocalActorMergeState,
  type LocalActorMergeState,
} from "@/lib/actor-merge-local-storage"
import { loadMockMoviePrefs, mergeMockPrefsIntoMovie } from "@/lib/mock-movie-prefs-storage"
import {
  loadLocalRecommendationFeedback,
  saveLocalRecommendationFeedback,
} from "@/lib/recommendation-feedback-local-storage"
import { loadLocalSavedViews } from "@/lib/saved-views-local-storage"
import {
  buildMovie,
  createInitialMockLibraryPaths,
  createInitialMockStorageStatuses,
} from "./mock-library-seeds"

export function normalizeMockActorIdentity(value: string): string {
  return normalizeActorIdentity(value)
}

export function mockRecommendationFeedbackTargetKey(
  targetType: RecommendationFeedbackDTO["targetType"],
  targetValue: string,
): string {
  return targetType === "actor"
    ? normalizeActorIdentity(targetValue)
    : targetValue.trim().toLocaleLowerCase()
}

export function createMockLibraryState() {
  const defaultImportLibraryPathIdMock = ref("library-a")
  const savedViewsMock = ref<SavedViewDTO[]>(
    loadLocalSavedViews(typeof localStorage === "undefined" ? undefined : localStorage),
  )
  const recommendationFeedbackMock = ref<RecommendationFeedbackDTO[]>(
    loadLocalRecommendationFeedback(typeof localStorage === "undefined" ? undefined : localStorage),
  )
  const actorMergeStateMock = ref<LocalActorMergeState>(
    loadLocalActorMergeState(typeof localStorage === "undefined" ? undefined : localStorage),
  )
  const libraryPathStorageStatusesMock = ref<LibraryPathStorageStatusDTO[]>(
    createInitialMockStorageStatuses(),
  )
  /** 设置页概览第三卡：萃取帧条数（IndexedDB） */
  const curatedFramesCountState = ref(0)
  /** Mock：演员用户标签（与影片 userTags 隔离） */
  const mockActorUserTags = ref<Map<string, string[]>>(new Map())
  const mockActorExternalLinks = ref<Map<string, string[]>>(new Map())
  const libraryPathsState = ref<LibrarySetting[]>(createInitialMockLibraryPaths())

  function resolveMockCanonicalActorName(value: string): string {
    let current = value.trim()
    const visited = new Set<string>()
    for (let index = 0; index < 32; index += 1) {
      const normalized = normalizeMockActorIdentity(current)
      if (!normalized || visited.has(normalized)) return current
      visited.add(normalized)
      const next = actorMergeStateMock.value.aliases[normalized]?.canonicalName.trim()
      if (!next) return current
      current = next
    }
    return current
  }

  function mockActorAliasesFor(canonicalName: string): string[] {
    const canonical = normalizeMockActorIdentity(canonicalName)
    return Object.values(actorMergeStateMock.value.aliases)
      .filter(
        (entry) =>
          normalizeMockActorIdentity(resolveMockCanonicalActorName(entry.canonicalName)) === canonical,
      )
      .map((entry) => entry.alias)
      .sort((left, right) => left.localeCompare(right))
  }

  function applyPersistedMockActorAliases(movie: Movie): Movie {
    const actors = [
      ...new Map(
        movie.actors.map((actor) => {
          const canonical = resolveMockCanonicalActorName(actor)
          return [normalizeMockActorIdentity(canonical), canonical] as const
        }),
      ).values(),
    ]
    return { ...movie, actors }
  }

  function persistMockRecommendationFeedback(items: RecommendationFeedbackDTO[]) {
    recommendationFeedbackMock.value = [...items].sort(
      (left, right) => right.createdAt.localeCompare(left.createdAt) || left.id.localeCompare(right.id),
    )
    saveLocalRecommendationFeedback(
      recommendationFeedbackMock.value,
      typeof localStorage === "undefined" ? undefined : localStorage,
    )
  }

  loadMockMoviePrefs()

  const moviesState = ref<Movie[]>(
    Array.from({ length: 180 }, (_, index) =>
      applyPersistedMockActorAliases(mergeMockPrefsIntoMovie(buildMovie(index))),
    ),
  )

  return {
    moviesState,
    libraryPathsState,
    libraryPathStorageStatusesMock,
    defaultImportLibraryPathIdMock,
    savedViewsMock,
    recommendationFeedbackMock,
    actorMergeStateMock,
    curatedFramesCountState,
    mockActorUserTags,
    mockActorExternalLinks,
    resolveMockCanonicalActorName,
    mockActorAliasesFor,
    applyPersistedMockActorAliases,
    persistMockRecommendationFeedback,
  }
}

export type MockLibraryState = ReturnType<typeof createMockLibraryState>
