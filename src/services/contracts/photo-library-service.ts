import type { ComputedRef } from "vue"
import type { LibraryPathStorageStatusDTO, PhotoImportUploadProgress, BookCommentDTO, PutBookCommentBody, TaskDTO } from "@/api/types"
import type {
  PhotoCacheSettings,
  PhotoBook,
  PhotoListParams,
  PhotoLibrarySetting,
  PhotoPatch,
  PhotoViewerSettings,
} from "@/domain/photo/types"

export interface PhotoLibraryService {
  photos: ComputedRef<readonly PhotoBook[]>
  photosLoaded: ComputedRef<boolean>
  loadError: ComputedRef<string | null>
  photoLibraryEnabled: ComputedRef<boolean>
  autoPhotoLibraryWatch: ComputedRef<boolean>
  photoLibraryPaths: ComputedRef<readonly PhotoLibrarySetting[]>
  photoLibraryPathStorageStatuses: ComputedRef<readonly LibraryPathStorageStatusDTO[]>
  defaultPhotoImportLibraryPathId: ComputedRef<string>
  photoViewer: ComputedRef<PhotoViewerSettings>
  photoCache: ComputedRef<PhotoCacheSettings>
  refreshSettings(): Promise<void>
  /** 首次进入补齐设置与全量列表；已加载则跳过。扫描/导入终态仍应调用 reloadPhotosFromApi。 */
  ensurePhotosLoaded(): Promise<void>
  checkPhotoLibraryPathStorageStatus(libraryPathIds?: string[]): Promise<void>
  setPhotoLibraryEnabled(value: boolean): Promise<void>
  setAutoPhotoLibraryWatch(value: boolean): Promise<void>
  addPhotoLibraryPath(path: string, title?: string): Promise<TaskDTO | null>
  updatePhotoLibraryPathTitle(id: string, title: string): Promise<void>
  removePhotoLibraryPath(id: string): Promise<void>
  setDefaultPhotoImportLibraryPathId(id: string): Promise<void>
  patchPhotoViewer(patch: Partial<PhotoViewerSettings>): Promise<void>
  patchPhotoCache(patch: Partial<PhotoCacheSettings>): Promise<void>
  reloadPhotosFromApi(params?: PhotoListParams): Promise<void>
  getPhotoById(photoId?: string): PhotoBook | undefined
  loadPhotoDetail(photoId: string): Promise<PhotoBook | undefined>
  replacePhotoTags(photoId: string, tags: string[]): Promise<PhotoBook>
  /** Web：PATCH /library/photos/{id}；Mock：内存 + localStorage */
  patchPhoto(photoId: string, patch: PhotoPatch): Promise<PhotoBook>
  /** Remove the indexed photo book, keeping its source archive. */
  deletePhoto(photoId: string): Promise<void>
  /** Web：GET /library/photos/books/{id}/comment；Mock：localStorage */
  getPhotoComment(photoId: string): Promise<BookCommentDTO>
  /** Web：PUT /library/photos/books/{id}/comment；Mock：localStorage */
  putPhotoComment(photoId: string, body: PutBookCommentBody): Promise<BookCommentDTO>
  scanPhotos(paths?: string[]): Promise<TaskDTO | null>
  importPhotos(files: File[], options?: { onUploadProgress?: (progress: PhotoImportUploadProgress) => void }): Promise<TaskDTO | null>
}
