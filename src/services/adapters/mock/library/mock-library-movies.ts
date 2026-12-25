import { computed } from "vue"
import type {
  MovieCommentDTO,
  PatchMovieBody,
  PreviewMovieUserCoverBody,
  PutMovieCommentBody,
  SavedViewDTO,
  SavedViewFiltersV1,
  SetMovieUserCoverBody,
} from "@/api/types"
import { reconcileMockFileProgress } from "@/lib/playback-progress-storage"
import { mockFileLtx } from "./mock-library-seeds"
import type { Movie, MovieFile, TrashedMovieFile } from "@/domain/movie/types"
import { i18n } from "@/i18n"
import { countCuratedFrames, getCuratedFrameImageBlob } from "@/lib/curated-frames/db"
import { bumpMovieImageVersion } from "@/lib/image-version"
import { buildSettingsDashboardStats } from "@/lib/library-stats"
import { upsertMockMoviePrefs } from "@/lib/mock-movie-prefs-storage"
import { isFC2MovieCode } from "@/lib/movie-category"
import { getLocalMovieComment, putLocalMovieComment } from "@/lib/movie-comment-local-storage"
import {
  normalizeSavedViewFiltersV1,
  normalizeSavedViewName,
  normalizedSavedViewNameKey,
} from "@/lib/saved-view-model"
import { loadLocalSavedViews, saveLocalSavedViews } from "@/lib/saved-views-local-storage"
import { bakeFrameBlobs, cropBlobToDataUrl } from "@/lib/user-cover-bake"
import type { LibraryMoviesContract } from "@/services/contracts/library/movies-contract"
import { mockHttpError } from "./mock-library-seeds"
import type { MockLibraryState } from "./mock-library-state"

function newMockSavedViewID(): string {
  const uuid = globalThis.crypto?.randomUUID?.()
  return `view_${uuid ?? `${Date.now()}_${Math.random().toString(16).slice(2)}`}`
}

/** 把图片字节转成可直接显示的数据地址。 */
function blobToDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    // 读完后交给封面地址。
    reader.onload = () => resolve(String(reader.result))
    // 读取失败时把原因交给封面保存流程。
    reader.onerror = () => reject(reader.error ?? new Error("read failed"))
    reader.readAsDataURL(blob)
  })
}

