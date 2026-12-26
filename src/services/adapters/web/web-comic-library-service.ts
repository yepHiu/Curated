import { computed, ref, shallowRef, type Ref } from "vue"
import { comicApi } from "@/api/comic-endpoints"
import type {
  ComicBookDetailDTO,
  ComicBookListItemDTO,
  ComicCacheStatusDTO,
  LibraryPathStorageStatusDTO,
  ComicLibraryPathDTO,
  ComicPageDTO,
  ComicReadingPreferencesDTO,
  ComicReadingProgressDTO,
  PatchComicBookBody,
  PutBookCommentBody,
  PutComicReadingPreferencesBody,
  SettingsDTO,
  TaskDTO,
} from "@/api/types"
import type {
  ComicBook,
  ComicCacheSettings,
  ComicLibrarySetting,
  ComicListParams,
  ComicPatch,
  ComicReaderSettings,
} from "@/domain/comic/types"
import type { ComicLibraryService } from "@/services/contracts/comic-library-service"

const LIST_BATCH_SIZE = 500

const comicsState: Ref<ComicBook[]> = shallowRef([])
let libraryGeneration = 0
let listRequest = 0
const comicsLoadedState = ref(false)
const comicSettingsHydratedState = ref(false)
const loadErrorState = ref<string | null>(null)
const comicLibraryEnabledState = ref(false)
const autoComicLibraryWatchState = ref(true)
const comicLibraryPathsState = ref<ComicLibrarySetting[]>([])
const comicLibraryPathStorageStatusesState: Ref<LibraryPathStorageStatusDTO[]> = ref([])
const defaultComicImportLibraryPathIdState = ref("")
const comicReaderState = ref<ComicReaderSettings>({
  mode: "page",
  fit: "contain",
  direction: "rtl",
})
const comicCacheState = ref<ComicCacheSettings>({
  maxBytes: 2 * 1024 * 1024 * 1024,
})

function formatLoadError(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return fallback
}

function mapComicLibraryPath(dto: ComicLibraryPathDTO): ComicLibrarySetting {
  return {
    id: dto.id,
    path: dto.path,
    title: dto.title,
    firstLibraryScanPending: dto.firstLibraryScanPending,
  }
}

function mapComicPage(dto: ComicPageDTO) {
  return {
    comicId: dto.comicId,
    index: dto.index,
    entryPath: dto.entryPath,
    fileName: dto.fileName,
    imageExt: dto.imageExt,
    width: dto.width,
    height: dto.height,
    imageUrl: dto.imageUrl,
    thumbUrl: dto.thumbUrl,
  }
}

function mapComicListItem(dto: ComicBookListItemDTO): ComicBook {
  return {
    id: dto.id,
    title: dto.title,
    tags: [...(dto.tags ?? [])],
    rating: dto.rating ?? null,
    isFavorite: Boolean(dto.isFavorite),
    readStatus: dto.readStatus,
    pageCount: dto.pageCount,
    currentPageIndex: dto.currentPageIndex,
    coverUrl: dto.coverUrl,
    originalTitle: dto.originalTitle,
    metadata: dto.metadata,
    sourceFileName: dto.sourceFileName,
    location: dto.location,
    addedAt: dto.addedAt,
    updatedAt: dto.updatedAt,
    lastReadAt: dto.lastReadAt,
    completedAt: dto.completedAt,
  }
}

function mapComicDetail(dto: ComicBookDetailDTO): ComicBook {
  return {
    ...mapComicListItem(dto),
    pages: (dto.pages ?? []).map(mapComicPage),
  }
}

/** 把设置 DTO 写入漫画库前端状态，并标记设置已hydrate。 */
function applySettingsFromDTO(settings: SettingsDTO) {
  comicLibraryEnabledState.value = Boolean(settings.comicLibraryEnabled)
  autoComicLibraryWatchState.value = settings.autoComicLibraryWatch ?? true
  comicLibraryPathsState.value = (settings.comicLibraryPaths ?? []).map(mapComicLibraryPath)
  defaultComicImportLibraryPathIdState.value =
    settings.defaultComicImportLibraryPathId?.trim() ?? ""
  comicReaderState.value = {
    mode: settings.comicReader?.mode ?? "page",
    fit: settings.comicReader?.fit ?? "contain",
    direction: settings.comicReader?.direction ?? "rtl",
  }
  comicCacheState.value = {
    maxBytes: Number(settings.comicCache?.maxBytes ?? 2 * 1024 * 1024 * 1024),
  }
  comicSettingsHydratedState.value = true
}

