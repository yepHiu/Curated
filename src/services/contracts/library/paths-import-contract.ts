import type { ComputedRef } from "vue"
import type { TransferRequest, TransferReport } from "@/api/movie-transfer"
import type {
  DirectoryRepairReport,
  ImportMovieCodeCheckDTO,
  LibraryPathStorageStatusDTO,
  MetadataRefreshQueuedDTO,
  MovieImportUploadFileManifest,
  MovieImportUploadProgress,
  TaskDTO,
} from "@/api/types"
import type { LibrarySetting } from "@/domain/library/types"

/** 一个可继续的断点续传上传会话（本地账本 + 后端状态核对后的视图模型）。 */
export interface ResumableMovieImportSession {
  committing?: boolean
  uploadId: string
  /** 会话创建时的文件指纹（relativePath + size + lastModified），用于匹配重新选择的文件。 */
  files: MovieImportUploadFileManifest[]
  totalBytes: number
  bytesReceived: number
  expiresAt?: string
}

export interface LibraryPathsImportContract {
  libraryPaths: ComputedRef<readonly LibrarySetting[]>
  libraryPathStorageStatuses: ComputedRef<readonly LibraryPathStorageStatusDTO[]>
  defaultImportLibraryPathId: ComputedRef<string>
  checkLibraryPathStorageStatus(libraryPathIds?: string[]): Promise<void>
  repairMovieDirectory(id: string, previewId?: string): Promise<DirectoryRepairReport>
  movieTransfer(request: TransferRequest): Promise<TransferReport[]>
  rebindLibraryPathStorage(id: string): Promise<void>
  /** Web：后端会尝试对该路径启动初次扫描，返回任务供上层轮询；Mock 恒为 null */
  addLibraryPath(path: string, title?: string): Promise<TaskDTO | null>
  updateLibraryPathTitle(id: string, title: string): Promise<void>
  removeLibraryPath(id: string): Promise<void>
  revealLibraryPathInFileManager(id: string): Promise<void>
  setDefaultImportLibraryPathId(id: string): Promise<void>
  /**
   * 导入影片。resumeUploadId 指向既有续传会话时只补传缺失分片再提交；
   * Web 下大文件自动走断点续传并把会话写入本地账本。
   */
  importMovies(
    files: File[],
    options?: {
      onUploadProgress?: (progress: MovieImportUploadProgress) => void
      resumeUploadId?: string
    },
  ): Promise<TaskDTO | null>
  /** 导入前按文件名解析番号，检查库中是否已有相同或类似条目。 */
  checkImportMovieCodes(names: string[]): Promise<ImportMovieCodeCheckDTO>
  /** 当前可继续的续传会话列表（Web：本地账本 + 后端状态核对；Mock：恒为空）。 */
  listResumableMovieImports(): Promise<ResumableMovieImportSession[]>
  /** 放弃一个未完成的续传会话：删除服务端暂存与本地账本条目。 */
  abandonMovieImportUpload(uploadId: string): Promise<void>
  /** Returns task when web scan started; mock returns null. */
  scanLibraryPaths(paths?: string[]): Promise<TaskDTO | null>
  getTaskStatus(taskId: string): Promise<TaskDTO>
  /**
   * 按已配置的库根路径批量排队元数据刮削（不重新扫盘）。
   * Web：POST /library/metadata-scrape；Mock：返回零计数演示结果。
   */
  refreshMetadataForLibraryPaths(paths: string[]): Promise<MetadataRefreshQueuedDTO>
}
