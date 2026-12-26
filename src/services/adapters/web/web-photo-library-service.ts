import { computed, ref, shallowRef, type Ref } from "vue"
import { photoApi } from "@/api/photo-endpoints"
import type {
  LibraryPathStorageStatusDTO,
  PatchPhotoBookBody,
  PhotoBookDetailDTO,
  PhotoBookListItemDTO,
  PhotoLibraryPathDTO,
  PutBookCommentBody,
  SettingsDTO,
  TaskDTO,
} from "@/api/types"
import type {
  PhotoCacheSettings,
  PhotoBook,
  PhotoListParams,
  PhotoLibrarySetting,
  PhotoPage,
  PhotoPatch,
  PhotoViewerSettings,
} from "@/domain/photo/types"
import type { PhotoLibraryService } from "@/services/contracts/photo-library-service"

const photosState: Ref<PhotoBook[]> = shallowRef([])
const LIST_BATCH_SIZE = 500

let libraryGeneration = 0
let listRequest = 0
const photosLoadedState = ref(false)
const photoSettingsHydratedState = ref(false)
const loadErrorState = ref<string | null>(null)
const photoLibraryEnabledState = ref(false)
const autoPhotoLibraryWatchState = ref(true)
const photoLibraryPathsState = ref<PhotoLibrarySetting[]>([])
const photoLibraryPathStorageStatusesState: Ref<LibraryPathStorageStatusDTO[]> = ref([])
const defaultPhotoImportLibraryPathIdState = ref("")
const photoViewerState = ref<PhotoViewerSettings>({
  mode: "page",
  fit: "contain",
  direction: "ltr",
})
const photoCacheState = ref<PhotoCacheSettings>({
  maxBytes: 5 * 1024 * 1024 * 1024,
})

function mapPhotoLibraryPath(dto: PhotoLibraryPathDTO): PhotoLibrarySetting {
  return {
    id: dto.id,
    path: dto.path,
    title: dto.title,
    firstLibraryScanPending: dto.firstLibraryScanPending,
  }
}

function mapPhotoListItem(dto: PhotoBookListItemDTO): PhotoBook {
  return {
    id: dto.id,
    title: dto.title,
    tags: dto.tags ?? [],
    rating: dto.rating ?? null,
    isFavorite: Boolean(dto.isFavorite),
    pageCount: Number(dto.pageCount ?? 0),
    currentPageIndex: Number(dto.currentPageIndex ?? 0),
    coverUrl: dto.coverUrl,
    originalTitle: dto.originalTitle,
    metadata: dto.metadata,
    sourceFileName: dto.sourceFileName,
    location: dto.location,
    addedAt: dto.addedAt,
    updatedAt: dto.updatedAt,
    lastViewedAt: dto.lastViewedAt,
    completedAt: dto.completedAt,
  }
}

/** 仅详情携带演员匹配，不把主名写进模特署名。 */
function mapPhotoDetail(dto: PhotoBookDetailDTO): PhotoBook {
  return {
    ...mapPhotoListItem(dto),
    modelActorMatches: dto.modelActorMatches,
    pages: (dto.pages ?? []).map(
      /* 将接口页信息投影到阅读器。 */ (page): PhotoPage => ({
        photoId: page.photoId,
        index: page.index,
        entryPath: page.entryPath,
        fileName: page.fileName,
        imageExt: page.imageExt,
        width: page.width,
        height: page.height,
        imageUrl: page.imageUrl,
        thumbUrl: page.thumbUrl,
      }),
    ),
  }
}

function mergePhotoIntoCache(photo: PhotoBook) {
  photosState.value = [
    photo,
    ...photosState.value.filter((item) => item.id !== photo.id),
  ]
}

function formatLoadError(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message.trim()) {
    return err.message
  }
  return fallback
}