function mergeComicIntoCache(comic: ComicBook) {
  const idx = comicsState.value.findIndex((item) => item.id === comic.id)
  if (idx >= 0) {
    comicsState.value = comicsState.value.map((item, index) =>
      index === idx ? { ...item, ...comic } : item,
    )
    return
  }
  comicsState.value = [...comicsState.value, comic]
}

function applyProgressToCache(progress: ComicReadingProgressDTO) {
  const id = progress.comicId.trim()
  if (!id) return
  comicsState.value = comicsState.value.map((comic) => {
    if (comic.id !== id) return comic
    return {
      ...comic,
      currentPageIndex: progress.pageIndex,
      readStatus: progress.completed ? "read" : progress.pageIndex > 0 ? "reading" : "unread",
      lastReadAt: progress.updatedAt,
      completedAt: progress.completed ? progress.updatedAt : undefined,
    }
  })
}

/** 把前端漫画补丁转成 PATCH body；清除评分时同时带 ratingSet。 */
function patchToBody(patch: ComicPatch): PatchComicBookBody {
  const body: PatchComicBookBody = {}
  if (patch.title !== undefined) {
    body.title = patch.title
  }
  if (patch.tags !== undefined) {
    body.tags = [...patch.tags]
  }
  if (patch.favorite !== undefined) {
    body.favorite = patch.favorite
  }
  if (patch.rating !== undefined) {
    body.ratingSet = true
    if (patch.rating === null) {
      body.ratingClear = true
    } else {
      body.rating = patch.rating
    }
  }
  return body
}

/** 按 500 本一批拉完漫画列表；调用方显式传 limit 时只拉一页。 */
async function fetchPagedComics(params: ComicListParams = {}, isCurrent: () => boolean = () => true): Promise<ComicBook[]> {
  const first = await comicApi.listComics({
    ...params,
    limit: params.limit ?? LIST_BATCH_SIZE,
    offset: params.offset ?? 0,
  })
  if (!isCurrent()) return []
  const all = first.items.map(mapComicListItem)
  comicsState.value = all
  comicsLoadedState.value = true
  loadErrorState.value = null

  if (params.limit !== undefined) {
    return all
  }

  let offset = all.length
  while (offset < first.total) {
    const page = await comicApi.listComics({
      ...params,
      limit: LIST_BATCH_SIZE,
      offset,
    })
    if (!isCurrent()) return []
    const batch = page.items.map(mapComicListItem)
    if (batch.length === 0) break
    all.push(...batch)
    comicsState.value = [...all]
    offset += batch.length
  }
  return all
}

