import { computed } from "vue"
import { movieTransfer } from "@/api/movie-transfer"
import type { MetadataRefreshQueuedDTO, TaskDTO } from "@/api/types"
import { HttpClientError } from "@/api/http-client"
import { api, movieImportUploadFileManifests } from "@/api/endpoints"
import {
  addMovieImportUploadLedgerEntry,
  loadMovieImportUploadLedger,
  removeMovieImportUploadLedgerEntry,
  touchMovieImportUploadLedgerEntry,
} from "@/lib/movie-import-upload-ledger"
import type {
  LibraryPathsImportContract,
  ResumableMovieImportSession,
} from "@/services/contracts/library/paths-import-contract"
import {
  isTrashHashRoute,
  mergeLibraryPathStorageStatuses,
  type WebLibraryState,
} from "./web-library-state"

export function createWebLibraryPathsImport(
  state: WebLibraryState,
  deps: {
    refreshLibraryPathsFromApi: () => Promise<void>
    reloadMoviesFromApiImmediate: (options?: { includeTrash?: boolean }, fresh?: boolean) => Promise<boolean>
  },
) {
  let defaultImportLibraryPathSaveSeq = 0

  async function refreshLibraryPathStorageStatusesFromApi() {
    try {
      const dto = await api.listLibraryPathStorageStatus()
      state.libraryPathStorageStatusesState.value = dto.items ?? []
    } catch (err) {
      console.error("[web-library-service] failed to load library path storage status", err)
    }
  }

  async function checkLibraryPathStorageStatus(libraryPathIds?: string[]) {
    const cleaned = libraryPathIds?.map((id) => id.trim()).filter(Boolean) ?? []
    const dto = await api.checkLibraryPathStorageStatus(
      cleaned.length > 0 ? { libraryPathIds: cleaned } : undefined,
    )
    if (cleaned.length > 0) {
      mergeLibraryPathStorageStatuses(state, dto.items ?? [])
    } else {
      state.libraryPathStorageStatusesState.value = dto.items ?? []
    }
  }

  const contract: LibraryPathsImportContract = {
    libraryPaths: computed(() => state.libraryPathsState.value),
    libraryPathStorageStatuses: computed(() => state.libraryPathStorageStatusesState.value),
    defaultImportLibraryPathId: computed(() => state.defaultImportLibraryPathIdState.value),

    checkLibraryPathStorageStatus,

    movieTransfer,

    async repairMovieDirectory(id, previewId) {
      const report = await api.repairMovieDirectory(id, previewId)
      if (previewId) {
        void deps.reloadMoviesFromApiImmediate({}, true).catch((error) => {
          console.error("[library] refresh after directory repair failed", error)
        })
      }
      return report
    },

    async rebindLibraryPathStorage(id: string) {
      const trimmed = id.trim()
      if (!trimmed) return
      const dto = await api.rebindLibraryPathStorage(trimmed)
      mergeLibraryPathStorageStatuses(state, [dto])
    },

    async addLibraryPath(path: string, title?: string): Promise<TaskDTO | null> {
      const trimmed = path.trim()
      if (!trimmed) return null
      const res = await api.addLibraryPath({ path: trimmed, title: title?.trim() || undefined })
      await deps.refreshLibraryPathsFromApi()
      await checkLibraryPathStorageStatus([res.id])
      return res.scanTask ?? null
    },

    async updateLibraryPathTitle(id: string, title: string) {
      await api.updateLibraryPathTitle(id, { title: title.trim() })
      await deps.refreshLibraryPathsFromApi()
    },

    async removeLibraryPath(id: string) {
      await api.deleteLibraryPath(id)
      state.libraryPathStorageStatusesState.value = state.libraryPathStorageStatusesState.value.filter(
        (status) => status.libraryPathId !== id,
      )
      await deps.refreshLibraryPathsFromApi()
      await deps.reloadMoviesFromApiImmediate({ includeTrash: isTrashHashRoute() })
    },

    async revealLibraryPathInFileManager(id: string): Promise<void> {
      await api.revealLibraryPathInFileManager(id)
    },

    async setDefaultImportLibraryPathId(id: string) {
      const nextId = id.trim()
      const seq = ++defaultImportLibraryPathSaveSeq
      state.defaultImportLibraryPathIdState.value = nextId
      try {
        const next = await api.patchSettings({ defaultImportLibraryPathId: nextId })
        if (seq === defaultImportLibraryPathSaveSeq) {
          state.defaultImportLibraryPathIdState.value = next.defaultImportLibraryPathId?.trim() ?? ""
        }
      } catch (err) {
        if (seq === defaultImportLibraryPathSaveSeq) {
          try {
            await deps.refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async checkImportMovieCodes(names) {
      return await api.checkImportMovieCodes({ names })
    },

    async importMovies(files, options) {
      const selected = files.filter((file) => file.size >= 0)
      if (selected.length === 0 && !options?.resumeUploadId?.trim()) {
        return null
      }
      const resumeUploadId = options?.resumeUploadId?.trim()
      if (resumeUploadId) {
        // 成功（含 commit 完成）才移除账本；失败保留条目供下次继续
        const task = await api.importMovies(selected, options)
        if (task.status === "completed" || task.status === "partial_failed") {
          removeMovieImportUploadLedgerEntry(resumeUploadId)
        }
        return task
      }
      return await api.importMovies(selected, {
        ...options,
        onUploadSessionCreated: (upload) => {
          addMovieImportUploadLedgerEntry({
            uploadId: upload.uploadId,
            targetLibraryPathId: state.defaultImportLibraryPathIdState.value,
            chunkSize: upload.chunkSize,
            files: movieImportUploadFileManifests(selected),
            createdAt: new Date().toISOString(),
            lastActiveAt: new Date().toISOString(),
          })
        },
      })
    },

    async listResumableMovieImports(): Promise<ResumableMovieImportSession[]> {
      const sessions: ResumableMovieImportSession[] = []
      for (const entry of loadMovieImportUploadLedger()) {
        try {
          const dto = await api.getMovieImportUpload(entry.uploadId)
          const expiresAtMs = dto.expiresAt ? Date.parse(dto.expiresAt) : Number.NaN
          const expired = Number.isFinite(expiresAtMs) && expiresAtMs <= Date.now()
          if ((dto.state !== "uploading" && dto.state !== "committing") || expired) {
            removeMovieImportUploadLedgerEntry(entry.uploadId)
            continue
          }
          touchMovieImportUploadLedgerEntry(entry.uploadId)
          sessions.push({
            uploadId: entry.uploadId,
            committing: dto.state === "committing",
            files: entry.files,
            totalBytes: dto.totalBytes,
            bytesReceived: dto.bytesReceived,
            expiresAt: dto.expiresAt,
          })
        } catch (error) {
          // 会话已不存在（如被清理）时移除本地账本；网络错误保留条目下次再核对
          if (error instanceof HttpClientError && error.status === 404) {
            removeMovieImportUploadLedgerEntry(entry.uploadId)
          }
        }
      }
      return sessions
    },

    async abandonMovieImportUpload(uploadId: string): Promise<void> {
      const trimmed = uploadId.trim()
      if (!trimmed) {
        return
      }
      try {
        await api.deleteMovieImportUpload(trimmed)
      } finally {
        removeMovieImportUploadLedgerEntry(trimmed)
      }
    },

    async scanLibraryPaths(paths?: string[]): Promise<TaskDTO | null> {
      return await api.startScan(paths?.length ? { paths } : undefined)
    },

    async getTaskStatus(taskId: string): Promise<TaskDTO> {
      return await api.getTaskStatus(taskId)
    },

    async refreshMetadataForLibraryPaths(paths: string[]): Promise<MetadataRefreshQueuedDTO> {
      const cleaned = paths.map((p) => p.trim()).filter(Boolean)
      return await api.startMetadataRefreshByPaths({ paths: cleaned })
    },
  }

  return { contract, refreshLibraryPathStorageStatusesFromApi }
}
