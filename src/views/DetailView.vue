<script setup lang="ts">
import { useEventListener } from "@vueuse/core"
import { computed, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { useRoute, useRouter } from "vue-router"
import { HttpClientError } from "@/api/http-client"
import type { PatchMovieBody, TaskDTO } from "@/api/types"
import DetailPage from "@/components/jav-library/DetailPage.vue"
import NotFoundState from "@/components/jav-library/NotFoundState.vue"
import { pushAppToast, pushAppToastLoading } from "@/composables/use-app-toast"
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"
import {
  getBrowseSourceMode,
  mergeLibraryQuery,
} from "@/lib/library-query"
import {
  buildActorDetailRouteFromDetail,
  buildDetailRouteFromBrowse,
  buildFilteredBrowseRouteFromDetail,
  buildPlayerRouteFromBrowseIntent,
  resolveNavigationBackLink,
} from "@/lib/navigation-intent"
import { buildUserTagSuggestionPool } from "@/lib/user-tag-suggestions"
import { useLibraryService } from "@/services/library-service"
import { bumpMovieImageVersion } from "@/lib/image-version"
import { isFC2MovieCode } from "@/lib/movie-category"
import type { Movie } from "@/domain/movie/types"

const USE_WEB_API = import.meta.env.VITE_USE_WEB_API === "true"

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const libraryService = useLibraryService()
const scanTaskTracker = useScanTaskTracker()

function isTerminalTaskStatus(status: TaskDTO["status"]): boolean {
  return (
    status === "completed" ||
    status === "failed" ||
    status === "cancelled" ||
    status === "partial_failed"
  )
}

function formatClientError(err: unknown, fallback: string) {
  if (err instanceof HttpClientError && err.apiError?.code === "MOVIE_FILE_CONFLICT") return t("movieFiles.conflict")
  if (err instanceof HttpClientError) {
    return err.apiError?.message?.trim() || err.message || fallback
  }
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return fallback
}

const movieId = computed(() =>
  typeof route.params.id === "string" ? route.params.id : undefined,
)

const detailMovie = shallowRef<Movie | undefined>()
/** 深链没有浏览来源时，FC2 详情的返回和标签筛选仍属于 FC2。 */
watch(detailMovie, /* 保留当前资料的作品及文件归属。 */ (movie) => {
 if (movie && isFC2MovieCode(movie.code) && !route.query.browse && !route.query.from) {
  void router.replace({ query: { ...route.query, browse: "fc2" } })
 }
})
const detailLoading = ref(false)
const detailLoadError = ref("")
const patchError = ref("")
const deleteBusy = ref(false)
const deleteError = ref("")
const restoreBusy = ref(false)
const restoreError = ref("")
const permanentDeleteBusy = ref(false)
const permanentDeleteError = ref("")
const metadataRefreshBusy = ref(false)
const userCoverError = ref("")

/** 恢复刮削封面，并让详情和墙卡重新使用原图。 */
async function restoreScrapedCover() {
  const id = detailMovie.value?.id
  if (!id) return
  userCoverError.value = ""
  try {
    detailMovie.value = await libraryService.restoreMovieUserCover(id)
  } catch (err) {
    const code = err instanceof HttpClientError ? err.apiError?.code : ""
    userCoverError.value = code === "COMMON_NOT_FOUND" ? t("userCover.nothingToRestore") : t("userCover.saveFailed")
  }
}

watch(
  () => movieId.value,
  async (id) => {
    detailMovie.value = undefined
    detailLoadError.value = ""
    patchError.value = ""
    if (!id) {
      return
    }
    detailLoading.value = true
    try {
      const loaded = await libraryService.loadMovieDetail(id)
      detailMovie.value = loaded ?? libraryService.getMovieById(id)
      if (!detailMovie.value) {
        detailLoadError.value = t("detail.loadError")
      }
    } finally {
      detailLoading.value = false
    }
  },
  { immediate: true },
)

watch(scanTaskTracker.activeTask, async (task) => {
  const id = movieId.value
  if (!USE_WEB_API || !id || !task) return
  if (!isTerminalTaskStatus(task.status)) return
  if (task.type !== "scrape.movie") return
  const mid =
    task.metadata && typeof task.metadata.movieId === "string" ? task.metadata.movieId : undefined
  if (mid !== id) return

  if (task.status === "completed") {
    bumpMovieImageVersion(id)
    const loaded = await libraryService.loadMovieDetail(id)
    if (loaded) {
      detailMovie.value = loaded
    }
  }
})

const relatedMovies = computed(() =>
  detailMovie.value ? libraryService.getRelatedMovies(detailMovie.value.id) : [],
)

/** 全库 userTags ∪ 当前片元数据 tags，供「我的标签」输入联想 */
const userTagSuggestionPool = computed(() =>
  buildUserTagSuggestionPool(libraryService.movies.value, detailMovie.value?.tags ?? []),
)

const openDetails = async (nextMovieId: string) => {
  await router.push(
    buildDetailRouteFromBrowse(nextMovieId, route.query, getBrowseSourceMode(route.query)),
  )
}

/** 从详情选定分片时将文件与播放目标一同导航。 */
const openPlayer = async (nextMovieId: string, fileId?: string, engine?: "native" | "web") => {
  const target = router.resolve(buildPlayerRouteFromBrowseIntent(
    nextMovieId, route.query, getBrowseSourceMode(route.query), "detail", fileId,
  ))
  await router.push({ name: "player", params: target.params, query: { ...target.query, ...(engine ? { engine } : {}) } })
}

const toggleFavorite = async (payload: { movieId: string; nextValue: boolean }) => {
  patchError.value = ""
  try {
    const updated = await libraryService.toggleFavorite(payload.movieId, payload.nextValue)
    if (updated && detailMovie.value?.id === payload.movieId) {
      detailMovie.value = updated
    }
  } catch (err) {
    patchError.value = formatClientError(err, t("detail.errFavorite"))
    console.error("[DetailView] toggle favorite failed", err)
  }
}

const updateUserRating = async (payload: { movieId: string; value: number | null }) => {
  patchError.value = ""
  try {
    const updated = await libraryService.patchMovie(payload.movieId, {
      rating: payload.value,
    })
    if (updated && detailMovie.value?.id === payload.movieId) {
      detailMovie.value = updated
    }
  } catch (err) {
    patchError.value = formatClientError(err, t("detail.errRating"))
    console.error("[DetailView] update user rating failed", err)
  }
}

const updateUserTags = async (payload: { movieId: string; tags: string[] }) => {
  patchError.value = ""
  try {
    const updated = await libraryService.patchMovie(payload.movieId, {
      userTags: payload.tags,
    })
    if (updated && detailMovie.value?.id === payload.movieId) {
      detailMovie.value = updated
    }
  } catch (err) {
    patchError.value = formatClientError(err, t("detail.errUserTags"))
    console.error("[DetailView] update user tags failed", err)
  }
}

const updateMetadataTags = async (payload: { movieId: string; tags: string[] }) => {
  patchError.value = ""
  try {
    const updated = await libraryService.patchMovie(payload.movieId, {
      metadataTags: payload.tags,
    })
    if (updated && detailMovie.value?.id === payload.movieId) {
      detailMovie.value = updated
    }
  } catch (err) {
    patchError.value = formatClientError(err, t("detail.errMetadataTags"))
    console.error("[DetailView] update metadata tags failed", err)
  }
}

const patchMovieDisplay = async (body: PatchMovieBody, done: (err?: unknown) => void) => {
  const id = detailMovie.value?.id
  if (!id) {
    done(new Error("no movie"))
    return
  }
  patchError.value = ""
  try {
    const updated = await libraryService.patchMovie(id, body)
    if (updated && detailMovie.value?.id === id) {
      detailMovie.value = updated
    }
    done()
  } catch (err) {
    patchError.value = formatClientError(err, t("detail.errMovieEdit"))
    console.error("[DetailView] patch movie display failed", err)
    done(err)
  }
}

const browseByTag = async (payload: { tag: string; system?: "ltx" }) => {
  const tag = payload.tag.trim()
  const id = movieId.value ?? detailMovie.value?.id
  if (!tag || !id) {
    return
  }
  const sourceMode = getBrowseSourceMode(route.query)
  await router.push(buildFilteredBrowseRouteFromDetail({
    movieId: id,
    currentQuery: route.query,
    sourceMode,
    kind: payload.system === "ltx" ? "ltxOnly" : "tag",
    value: tag,
  }))
}

const browseByActor = async (payload: { actor: string }) => {
  const actor = payload.actor.trim()
  const id = movieId.value ?? detailMovie.value?.id
  if (!actor || !id) {
    return
  }
  await router.push(
    buildActorDetailRouteFromDetail(
      actor,
      id,
      route.query,
      getBrowseSourceMode(route.query),
    ),
  )
}

const browseBySeriesOrStudio = async (kind: "series" | "studio", value: string) => {
  const id = movieId.value ?? detailMovie.value?.id
  if (!value.trim() || !id) {
    return
  }
  const sourceMode = getBrowseSourceMode(route.query)
  await router.push(buildFilteredBrowseRouteFromDetail({
    movieId: id,
    currentQuery: route.query,
    sourceMode,
    kind,
    value,
  }))
}

const handleDeleteMovie = async (id: string) => {
  deleteError.value = ""
  deleteBusy.value = true
  try {
    await libraryService.deleteMovie(id)
    await router.replace({
      name: getBrowseSourceMode(route.query),
      query: mergeLibraryQuery(route.query, { selected: undefined }),
    })
  } catch (err) {
    const message =
      err instanceof HttpClientError
        ? (err.apiError?.message ?? err.message)
        : err instanceof Error
          ? err.message
          : t("detail.deleteFailGeneric")
    deleteError.value = message
    console.error("[DetailView] move to trash failed", err)
  } finally {
    deleteBusy.value = false
  }
}

const handleRestoreMovie = async (id: string) => {
  restoreError.value = ""
  restoreBusy.value = true
  try {
    await libraryService.restoreMovie(id)
    const loaded = await libraryService.loadMovieDetail(id)
    detailMovie.value = loaded ?? libraryService.getMovieById(id)
  } catch (err) {
    restoreError.value = formatClientError(err, t("detail.restoreFailGeneric"))
    console.error("[DetailView] restore movie failed", err)
  } finally {
    restoreBusy.value = false
  }
}

const handleDeleteMoviePermanently = async (id: string) => {
  permanentDeleteError.value = ""
  permanentDeleteBusy.value = true
  try {
    await libraryService.deleteMoviePermanently(id)
    await router.replace({
      name: "trash",
      query: mergeLibraryQuery(route.query, { selected: undefined }),
    })
  } catch (err) {
    permanentDeleteError.value = formatClientError(err, t("detail.permanentDeleteFailGeneric"))
    console.error("[DetailView] permanent delete failed", err)
  } finally {
    permanentDeleteBusy.value = false
  }
}

const handleRefreshMetadata = async (id: string) => {
  metadataRefreshBusy.value = true
  const code = detailMovie.value?.code?.trim() || id
  const loadingToastId = pushAppToastLoading(t("toasts.manualMovieScrapeStarted", { code }))
  try {
    const task = await libraryService.refreshMovieMetadata(id)
    if (!task?.taskId) {
      pushAppToast(USE_WEB_API ? t("detail.refreshTaskFail") : t("detail.refreshMockMode"), {
        variant: "warning",
        id: loadingToastId,
      })
      return
    }
    scanTaskTracker.start(task.taskId, {
      notifyMovieScrape: true,
      hideProgressDock: true,
      loadingToastId,
      scrapeCode: code,
    })
  } catch (err) {
    pushAppToast(t("toasts.manualMovieScrapeStartFailed", { code }), {
      variant: "destructive",
      id: loadingToastId,
    })
    console.error("[DetailView] refresh metadata failed", err)
  } finally {
    metadataRefreshBusy.value = false
  }
}

const handleRevealInFileManager = async (id: string) => {
  try {
    await libraryService.revealMovieInFileManager(id)
    pushAppToast(t("detail.revealSuccess"), { variant: "success", durationMs: 3200 })
  } catch (err) {
    if (err instanceof Error && err.message === "MOCK_REVEAL_NOT_SUPPORTED") {
      pushAppToast(t("detail.revealMockMode"), { variant: "warning" })
      return
    }
    const message = formatClientError(err, t("detail.revealFailGeneric"))
    pushAppToast(message, { variant: "destructive" })
    console.error("[DetailView] reveal in file manager failed", err)
  }
}

function shouldIgnoreDetailEscapeKeydown(event: KeyboardEvent): boolean {
  if (
    event.defaultPrevented ||
    event.isComposing ||
    event.repeat ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey
  ) {
    return true
  }

  const target = event.target
  if (target instanceof HTMLElement) {
    const tag = target.tagName
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") {
      return true
    }
    if (target.isContentEditable || target.contentEditable === "true") {
      return true
    }
  }

  return document.querySelector('[role="dialog"]') !== null
}