/** 把前端写真补丁转成 PATCH body，清除评分时同时带 ratingSet。 */
function photoPatchToBody(patch: PhotoPatch): PatchPhotoBookBody {
  const body: PatchPhotoBookBody = {}
  if (patch.title !== undefined) {
    body.title = patch.title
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

/** 把设置 DTO 写入写真库前端状态，并标记设置已hydrate。 */
function applySettingsFromDTO(settings: SettingsDTO) {
  photoLibraryEnabledState.value = Boolean(settings.photoLibraryEnabled)
  autoPhotoLibraryWatchState.value = settings.autoPhotoLibraryWatch ?? true
  photoLibraryPathsState.value = (settings.photoLibraryPaths ?? []).map(mapPhotoLibraryPath)
  defaultPhotoImportLibraryPathIdState.value =
    settings.defaultPhotoImportLibraryPathId?.trim() ?? ""
  photoViewerState.value = {
    mode: settings.photoViewer?.mode ?? "page",
    fit: settings.photoViewer?.fit ?? "contain",
    direction: settings.photoViewer?.direction ?? "ltr",
  }
  photoCacheState.value = {
    maxBytes: Number(settings.photoCache?.maxBytes ?? 5 * 1024 * 1024 * 1024),
  }
  photoSettingsHydratedState.value = true
}

/** 按 500 本一批拉完写真列表；调用方显式传 limit 时只拉一页。 */
async function fetchPagedPhotos(params: PhotoListParams = {}, isCurrent: () => boolean = () => true): Promise<PhotoBook[]> {
  const first = await photoApi.listPhotos({
    ...params,
    limit: params.limit ?? LIST_BATCH_SIZE,
    offset: params.offset ?? 0,
  })
  if (!isCurrent()) return []
  const all = first.items.map(mapPhotoListItem)
  photosState.value = all
  photosLoadedState.value = true
  loadErrorState.value = null

  if (params.limit !== undefined) {
    return all
  }

  let offset = all.length
  while (offset < first.total) {
    const page = await photoApi.listPhotos({
      ...params,
      limit: LIST_BATCH_SIZE,
      offset,
    })
    if (!isCurrent()) return []
    const batch = page.items.map(mapPhotoListItem)
    if (batch.length === 0) break
    all.push(...batch)
    photosState.value = [...all]
    offset += batch.length
  }
  return all
}

function createWebPhotoLibraryService(): PhotoLibraryService {
  const impl: PhotoLibraryService = {
    async importPhotos(files, options) {
      if (!photoLibraryEnabledState.value) throw new Error("Photo library is disabled")
      return photoApi.importPhotos(files, options)
    },
    photos: computed(() => photosState.value),
    photosLoaded: computed(() => photosLoadedState.value),
    loadError: computed(() => loadErrorState.value),
    photoLibraryEnabled: computed(() => photoLibraryEnabledState.value),
    autoPhotoLibraryWatch: computed(() => autoPhotoLibraryWatchState.value),
    photoLibraryPaths: computed(() => photoLibraryPathsState.value),
    photoLibraryPathStorageStatuses: computed(() => photoLibraryPathStorageStatusesState.value),
    defaultPhotoImportLibraryPathId: computed(() => defaultPhotoImportLibraryPathIdState.value),
    photoViewer: computed(() => photoViewerState.value),
    photoCache: computed(() => photoCacheState.value),

    async refreshSettings() {
      const settings = await photoApi.getSettings()
      applySettingsFromDTO(settings)
    },

    async checkPhotoLibraryPathStorageStatus(libraryPathIds?: string[]) {
      const cleaned = libraryPathIds?.map((id) => id.trim()).filter(Boolean) ?? []
      const dto = await photoApi.checkPhotoLibraryPathStorageStatus(
        cleaned.length > 0 ? { libraryPathIds: cleaned } : undefined,
      )
      if (cleaned.length === 0) {
        photoLibraryPathStorageStatusesState.value = dto.items ?? []
        return
      }
      const next = new Map(
        photoLibraryPathStorageStatusesState.value.map((item) => [item.libraryPathId, item]),
      )
      for (const item of dto.items ?? []) {
        next.set(item.libraryPathId, item)
      }
      photoLibraryPathStorageStatusesState.value = [...next.values()]
    },

    async setPhotoLibraryEnabled(value: boolean) {
      photoLibraryEnabledState.value = value
      const settings = await photoApi.patchPhotoSettings({ photoLibraryEnabled: value })
      applySettingsFromDTO(settings)
    },

    async setAutoPhotoLibraryWatch(value: boolean) {
      autoPhotoLibraryWatchState.value = value
      const settings = await photoApi.patchPhotoSettings({ autoPhotoLibraryWatch: value })
      applySettingsFromDTO(settings)
    },

    async addPhotoLibraryPath(path: string, title?: string): Promise<TaskDTO | null> {
      const trimmed = path.trim()
      if (!trimmed) return null
      const dto = await photoApi.addPhotoLibraryPath({
        path: trimmed,
        title: title?.trim() || undefined,
      })
      const nextPath = mapPhotoLibraryPath(dto)
      photoLibraryPathsState.value = [
        ...photoLibraryPathsState.value.filter((item) => item.id !== nextPath.id),
        nextPath,
      ]
      return dto.scanTask ?? null
    },

    async updatePhotoLibraryPathTitle(id: string, title: string) {
      const dto = await photoApi.updatePhotoLibraryPathTitle(id.trim(), { title: title.trim() })
      const nextPath = mapPhotoLibraryPath(dto)
      photoLibraryPathsState.value = photoLibraryPathsState.value.map((item) =>
        item.id === nextPath.id ? nextPath : item,
      )
    },

    async removePhotoLibraryPath(id: string) {
      const trimmed = id.trim()
      await photoApi.deletePhotoLibraryPath(trimmed)
      photoLibraryPathsState.value = photoLibraryPathsState.value.filter(
        (item) => item.id !== trimmed,
      )
      photoLibraryPathStorageStatusesState.value =
        photoLibraryPathStorageStatusesState.value.filter(
          (status) => status.libraryPathId !== trimmed,
        )
      if (defaultPhotoImportLibraryPathIdState.value === trimmed) {
        defaultPhotoImportLibraryPathIdState.value = ""
      }
      libraryGeneration++
      listRequest++
      photosState.value = []
      photosLoadedState.value = false
      // Removal has succeeded; a failed refresh must not restore stale cards.
      try { await impl.reloadPhotosFromApi() } catch { /* loadError keeps the list retryable. */ }
    },

    async setDefaultPhotoImportLibraryPathId(id: string) {
      const trimmed = id.trim()
      defaultPhotoImportLibraryPathIdState.value = trimmed
      const settings = await photoApi.patchPhotoSettings({
        defaultPhotoImportLibraryPathId: trimmed,
      })
      applySettingsFromDTO(settings)
    },

    async patchPhotoViewer(patch: Partial<PhotoViewerSettings>) {
      const next = { ...photoViewerState.value, ...patch }
      photoViewerState.value = next
      const settings = await photoApi.patchPhotoSettings({ photoViewer: next })
      applySettingsFromDTO(settings)
    },

    async patchPhotoCache(patch: Partial<PhotoCacheSettings>) {
      const next = { ...photoCacheState.value, ...patch }
      photoCacheState.value = next
      const settings = await photoApi.patchPhotoSettings({ photoCache: next })
      applySettingsFromDTO(settings)
    },

    /** 设置未hydrate时先拉设置；列表已完整则跳过，否则全量分页。 */
    async ensurePhotosLoaded() {
      if (!photoSettingsHydratedState.value) {
        await impl.refreshSettings()
      }
      if (photosLoadedState.value) {
        return
      }
      await impl.reloadPhotosFromApi()
    },

    /** 强制全量（或带 limit 的单页）重拉写真列表。 */
    async reloadPhotosFromApi(params?: PhotoListParams) {
      const generation = libraryGeneration, request = ++listRequest
      try {
        const next = await fetchPagedPhotos(params, () => generation === libraryGeneration && request === listRequest)
        if (generation !== libraryGeneration || request !== listRequest) return
        photosState.value = next
        photosLoadedState.value = true
        loadErrorState.value = null
      } catch (err) {
        if (generation !== libraryGeneration || request !== listRequest) return
        loadErrorState.value = formatLoadError(err, "Failed to load photos")
        throw err
      }
    },

    getPhotoById(photoId?: string) {
      const id = photoId?.trim()
      if (!id) return undefined
      return photosState.value.find((photo) => photo.id === id)
    },

    async loadPhotoDetail(photoId: string) {
      const id = photoId.trim()
      if (!id) return undefined
      const generation = libraryGeneration
      try {
        const detail = mapPhotoDetail(await photoApi.getPhoto(id))
        if (generation !== libraryGeneration) return undefined
        mergePhotoIntoCache(detail)
        loadErrorState.value = null
        return detail
      } catch (err) {
        if (generation !== libraryGeneration) return undefined
        loadErrorState.value = formatLoadError(err, "Failed to load photo")
        return undefined
      }
    },

    async replacePhotoTags(photoId: string, tags: string[]) {
      const detail = mapPhotoDetail(await photoApi.replacePhotoTags(photoId.trim(), tags))
      mergePhotoIntoCache(detail)
      return detail
    },

    /** 通过写真 API 更新本地评分并回写缓存。 */
    async patchPhoto(photoId: string, patch: PhotoPatch) {
      const detail = mapPhotoDetail(await photoApi.patchPhoto(photoId.trim(), photoPatchToBody(patch)))
      mergePhotoIntoCache(detail)
      return detail
    },

    async deletePhoto(photoId: string) {
      const id = photoId.trim()
      await photoApi.deletePhoto(id)
      photosState.value = photosState.value.filter((photo) => photo.id !== id)
    },

    /** 通过写真 API 读取个人备注。 */
    async getPhotoComment(photoId: string) {
      return await photoApi.getPhotoComment(photoId.trim())
    },

    /** 通过写真 API 覆盖保存个人备注。 */
    async putPhotoComment(photoId: string, body: PutBookCommentBody) {
      return await photoApi.putPhotoComment(photoId.trim(), body)
    },

    async scanPhotos(paths?: string[]): Promise<TaskDTO | null> {
      const selected = paths?.map((path) => path.trim()).filter(Boolean) ?? []
      return await photoApi.startPhotoScan(selected.length > 0 ? { paths: selected } : undefined)
    },
  }

  return impl
}

export const webPhotoLibraryService = createWebPhotoLibraryService()