export function createMockLibraryMovies(state: MockLibraryState) {
  const recycled = new Map<string, TrashedMovieFile & { original: MovieFile }>()
  const mockUserCoverOriginals = new Map<string, { coverUrl?: string; thumbUrl?: string }>()
  const mockUserCoverPreviews = new Map<string, { imagePath: string; wall?: string }>()

  async function refreshCuratedFramesCountMock() {
    try {
      state.curatedFramesCountState.value = await countCuratedFrames()
    } catch {
      state.curatedFramesCountState.value = 0
    }
  }

  function persistMockSavedViews(items: SavedViewDTO[]) {
    state.savedViewsMock.value = items.map((item, sortOrder) => ({ ...item, sortOrder }))
    saveLocalSavedViews(
      state.savedViewsMock.value,
      typeof localStorage === "undefined" ? undefined : localStorage,
    )
  }

  function applyMockPatchMovie(movieId: string, body: PatchMovieBody): Movie | undefined {
    const id = movieId.trim()
    const idx = state.moviesState.value.findIndex((m) => m.id === id)
    if (idx < 0) {
      return undefined
    }
    const cur = state.moviesState.value[idx]
    const next: Movie = { ...cur }
    if (body.isFavorite !== undefined) {
      next.isFavorite = body.isFavorite
    }
    if (body.rating !== undefined) {
      if (body.rating === null) {
        next.userRating = undefined
        next.rating = next.metadataRating ?? cur.rating
      } else {
        next.userRating = body.rating
        next.rating = body.rating
        if (next.metadataRating === undefined) {
          next.metadataRating = cur.rating
        }
      }
    }
    if (body.userTags !== undefined) {
      next.userTags = [...body.userTags]
    }
    if (body.metadataTags !== undefined) {
      next.tags = [...body.metadataTags]
    }

    const touchDisplayFallback = () => {
      if (!next.displayScrapeFallback) {
        next.displayScrapeFallback = {
          title: cur.title,
          studio: cur.studio,
          summary: cur.summary,
          releaseDate: cur.releaseDate,
          runtimeMinutes: cur.runtimeMinutes,
          year: cur.year,
        }
      }
    }

    if (body.userTitle !== undefined) {
      if (body.userTitle === null || body.userTitle === "") {
        const fb = next.displayScrapeFallback
        next.title = fb?.title ?? cur.title
      } else {
        touchDisplayFallback()
        next.title = body.userTitle
      }
    }
    if (body.userStudio !== undefined) {
      if (body.userStudio === null || body.userStudio === "") {
        const fb = next.displayScrapeFallback
        next.studio = fb?.studio ?? cur.studio
      } else {
        touchDisplayFallback()
        next.studio = body.userStudio
      }
    }
    if (body.userSummary !== undefined) {
      if (body.userSummary === null || body.userSummary === "") {
        const fb = next.displayScrapeFallback
        next.summary = fb?.summary ?? cur.summary
      } else {
        touchDisplayFallback()
        next.summary = body.userSummary
      }
    }
    if (body.userReleaseDate !== undefined) {
      if (body.userReleaseDate === null || body.userReleaseDate === "") {
        const fb = next.displayScrapeFallback
        next.releaseDate = fb?.releaseDate
        next.year = fb?.year ?? cur.year
      } else {
        touchDisplayFallback()
        next.releaseDate = body.userReleaseDate
        const y = parseInt(body.userReleaseDate.slice(0, 4), 10)
        if (!Number.isNaN(y) && y >= 1800 && y <= 3000) {
          next.year = y
        }
      }
    }
    if (body.userRuntimeMinutes !== undefined) {
      if (body.userRuntimeMinutes === null) {
        const fb = next.displayScrapeFallback
        next.runtimeMinutes = fb?.runtimeMinutes ?? cur.runtimeMinutes
      } else {
        touchDisplayFallback()
        next.runtimeMinutes = body.userRuntimeMinutes
      }
    }

    state.moviesState.value = state.moviesState.value.map((m, i) => (i === idx ? next : m))

    const prefsPatch: {
      isFavorite?: boolean
      userRating?: number | null
      userTags?: string[]
      metadataTags?: string[]
    } = {}
    if (body.isFavorite !== undefined) {
      prefsPatch.isFavorite = next.isFavorite
    }
    if (body.rating !== undefined) {
      prefsPatch.userRating = body.rating === null ? null : body.rating
    }
    if (body.userTags !== undefined) {
      prefsPatch.userTags = next.userTags
    }
    if (body.metadataTags !== undefined) {
      prefsPatch.metadataTags = next.tags
    }
    if (Object.keys(prefsPatch).length > 0) {
      upsertMockMoviePrefs(id, prefsPatch)
    }

    return next
  }

  /** 在 Mock 影片列表里替换一部作品并刷新海报。 */
  function replaceMockMovieCover(movieId: string, patch: Partial<Movie>): Movie {
    const index = state.moviesState.value.findIndex((movie) => movie.id === movieId)
    if (index < 0) throw mockHttpError(404, "COMMON_NOT_FOUND")
    const next = { ...state.moviesState.value[index], ...patch }
    state.moviesState.value = state.moviesState.value.map((movie, itemIndex) => (itemIndex === index ? next : movie))
    bumpMovieImageVersion(movieId)
    return next
  }

  /** 记住第一次设置用户封面之前的刮削地址。 */
  function rememberMockScrapedCover(movie: Movie) {
    if (!mockUserCoverOriginals.has(movie.id)) {
      mockUserCoverOriginals.set(movie.id, { coverUrl: movie.coverUrl, thumbUrl: movie.thumbUrl })
    }
  }

  const contract: LibraryMoviesContract = {
    movies: computed(() => state.moviesState.value.filter((m) => !m.trashedAt?.trim())),
    moviesLoaded: computed(() => true),
    loadError: computed(() => null),
    trashedMovies: computed(() =>
      state.moviesState.value
        .filter((m) => Boolean(m.trashedAt?.trim()))
        .slice()
        .sort((a, b) => (b.trashedAt ?? "").localeCompare(a.trashedAt ?? "")),
    ),
    libraryStats: computed(() =>
      buildSettingsDashboardStats(
        state.moviesState.value.filter((m) => !m.trashedAt?.trim()),
        state.curatedFramesCountState.value,
        i18n.global.locale.value as string,
      ),
    ),
    savedViews: computed(() => state.savedViewsMock.value),

    async reloadMoviesFromApi() {
      // Mock: 列表为本地种子，无远端同步。
    },

    async listMoviesForExport() {
      return state.moviesState.value.filter((movie) => !movie.trashedAt?.trim())
    },

    async ensureTrashLoaded() {
      // Mock: trash list is already derived from in-memory state.
    },

    async refreshSavedViews() {
      state.savedViewsMock.value = loadLocalSavedViews(
        typeof localStorage === "undefined" ? undefined : localStorage,
      )
    },

    async createSavedView(name: string, filters: SavedViewFiltersV1): Promise<SavedViewDTO> {
      if (state.savedViewsMock.value.length >= 50) {
        throw mockHttpError(409, "SAVED_VIEW_LIMIT_REACHED", "saved view limit reached")
      }
      let normalizedName: string
      let normalizedFilters: SavedViewFiltersV1
      try {
        normalizedName = normalizeSavedViewName(name)
        normalizedFilters = normalizeSavedViewFiltersV1(filters)
      } catch (error) {
        throw mockHttpError(400, "SAVED_VIEW_INVALID", error instanceof Error ? error.message : "invalid saved view")
      }
      const nameKey = normalizedSavedViewNameKey(normalizedName)
      if (state.savedViewsMock.value.some((item) => normalizedSavedViewNameKey(item.name) === nameKey)) {
        throw mockHttpError(409, "SAVED_VIEW_NAME_CONFLICT", "saved view name already exists")
      }
      const now = new Date().toISOString()
      const created: SavedViewDTO = {
        id: newMockSavedViewID(),
        name: normalizedName,
        filters: normalizedFilters,
        sortOrder: state.savedViewsMock.value.length,
        createdAt: now,
        updatedAt: now,
      }
      persistMockSavedViews([...state.savedViewsMock.value, created])
      return created
    },

    async updateSavedView(
      id: string,
      patch: { name?: string; filters?: SavedViewFiltersV1 },
    ): Promise<SavedViewDTO> {
      const index = state.savedViewsMock.value.findIndex((item) => item.id === id.trim())
      if (index < 0) {
        throw mockHttpError(404, "COMMON_NOT_FOUND", "saved view not found")
      }
      const current = state.savedViewsMock.value[index]!
      let name = current.name
      let filters = current.filters
      try {
        if (patch.name !== undefined) name = normalizeSavedViewName(patch.name)
        if (patch.filters !== undefined) filters = normalizeSavedViewFiltersV1(patch.filters)
      } catch (error) {
        throw mockHttpError(400, "SAVED_VIEW_INVALID", error instanceof Error ? error.message : "invalid saved view")
      }
      const nameKey = normalizedSavedViewNameKey(name)
      if (
        state.savedViewsMock.value.some(
          (item, itemIndex) => itemIndex !== index && normalizedSavedViewNameKey(item.name) === nameKey,
        )
      ) {
        throw mockHttpError(409, "SAVED_VIEW_NAME_CONFLICT", "saved view name already exists")
      }
      const updated: SavedViewDTO = {
        ...current,
        name,
        filters,
        updatedAt: new Date().toISOString(),
      }
      persistMockSavedViews(
        state.savedViewsMock.value.map((item, itemIndex) => (itemIndex === index ? updated : item)),
      )
      return updated
    },

    async deleteSavedView(id: string) {
      const trimmed = id.trim()
      if (!state.savedViewsMock.value.some((item) => item.id === trimmed)) {
        throw mockHttpError(404, "COMMON_NOT_FOUND", "saved view not found")
      }
      persistMockSavedViews(state.savedViewsMock.value.filter((item) => item.id !== trimmed))
    },

    async reorderSavedViews(ids: string[]) {
      const currentIDs = new Set(state.savedViewsMock.value.map((item) => item.id))
      const requested = new Set(ids)
      if (
        ids.length !== state.savedViewsMock.value.length ||
        requested.size !== ids.length ||
        ids.some((id) => !currentIDs.has(id))
      ) {
        throw mockHttpError(400, "SAVED_VIEW_INVALID", "saved view order must contain every view exactly once")
      }
      const byID = new Map(state.savedViewsMock.value.map((item) => [item.id, item]))
      persistMockSavedViews(ids.map((id) => byID.get(id)!))
    },

    async refreshMovieMetadata() {
      return null
    },

    /** 用本地萃取帧在画布上合成预览。 */
    async previewMovieUserCover(movieId: string, body: PreviewMovieUserCoverBody) {
      const imagePath = await bakeFrameBlobs({
        canvasWidth: body.canvasWidth,
        canvasHeight: body.canvasHeight,
        items: body.items,
        centerCrop: !!body.wallItems,
        blobFor: getCuratedFrameImageBlob,
      })
      const previewToken = `mock-${movieId}-${Date.now()}`
      const wall = body.wallItems && await bakeFrameBlobs({
        canvasWidth: 800, canvasHeight: 1200, items: body.wallItems, centerCrop: true, blobFor: getCuratedFrameImageBlob,
      })
      mockUserCoverPreviews.set(previewToken, { imagePath, wall })
      return { previewToken, width: body.canvasWidth, height: body.canvasHeight, imagePath }
    },

    /** 用单帧裁切或已合成预览替换 Mock 海报，并保留刮削地址。 */
    async setMovieUserCover(movieId: string, body: SetMovieUserCoverBody) {
      const current = state.moviesState.value.find((movie) => movie.id === movieId)
      if (!current) throw mockHttpError(404, "COMMON_NOT_FOUND")
      rememberMockScrapedCover(current)
      const updatedAt = new Date().toISOString()
      if (body.sourceKind === "single_frame") {
        const blob = await getCuratedFrameImageBlob(body.frameId ?? "")
        if (!blob) throw mockHttpError(404, "USER_COVER_FRAME_NOT_FOUND")
        const coverUrl = await blobToDataUrl(blob)
        const thumbUrl = await cropBlobToDataUrl(blob, body.crop)
        return replaceMockMovieCover(movieId, {
          coverUrl,
          thumbUrl,
          userCover: { sourceKind: "single_frame", updatedAt },
        })
      }
      const preview = mockUserCoverPreviews.get(body.previewToken ?? "")
      if (!preview) throw mockHttpError(409, "USER_COVER_PREVIEW_EXPIRED")
      const { imagePath, wall } = preview
      const thumbUrl = wall ?? await cropBlobToDataUrl(await (await fetch(imagePath)).blob(), body.crop)
      mockUserCoverPreviews.delete(body.previewToken ?? "")
      return replaceMockMovieCover(movieId, {
        coverUrl: imagePath,
        thumbUrl,
        userCover: { sourceKind: "composition", updatedAt },
      })
    },

    /** 把 Mock 海报恢复成设置用户封面之前的刮削地址。 */
    async restoreMovieUserCover(movieId: string) {
      const original = mockUserCoverOriginals.get(movieId)
      if (!original) throw mockHttpError(404, "COMMON_NOT_FOUND")
      mockUserCoverOriginals.delete(movieId)
      return replaceMockMovieCover(movieId, {
        coverUrl: original.coverUrl,
        thumbUrl: original.thumbUrl,
        userCover: undefined,
      })
    },

    async revealMovieInFileManager() {
      throw mockHttpError(501, "MOCK_REVEAL_NOT_SUPPORTED")
    },

    async ensureMovieCached() {
      // Mock 数据全在内存，无需远程补全。
    },

    getMovieById(movieId) {
      const id = movieId?.trim()
      if (!id) return undefined
      return state.moviesState.value.find((movie) => movie.id === id)
    },

    async loadMovieDetail(movieId: string) {
      const id = movieId.trim()
      if (!id) return undefined
      await Promise.resolve()
      return state.moviesState.value.find((movie) => movie.id === id)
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
          /* 根据当前文件和作品资料生成一致的演示结果。 */ (movie) =>
            movie.id !== id &&
              isFC2MovieCode(movie.code) === isFC2MovieCode(source.code) &&
            !movie.trashedAt?.trim() &&
            movie.actors.some((actor) => actors.has(actor.trim().toLocaleLowerCase())),
        )
        .slice(0, Math.max(0, limit))
    },

    async patchMovie(movieId, body) {
      return applyMockPatchMovie(movieId, body)
    },

    async toggleFavorite(movieId, nextValue) {
      const id = movieId.trim()
      const currentMovie = state.moviesState.value.find((movie) => movie.id === id)
      if (!currentMovie) {
        return undefined
      }
      const targetValue = typeof nextValue === "boolean" ? nextValue : !currentMovie.isFavorite
      return applyMockPatchMovie(id, { isFavorite: targetValue })
    },

    /** 演示环境仅操作内存对象，回收站按最近回收时间排序。 */
    async listTrashedMovieFiles(offset = 0) {
      const rows = Array.from(recycled.values()).reverse().map(/* 整片回收后锁定单文件操作。 */ (row) => ({
        ...row, movieTrashed: Boolean(state.moviesState.value.find(/* 匹配所属影片。 */ m => m.id === row.movieId)?.trashedAt),
      }))
      return { items: rows.slice(offset, offset + 50), hasMore: rows.length > offset + 50 }
    },

    /** 按文件 ID 记录手动标记，回收与恢复仍使用原对象的来源。 */
    async setMovieFileLtx(movieId, fileId, manual) {
      const movie = state.moviesState.value.find(/* 仅匹配未回收的影片。 */ m => m.id === movieId && !m.trashedAt)
      if (!movie?.files?.some(/* 只允许目标作品下的文件。 */ f => f.id === fileId)) throw mockHttpError(404, "MOVIE_FILE_CONFLICT")
      const files = movie.files.map(/* 其他文件的标记保持不变。 */ f => f.id === fileId ? { ...f, ltxManual: mockFileLtx(fileId, manual) } : f)
      const updated = { ...movie, files, hasLtx: files.some(/* 任一来源有效。 */ f => f.ltxAuto || f.ltxManual) }
      state.moviesState.value = state.moviesState.value.map(/* 同步列表与详情。 */ m => m.id === movieId ? updated : m)
      return updated
    },

    /** 保留同一份文件身份，模拟回收、恢复和仅移除指定文件。 */
    async changeMovieFile(change) {
      const movie = state.moviesState.value.find(/* 核对作品身份。 */ m => m.id === change.movieId)
      if (!movie || movie.trashedAt) throw mockHttpError(409, "MOVIE_FILE_CONFLICT")
      let files = [...(movie.files ?? [])]
      if (change.action === "trash") {
        const file = files.find(/* 不按文件名删除。 */ f => f.id === change.fileId)
        if (!file) throw mockHttpError(409, "MOVIE_FILE_CONFLICT")
        if (files.length < 2) throw mockHttpError(409, "MOVIE_FILE_LAST")
        recycled.set(file.id, { ...file, original: file, movieId: movie.id, code: movie.code, trashedAt: new Date().toISOString(), movieTrashed: false, purgePending: false })
        files = files.filter(/* 仅移除所选项。 */ f => f.id !== file.id)
      } else {
        const file = recycled.get(change.fileId)
        if (!file || file.movieId !== movie.id || file.trashedAt !== change.trashedAt) throw mockHttpError(409, "MOVIE_FILE_CONFLICT")
        if (change.action === "restore") {
          files.push(file.original)
          files.sort(/* 恢复原有分部顺序。 */ (a,b) => a.partIndex - b.partIndex || a.fileName.localeCompare(b.fileName) || a.location.localeCompare(b.location))
        }
        if (change.action === "purge") mockFileLtx(file.id, false)
        recycled.delete(file.id)
      }
      const updated = { ...movie, files, hasLtx: files.some(/* 回收项不计入。 */ f => f.ltxAuto || f.ltxManual), fileCount: files.length, location: files[0]?.location ?? movie.location }
      state.moviesState.value = state.moviesState.value.map(/* 刷新详情和列表。 */ m => m.id === movie.id ? updated : m)
      reconcileMockFileProgress(movie.id, files.map(/* 仅让在库文件参与续播。 */ f => f.id), change.action === "purge" ? change.fileId : undefined)
      return updated
    },

    async deleteMovie(movieId: string) {
      const id = movieId.trim()
      const idx = state.moviesState.value.findIndex((m) => m.id === id)
      if (idx < 0) return
      const ts = new Date().toISOString()
      state.moviesState.value = state.moviesState.value.map((m, i) =>
        i === idx ? { ...m, trashedAt: ts } : m,
      )
    },

    async restoreMovie(movieId: string) {
      const id = movieId.trim()
      state.moviesState.value = state.moviesState.value.map((m) =>
        m.id === id ? { ...m, trashedAt: undefined } : m,
      )
    },

    async deleteMoviePermanently(movieId: string) {
      if (Array.from(recycled.values()).some(/* 单独回收的文件须先处理。 */ f => f.movieId === movieId)) throw mockHttpError(409, "MOVIE_FILE_CONFLICT")
      const id = movieId.trim()
      state.moviesState.value = state.moviesState.value.filter((m) => m.id !== id)
    },

    mergeMovieIntoCache() {
      // Mock：无中央 HTTP 缓存；持久化由 localStorage 在 applyMockPatchMovie 中处理。
    },

    async getMovieComment(movieId: string): Promise<MovieCommentDTO> {
      return getLocalMovieComment(movieId.trim())
    },

    async putMovieComment(movieId: string, body: PutMovieCommentBody): Promise<MovieCommentDTO> {
      return putLocalMovieComment(movieId.trim(), body.body)
    },

    async setMovieFieldProtection(): Promise<undefined> {
      return undefined
    },
  }

  return { contract, refreshCuratedFramesCountMock }
}