async function navigateBackFromDetail() {
  const id = movieId.value ?? detailMovie.value?.id
  if (!id) {
    return
  }
  await router.push(resolveNavigationBackLink(route, id).to)
}

useEventListener("keydown", (event: KeyboardEvent) => {
  if (event.key !== "Escape") {
    return
  }
  if (shouldIgnoreDetailEscapeKeydown(event)) {
    return
  }
  event.preventDefault()
  void navigateBackFromDetail()
})
</script>

<template>
  <div class="h-full min-w-0 shell-scroll page-scroll-inset overflow-y-auto">
    <div
      v-if="detailLoading"
      class="rounded-3xl border border-border/70 bg-card/80 p-8 text-sm text-muted-foreground"
    >
      {{ t("detail.loadingDetail") }}
    </div>
    <template v-else-if="detailMovie">
      <p
        v-if="patchError"
        class="mb-3 rounded-2xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        {{ patchError }}
      </p>
      <p
        v-if="deleteBusy"
        class="mb-3 rounded-2xl border border-border/70 bg-muted/40 px-4 py-3 text-sm text-muted-foreground"
      >
        {{ t("detail.movingToTrash") }}
      </p>
      <p
        v-if="deleteError"
        class="mb-3 rounded-2xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        {{ deleteError }}
      </p>
      <p
        v-if="restoreBusy"
        class="mb-3 rounded-2xl border border-border/70 bg-muted/40 px-4 py-3 text-sm text-muted-foreground"
      >
        {{ t("detail.restoringMovie") }}
      </p>
      <p
        v-if="restoreError"
        class="mb-3 rounded-2xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        {{ restoreError }}
      </p>
      <p
        v-if="permanentDeleteBusy"
        class="mb-3 rounded-2xl border border-border/70 bg-muted/40 px-4 py-3 text-sm text-muted-foreground"
      >
        {{ t("detail.permanentDeletingMovie") }}
      </p>
      <p
        v-if="permanentDeleteError"
        class="mb-3 rounded-2xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        {{ permanentDeleteError }}
      </p>
      <p
        v-if="userCoverError"
        class="mb-3 rounded-2xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
      >
        {{ userCoverError }}
      </p>
      <DetailPage
        :movie="detailMovie"
        :related-movies="relatedMovies"
        :user-tag-suggestions="userTagSuggestionPool"
        :metadata-refresh-busy="metadataRefreshBusy"
        @open-details="openDetails"
        @open-player="openPlayer"
        @toggle-favorite="toggleFavorite"
        @update-user-rating="updateUserRating"
        @update-user-tags="updateUserTags"
        @browse-by-tag="browseByTag"
        @browse-by-actor="browseByActor"
        @browse-by-studio="browseBySeriesOrStudio('studio', $event.studio)"
        @browse-by-series="browseBySeriesOrStudio('series', $event)"
        @update-metadata-tags="updateMetadataTags"
        @delete-movie="handleDeleteMovie"
        @restore-movie="handleRestoreMovie"
        @delete-movie-permanently="handleDeleteMoviePermanently"
        @refresh-metadata="handleRefreshMetadata"
        @reveal-in-file-manager="handleRevealInFileManager"
        @patch-movie-display="patchMovieDisplay"
        @files-updated="detailMovie = $event"
        @user-cover-applied="detailMovie = $event"
        @restore-user-cover="restoreScrapedCover"
      />
    </template>
    <NotFoundState
      v-else
      :title="t('detail.notFoundTitle')"
      :description="detailLoadError || t('detail.notFoundDescFallback')"
    />
  </div>
</template>