function createWebComicLibraryService(): ComicLibraryService {
  // 同一本书的进度按翻页顺序提交。快速退出后，详情读取也等待最后一次写入。
  const progressWrites = new Map<string, Promise<void>>()

  function enqueueProgress<T>(id: string, write: () => Promise<T>): Promise<T> {
    const previous = progressWrites.get(id)
    const result = previous ? previous.then(write) : write()
    // 失败交给写入方处理，不能阻止后续保存或详情读取。
    const done = result.then(() => {}, () => {})
    progressWrites.set(id, done)
    void done.then(() => {
      if (progressWrites.get(id) === done) progressWrites.delete(id)
    })
    return result
  }

  const impl: ComicLibraryService = {
    comics: computed(() => comicsState.value),
    comicsLoaded: computed(() => comicsLoadedState.value),
    loadError: computed(() => loadErrorState.value),
    comicLibraryEnabled: computed(() => comicLibraryEnabledState.value),
    autoComicLibraryWatch: computed(() => autoComicLibraryWatchState.value),
    comicLibraryPaths: computed(() => comicLibraryPathsState.value),
    comicLibraryPathStorageStatuses: computed(() => comicLibraryPathStorageStatusesState.value),
    defaultComicImportLibraryPathId: computed(() => defaultComicImportLibraryPathIdState.value),
    comicReader: computed(() => comicReaderState.value),
    comicCache: computed(() => comicCacheState.value),

    async refreshSettings() {
      const settings = await comicApi.getSettings()
      applySettingsFromDTO(settings)
    },

    async checkComicLibraryPathStorageStatus(libraryPathIds?: string[]) {
      const cleaned = libraryPathIds?.map((id) => id.trim()).filter(Boolean) ?? []
      const dto = await comicApi.checkComicLibraryPathStorageStatus(
        cleaned.length > 0 ? { libraryPathIds: cleaned } : undefined,
      )
      if (cleaned.length === 0) {
        comicLibraryPathStorageStatusesState.value = dto.items ?? []
        return
      }
      const next = new Map(
        comicLibraryPathStorageStatusesState.value.map((item) => [item.libraryPathId, item]),
      )
      for (const item of dto.items ?? []) {
        next.set(item.libraryPathId, item)
      }
      comicLibraryPathStorageStatusesState.value = [...next.values()]
    },

    async setComicLibraryEnabled(value: boolean) {
      comicLibraryEnabledState.value = value
      const settings = await comicApi.patchComicSettings({ comicLibraryEnabled: value })
      applySettingsFromDTO(settings)
    },

    async setAutoComicLibraryWatch(value: boolean) {
      autoComicLibraryWatchState.value = value
      const settings = await comicApi.patchComicSettings({ autoComicLibraryWatch: value })
      applySettingsFromDTO(settings)
    },

    async addComicLibraryPath(path: string, title?: string): Promise<TaskDTO | null> {
      const trimmed = path.trim()
      if (!trimmed) return null
      const dto = await comicApi.addComicLibraryPath({
        path: trimmed,
        title: title?.trim() || undefined,
      })
      const nextPath = mapComicLibraryPath(dto)
      comicLibraryPathsState.value = [
        ...comicLibraryPathsState.value.filter((item) => item.id !== nextPath.id),
        nextPath,
      ]
      return null
    },

    async updateComicLibraryPathTitle(id: string, title: string) {
      const dto = await comicApi.updateComicLibraryPathTitle(id.trim(), { title: title.trim() })
      const nextPath = mapComicLibraryPath(dto)
      comicLibraryPathsState.value = comicLibraryPathsState.value.map((item) =>
        item.id === nextPath.id ? nextPath : item,
      )
    },

    async removeComicLibraryPath(id: string) {
      const trimmed = id.trim()
      await comicApi.deleteComicLibraryPath(trimmed)
      comicLibraryPathsState.value = comicLibraryPathsState.value.filter(
        (item) => item.id !== trimmed,
      )
      comicLibraryPathStorageStatusesState.value =
        comicLibraryPathStorageStatusesState.value.filter(
          (status) => status.libraryPathId !== trimmed,
        )
      if (defaultComicImportLibraryPathIdState.value === trimmed) {
        defaultComicImportLibraryPathIdState.value = ""
      }
      libraryGeneration++
      listRequest++
      comicsState.value = []
      comicsLoadedState.value = false
      // Removal has succeeded; a failed refresh must not restore stale cards.
      try { await impl.reloadComicsFromApi() } catch { /* loadError keeps the list retryable. */ }
    },

    async setDefaultComicImportLibraryPathId(id: string) {
      const trimmed = id.trim()
      defaultComicImportLibraryPathIdState.value = trimmed
      const settings = await comicApi.patchComicSettings({
        defaultComicImportLibraryPathId: trimmed,
      })
      applySettingsFromDTO(settings)
    },

    async patchComicReader(patch: Partial<ComicReaderSettings>) {
      const next = { ...comicReaderState.value, ...patch }
      comicReaderState.value = next
      const settings = await comicApi.patchComicSettings({ comicReader: next })
      applySettingsFromDTO(settings)
    },

    async patchComicCache(patch: Partial<ComicCacheSettings>) {
      const next = { ...comicCacheState.value, ...patch }
      comicCacheState.value = next
      const settings = await comicApi.patchComicSettings({ comicCache: next })
      applySettingsFromDTO(settings)
    },

    /** 设置未hydrate时先拉设置；列表已完整则跳过，否则全量分页。 */
    async ensureComicsLoaded() {
      if (!comicSettingsHydratedState.value) {
        await impl.refreshSettings()
      }
      if (comicsLoadedState.value) {
        return
      }
      await impl.reloadComicsFromApi()
    },

    /** 强制全量（或带 limit 的单页）重拉漫画列表。 */
    async reloadComicsFromApi(params?: ComicListParams) {
      const generation = libraryGeneration, request = ++listRequest
      try {
        const next = await fetchPagedComics(params, () => generation === libraryGeneration && request === listRequest)
        if (generation !== libraryGeneration || request !== listRequest) return
        comicsState.value = next
        comicsLoadedState.value = true
        loadErrorState.value = null
      } catch (err) {
        if (generation !== libraryGeneration || request !== listRequest) return
        loadErrorState.value = formatLoadError(err, "Failed to load comics")
        throw err
      }
    },

    getComicById(comicId?: string) {
      const id = comicId?.trim()
      if (!id) return undefined
      return comicsState.value.find((comic) => comic.id === id)
    },

    async loadComicDetail(comicId: string) {
      const id = comicId.trim()
      if (!id) return undefined
      const generation = libraryGeneration
      try {
        const pending = progressWrites.get(id)
        if (pending) await pending
        if (generation !== libraryGeneration) return undefined
        const detail = mapComicDetail(await comicApi.getComic(id))
        if (generation !== libraryGeneration) return undefined
        mergeComicIntoCache(detail)
        loadErrorState.value = null
        return detail
      } catch (err) {
        if (generation !== libraryGeneration) return undefined
        loadErrorState.value = formatLoadError(err, "Failed to load comic")
        return undefined
      }
    },

    async patchComic(comicId: string, patch: ComicPatch) {
      const id = comicId.trim()
      if (!id) return undefined
      const detail = mapComicDetail(await comicApi.patchComic(id, patchToBody(patch)))
      mergeComicIntoCache(detail)
      return detail
    },

    async deleteComic(comicId: string) {
      const id = comicId.trim()
      if (!id) return
      await comicApi.deleteComic(id)
      comicsState.value = comicsState.value.filter((comic) => comic.id !== id)
    },

    async revealComicSource(comicId: string) {
      const id = comicId.trim()
      if (!id) return
      await comicApi.revealComicSource(id)
    },

    async scanComics(paths?: string[]): Promise<TaskDTO | null> {
      const selected = paths?.map((path) => path.trim()).filter(Boolean) ?? []
      return await comicApi.startComicScan(selected.length > 0 ? { paths: selected } : undefined)
    },

    async importComics(files, options): Promise<TaskDTO | null> {
      const selected = files.filter((file) => file.size >= 0)
      if (selected.length === 0) {
        return null
      }
      return await comicApi.importComics(selected, options)
    },

    async getComicProgress(comicId: string) {
      return await comicApi.getComicProgress(comicId.trim())
    },

    async saveComicProgress(comicId: string, pageIndex: number, completed: boolean) {
      const id = comicId.trim()
      const generation = libraryGeneration
      return enqueueProgress(id, async () => {
        const progress = await comicApi.putComicProgress(id, { pageIndex, completed })
        if (generation === libraryGeneration) applyProgressToCache(progress)
        return progress
      })
    },

    async resetComicProgress(comicId: string) {
      const id = comicId.trim()
      if (!id) return
      await enqueueProgress(id, () => comicApi.deleteComicProgress(id))
      comicsState.value = comicsState.value.map((comic) =>
        comic.id === id
          ? {
              ...comic,
              currentPageIndex: 0,
              readStatus: "unread",
              lastReadAt: undefined,
              completedAt: undefined,
            }
          : comic,
      )
    },

    async getComicPreferences(comicId: string): Promise<ComicReadingPreferencesDTO> {
      return await comicApi.getComicPreferences(comicId.trim())
    },

    async saveComicPreferences(
      comicId: string,
      prefs: PutComicReadingPreferencesBody,
    ): Promise<ComicReadingPreferencesDTO> {
      return await comicApi.putComicPreferences(comicId.trim(), prefs)
    },

    /** 通过漫画 API 读取个人备注。 */
    async getComicComment(comicId: string) {
      return await comicApi.getComicComment(comicId.trim())
    },

    /** 通过漫画 API 覆盖保存个人备注。 */
    async putComicComment(comicId: string, body: PutBookCommentBody) {
      return await comicApi.putComicComment(comicId.trim(), body)
    },

    async getComicCacheStatus(): Promise<ComicCacheStatusDTO> {
      return await comicApi.getComicCacheStatus()
    },

    async cleanupComicCache(): Promise<ComicCacheStatusDTO> {
      return await comicApi.cleanupComicCache()
    },
  }

  return impl
}

export const webComicLibraryService = createWebComicLibraryService()
