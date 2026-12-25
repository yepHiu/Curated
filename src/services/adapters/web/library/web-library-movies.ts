import { changeMovieFile, listTrashedMovieFiles, setMovieFileLtx } from "@/api/movie-files"
import { hydratePlaybackProgress } from "@/lib/playback-progress-storage"
import { computed } from "vue"
import type {
  PatchMovieBody,
  PreviewMovieUserCoverBody,
  SavedViewFiltersV1,
  SetMovieUserCoverBody,
} from "@/api/types"
import { HttpClientError } from "@/api/http-client"
import { api } from "@/api/endpoints"
import type { Movie } from "@/domain/movie/types"
import { i18n } from "@/i18n"
import { isFC2MovieCode } from "@/lib/movie-category"
import { buildSettingsDashboardStats } from "@/lib/library-stats"
import { bumpMovieImageVersion } from "@/lib/image-version"
import type { LibraryMoviesContract } from "@/services/contracts/library/movies-contract"
import { mapMovieDetail } from "../mappers"
import {
  formatLoadError,
  isTrashHashRoute,
  setLoadError,
  type WebLibraryState,
} from "./web-library-state"

export function createWebLibraryMovies(state: WebLibraryState) {
  let reloadMoviesDebounce: ReturnType<typeof setTimeout> | null = null
  const pendingMovieDetailLoads = new Map<string, Promise<Movie | undefined>>()
  const refreshIDs = new Set<string>()
  let fullRefresh = false
  let refreshWaiters: Array<() => void> = []
  let refreshQueue = Promise.resolve()

  async function refreshCuratedFramesCountFromApi() {
    try {
      const { total } = await api.getCuratedFrameStats()
      state.curatedFramesCountState.value = total
    } catch {
      state.curatedFramesCountState.value = 0
    }
  }

  /** 强制刷新时等待较早的读取，避免变更通知被合并到旧快照。 */
  async function reloadMoviesFromApiImmediate(options?: { includeTrash?: boolean }, fresh = true) {
    try {
      await state.activeCache.load(fresh)
      if (options?.includeTrash) await state.trashCache.load(fresh)
      state.loadErrorState.value = null
      state.detailErrorState.value = null
      return true
    } catch (err) {
      setLoadError(state, err, "library.loadFailed")
      console.error("[web-library-service] failed to reload movies", err)
      return false
    }
  }

  /** 合并同一窗口内的刮削，整库通知优先。不同批次串行，慢请求不会覆盖新结果。 */
  function flushMovieRefresh() {
    reloadMoviesDebounce = null
    const ids = fullRefresh ? [] : [...refreshIDs]
    const waiters = refreshWaiters
    refreshWaiters = []
    fullRefresh = false
    refreshIDs.clear()
    refreshQueue = refreshQueue.then(async () => {
      // 批量读取不可用时沿用整库恢复路径。
      if (ids.length) {
        try {
          if (await state.activeCache.refreshIDs(ids)) return
        } catch { /* 由完整刷新统一展示错误。 */ }
      }
      await reloadMoviesFromApiImmediate({ includeTrash: isTrashHashRoute() })
    }).finally(() => {
      // 每个调用者等待自己所在批次结束。
      for (const resolve of waiters) resolve()
    })
  }

  /** 可见首批不能代替完整读取，失败后允许再次初始化。 */
  async function ensureLoaded(options?: { includeTrash?: boolean }) {
    if (state.activeCache.isComplete() && (!options?.includeTrash || state.trashCache.isComplete())) return
    await reloadMoviesFromApiImmediate(options, false)
  }

  /** 把用户封面写回列表缓存，并让已显示的海报重新加载。 */
  async function applyWebUserCover(dto: Awaited<ReturnType<typeof api.setMovieUserCover>>): Promise<Movie> {
    const mapped = mapMovieDetail(dto)
    mergeMovieIntoListState(mapped)
    bumpMovieImageVersion(mapped.id)
    return mapped
  }

  /** 记录读取期间的本地变化，再更新当前可见列表。 */
  function mergeMovieIntoListState(movie: Movie) {
    const id = movie.id.trim()
    if (!id) return
    const inTrash = Boolean(movie.trashedAt?.trim())
    state.activeCache.record(id, inTrash ? null : movie)
    state.trashCache.record(id, inTrash ? movie : null)
    if (inTrash) {
      const idx = state.trashedMoviesState.value.findIndex((m) => m.id === id)
      if (idx >= 0) {
        state.trashedMoviesState.value = state.trashedMoviesState.value.map((m, i) =>
          i === idx ? { ...m, ...movie } : m,
        )
      } else {
        state.trashedMoviesState.value = [...state.trashedMoviesState.value, movie]
      }
      state.moviesState.value = state.moviesState.value.filter((m) => m.id !== id)
      return
    }
    const idx = state.moviesState.value.findIndex((m) => m.id === id)
    if (idx >= 0) {
      state.moviesState.value = state.moviesState.value.map((m, i) => (i === idx ? { ...m, ...movie } : m))
    } else {
      state.moviesState.value = [...state.moviesState.value, movie]
    }
    state.trashedMoviesState.value = state.trashedMoviesState.value.filter((m) => m.id !== id)
  }

  async function loadMovieDetail(movieId: string): Promise<Movie | undefined> {
    const id = movieId.trim()
    if (!id) return undefined
    const existing = pendingMovieDetailLoads.get(id)
    if (existing) {
      return existing
    }
    const promise = (async (): Promise<Movie | undefined> => {
      try {
        const dto = await api.getMovie(id)
        const mapped = mapMovieDetail(dto)
        mergeMovieIntoListState(mapped)
        // 详情成功不应清除列表分页失败的重试提示。
        state.detailErrorState.value = null
        return mapped
      } catch (err) {
        state.detailErrorState.value = formatLoadError(err, i18n.global.t("detail.loadError"))
        const extra = err instanceof HttpClientError ? ` status=${err.status}` : ""
        console.error(`[web-library-service] loadMovieDetail failed${extra}`, id, err)
        return undefined
      } finally {
        pendingMovieDetailLoads.delete(id)
      }
    })()
    pendingMovieDetailLoads.set(id, promise)
    return promise
  }

  function getMovieById(movieId?: string): Movie | undefined {
    const id = movieId?.trim()
    if (!id) return undefined
    return (
      state.moviesState.value.find((m) => m.id === id) ??
      state.trashedMoviesState.value.find((m) => m.id === id)
    )
  }

  async function patchMovie(movieId: string, body: PatchMovieBody): Promise<Movie | undefined> {
    await ensureLoaded()
    const id = movieId.trim()
    if (!id) return undefined

    // 写入成功后再合并。失败时没有乐观写入，不应回滚其他影片的并发变更。
    if (!getMovieById(id)) await loadMovieDetail(id)
    const dto = await api.patchMovie(id, body)
    mergeMovieIntoListState(mapMovieDetail(dto))
    return getMovieById(id)
  }

  const contract: LibraryMoviesContract = {
    movies: computed(() => state.moviesState.value),
    moviesLoaded: computed(() => state.moviesLoadedState.value),
    loadError: computed(() => state.loadErrorState.value ?? state.detailErrorState.value),
    trashedMovies: computed(() => state.trashedMoviesState.value),
    libraryStats: computed(() => {
      const loc = i18n.global.locale.value as string
      return buildSettingsDashboardStats(state.moviesState.value, state.curatedFramesCountState.value, loc)
    }),
    savedViews: computed(() => state.savedViewsState.value),

    /** 450 毫秒内合并，连续事件也会定期提交，避免持续刮削推迟所有刷新。 */
    reloadMoviesFromApi(movieIds) {
      if (!movieIds?.length) fullRefresh = true
      for (const id of movieIds ?? []) {
        if (fullRefresh) break
        if (id.trim()) refreshIDs.add(id.trim())
        if (refreshIDs.size > 50) fullRefresh = true
      }
      reloadMoviesDebounce ??= setTimeout(flushMovieRefresh, 450)
      return new Promise<void>((resolve) => {
        // 同批调用者共享一次网络更新。
        refreshWaiters.push(resolve)
      })
    },

    async listMoviesForExport() {
      try {
        const movies = await state.activeCache.load(true)
        state.loadErrorState.value = null
        return movies
      } catch (err) {
        setLoadError(state, err, "library.loadFailed")
        console.error("[web-library-service] failed to load movies for export", err)
        throw err
      }
    },

    async ensureTrashLoaded() {
      try {
        await state.trashCache.load()
        state.loadErrorState.value = null
      } catch (err) {
        setLoadError(state, err, "library.loadFailed")
        console.error("[web-library-service] failed to load trashed movies", err)
      }
    },

    async refreshSavedViews() {
      const dto = await api.listSavedViews()
      state.savedViewsState.value = [...dto.items]
    },

    async createSavedView(name: string, filters: SavedViewFiltersV1) {
      const created = await api.createSavedView({ name, filters })
      state.savedViewsState.value = [...state.savedViewsState.value, created].sort(
        (left, right) => left.sortOrder - right.sortOrder,
      )
      return created
    },

    async updateSavedView(id: string, patch: { name?: string; filters?: SavedViewFiltersV1 }) {
      const updated = await api.patchSavedView(id, patch)
      state.savedViewsState.value = state.savedViewsState.value.map((item) =>
        item.id === updated.id ? updated : item,
      )
      return updated
    },

    async deleteSavedView(id: string) {
      await api.deleteSavedView(id)
      state.savedViewsState.value = state.savedViewsState.value
        .filter((item) => item.id !== id)
        .map((item, sortOrder) => ({ ...item, sortOrder }))
    },

    async reorderSavedViews(ids: string[]) {
      const dto = await api.reorderSavedViews({ ids })
      state.savedViewsState.value = [...dto.items]
    },

    async refreshMovieMetadata(movieId: string) {
      return await api.refreshMovieMetadata(movieId)
    },

    /** 请求服务端合成多帧封面预览。 */
    async previewMovieUserCover(movieId: string, body: PreviewMovieUserCoverBody) {
      return await api.previewMovieUserCover(movieId, body)
    },

    /** 保存用户封面并刷新列表里的海报地址。 */
    async setMovieUserCover(movieId: string, body: SetMovieUserCoverBody) {
      return await applyWebUserCover(await api.setMovieUserCover(movieId, body))
    },

    /** 恢复刮削封面并刷新列表里的海报地址。 */
    async restoreMovieUserCover(movieId: string) {
      return await applyWebUserCover(await api.restoreMovieUserCover(movieId))
    },

    async revealMovieInFileManager(movieId: string): Promise<void> {
      await api.revealMovieInFileManager(movieId)
    },

    getMovieById,

    async loadMovieDetail(movieId: string) {
      return await loadMovieDetail(movieId)
    },

    /** 多文件作品补齐文件详情，单文件保留轻量缓存路径。 */
    async ensureMovieCached(movieId: string) {
      const trimmed = movieId.trim()
      if (!trimmed) return
      if (
        state.moviesState.value.some(/* 适配文件身份及当前浏览类别的共享资料。 */ (m) => m.id === trimmed && ((m.fileCount ?? 1) <= 1 || m.files !== undefined)) ||
        state.trashedMoviesState.value.some(/* 适配文件身份及当前浏览类别的共享资料。 */ (m) => m.id === trimmed && ((m.fileCount ?? 1) <= 1 || m.files !== undefined))
      ) {
        return
      }
      // Deep links (sidebar resume chip, external URLs) previously waited for
      // the full paginated library load before the player page could mount.
      // Resolve the single detail request first; it merges the movie into the
      // list state, and the full library load stays a rare fallback.
      const movie = await loadMovieDetail(trimmed)
      if (movie) return
      await ensureLoaded()
    },

    /** 在相同浏览类别内选择演员相关作品。 */
    getRelatedMovies(movieId, limit = 6) {
      const id = movieId.trim()
      const source = state.moviesState.value.find((movie) => movie.id === id)
      if (!source) return []
      const actors = new Set(
        source.actors.map((actor) => actor.trim().toLocaleLowerCase()).filter(Boolean),
      )
      if (actors.size === 0) return []
      return state.moviesState.value
        .filter(
          /* 适配文件身份及当前浏览类别的共享资料。 */ (movie) =>
            movie.id !== id &&
            isFC2MovieCode(movie.code) === isFC2MovieCode(source.code) &&
            movie.actors.some((actor) => actors.has(actor.trim().toLocaleLowerCase())),
        )
        .slice(0, Math.max(0, limit))
    },

    patchMovie,

    async toggleFavorite(movieId, nextValue) {
      const id = movieId.trim()
      const movie = state.moviesState.value.find((m) => m.id === id)
      const target = typeof nextValue === "boolean" ? nextValue : !(movie?.isFavorite ?? false)
      return await patchMovie(id, { isFavorite: target })
    },

    listTrashedMovieFiles,

    /** 写回最新详情，防止先前发出的读取覆盖更新。 */
    async setMovieFileLtx(movieId, fileId, manual) {
      const result = await setMovieFileLtx(movieId, fileId, manual)
      await pendingMovieDetailLoads.get(movieId)
      const movie = getMovieById(movieId)
      if (!movie?.files?.some(/* 文件可能已被回收。 */ f => f.id === fileId)) return loadMovieDetail(movieId)
      const files = movie.files.map(/* 仅修改目标文件的来源。 */ file => file.id === fileId
        ? { ...file, ltxAuto: result.ltxAuto, ltxManual: result.ltxManual } : file)
      const updated = { ...movie, files, hasLtx: result.hasLtx }
      mergeMovieIntoListState(updated)
      return updated
    },

    /** 写入后等待先前读取结束，再用最新的详情覆盖列表及续播缓存。 */
    async changeMovieFile(change) {
      await changeMovieFile(change)
      await pendingMovieDetailLoads.get(change.movieId)
      const [movie] = await Promise.all([loadMovieDetail(change.movieId), hydratePlaybackProgress()])
      return movie
    },

    async deleteMovie(movieId: string) {
      const id = movieId.trim()
      await api.deleteMovie(id)
      state.activeCache.record(id, null)
      state.moviesState.value = state.moviesState.value.filter((m) => m.id !== id)
      try {
        await state.trashCache.load(true)
      } catch {
        // 忽略回收站刷新失败，主列表已一致
      }
    },

    async restoreMovie(movieId: string) {
      const id = movieId.trim()
      await api.restoreMovie(id)
      await reloadMoviesFromApiImmediate({ includeTrash: true })
    },

    async deleteMoviePermanently(movieId: string) {
      const id = movieId.trim()
      await api.deleteMovie(id, { permanent: true })
      state.trashCache.record(id, null)
      state.trashedMoviesState.value = state.trashedMoviesState.value.filter((m) => m.id !== id)
    },

    mergeMovieIntoCache(movie: Movie) {
      mergeMovieIntoListState(movie)
    },

    async getMovieComment(movieId: string) {
      return await api.getMovieComment(movieId.trim())
    },

    async putMovieComment(movieId: string, body) {
      return await api.putMovieComment(movieId.trim(), body)
    },

    async setMovieFieldProtection(movieId, body) {
      const dto = await api.setMovieFieldProtection(movieId, body)
      const mapped = mapMovieDetail(dto)
      mergeMovieIntoListState(mapped)
      return mapped
    },
  }

  return {
    contract,
    reloadMoviesFromApiImmediate,
    ensureLoaded,
    mergeMovieIntoListState,
    loadMovieDetail,
    refreshCuratedFramesCountFromApi,
  }
}
