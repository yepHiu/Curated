import { computed } from "vue"
import type {
  ImportMovieCodeCheckDTO,
  ImportMovieCodeMatchDTO,
  MetadataRefreshQueuedDTO,
  TaskDTO,
} from "@/api/types"
import {
  classifyMovieCodes,
  extractMovieNumber, isLtxFilename,
  extractMoviePartIndex,
  strongerMovieCodeMatch,
} from "@/lib/movie-number"
import { isAbsoluteLibraryPath } from "@/lib/path-validation"
import type {
  LibraryPathsImportContract,
  ResumableMovieImportSession,
} from "@/services/contracts/library/paths-import-contract"
import { buildMockCompletedTask, mockHttpError } from "./mock-library-seeds"
import type { MockLibraryState } from "./mock-library-state"

function normalizeMockLibraryPath(p: string): string {
  return p.trim().replace(/\\/g, "/")
}

/** Mirrors backend pathHasLibraryRoot for mock path strings (case-insensitive prefix). */
function mockPathHasLibraryRoot(loc: string, root: string): boolean {
  const l = normalizeMockLibraryPath(loc)
  const r = normalizeMockLibraryPath(root)
  if (!l || !r || r === ".") return false
  if (l.toLowerCase() === r.toLowerCase()) return true
  const prefix = r.endsWith("/") ? r.toLowerCase() : `${r.toLowerCase()}/`
  return l.length >= prefix.length && l.slice(0, prefix.length).toLowerCase() === prefix
}

export function createMockLibraryPathsImport(state: MockLibraryState): LibraryPathsImportContract {
  return {
    libraryPaths: computed(() => state.libraryPathsState.value),
    libraryPathStorageStatuses: computed(() => state.libraryPathStorageStatusesMock.value),
    defaultImportLibraryPathId: computed(() => state.defaultImportLibraryPathIdMock.value),

    async checkLibraryPathStorageStatus(libraryPathIds?: string[]) {
      const wanted = new Set((libraryPathIds ?? []).map((id) => id.trim()).filter(Boolean))
      const now = new Date().toISOString()
      const checked = state.libraryPathsState.value
        .filter((path) => wanted.size === 0 || wanted.has(path.id))
        .map((path) => {
          const existing = state.libraryPathStorageStatusesMock.value.find(
            (status) => status.libraryPathId === path.id,
          )
          return {
            libraryPathId: path.id,
            path: path.path,
            title: path.title,
            status: existing?.status ?? "online",
            message: existing?.message ?? "Storage path is online.",
            checkedAt: now,
            rootPath: existing?.rootPath,
            driveType: existing?.driveType,
            volumeLabel: existing?.volumeLabel,
            identityConfidence: existing?.identityConfidence ?? "mock",
            expectedVolumeId: existing?.expectedVolumeId,
            currentVolumeId: existing?.currentVolumeId,
            canRescan: existing?.status ? existing.canRescan : true,
            canImport: existing?.status ? existing.canImport : true,
          }
        })
      if (wanted.size === 0) {
        state.libraryPathStorageStatusesMock.value = checked
        return
      }
      const next = new Map(state.libraryPathStorageStatusesMock.value.map((status) => [status.libraryPathId, status]))
      for (const status of checked) {
        next.set(status.libraryPathId, status)
      }
      state.libraryPathStorageStatusesMock.value = [...next.values()]
    },

    /** Mock 无物理目录，不模拟已成功迁移。 */
    async movieTransfer() {
      throw mockHttpError(501, "COMMON_NOT_IMPLEMENTED", "Requires Curated Server")
    },

    async repairMovieDirectory() {
      throw mockHttpError(501, "COMMON_NOT_IMPLEMENTED", "Requires Curated Server")
    },

    async rebindLibraryPathStorage(id: string) {
      const trimmed = id.trim()
      const path = state.libraryPathsState.value.find((entry) => entry.id === trimmed)
      if (!path) {
        throw mockHttpError(404, "COMMON_NOT_FOUND", "library path not found")
      }
      const now = new Date().toISOString()
      const rebound = {
        libraryPathId: trimmed,
        path: path.path,
        title: path.title,
        status: "online" as const,
        message: "Storage path is online.",
        checkedAt: now,
        identityConfidence: "mock",
        canRescan: true,
        canImport: true,
      }
      const found = state.libraryPathStorageStatusesMock.value.some((status) => status.libraryPathId === trimmed)
      state.libraryPathStorageStatusesMock.value = found
        ? state.libraryPathStorageStatusesMock.value.map((status) =>
            status.libraryPathId === trimmed
              ? {
                  ...status,
                  ...rebound,
                  expectedVolumeId: status.currentVolumeId ?? status.expectedVolumeId,
                }
              : status,
          )
        : [...state.libraryPathStorageStatusesMock.value, rebound]
    },

    async addLibraryPath(path: string, title?: string): Promise<TaskDTO | null> {
      const trimmed = path.trim()
      if (!trimmed) return null
      if (!isAbsoluteLibraryPath(trimmed)) {
        throw mockHttpError(400, "COMMON_BAD_REQUEST", "library path must be an absolute path")
      }
      const id = `mock-${Date.now()}`
      state.libraryPathsState.value = [
        ...state.libraryPathsState.value,
        { id, path: trimmed, title: (title?.trim() || trimmed) },
      ]
      state.libraryPathStorageStatusesMock.value = [
        ...state.libraryPathStorageStatusesMock.value,
        {
          libraryPathId: id,
          path: trimmed,
          title: title?.trim() || trimmed,
          status: "online",
          message: "Storage path is online.",
          checkedAt: new Date().toISOString(),
          identityConfidence: "mock",
          canRescan: true,
          canImport: true,
        },
      ]
      return null
    },

    async updateLibraryPathTitle(id: string, title: string) {
      const t = title.trim()
      state.libraryPathsState.value = state.libraryPathsState.value.map((p) =>
        p.id === id ? { ...p, title: t || p.title } : p,
      )
    },

    async removeLibraryPath(id: string) {
      const removed = state.libraryPathsState.value.find((p) => p.id === id)
      state.libraryPathsState.value = state.libraryPathsState.value.filter((p) => p.id !== id)
      state.libraryPathStorageStatusesMock.value = state.libraryPathStorageStatusesMock.value.filter(
        (status) => status.libraryPathId !== id,
      )
      if (state.defaultImportLibraryPathIdMock.value === id) {
        state.defaultImportLibraryPathIdMock.value = state.libraryPathsState.value[0]?.id ?? ""
      }
      if (!removed) return
      const removedRoot = normalizeMockLibraryPath(removed.path)
      const remainingRoots = state.libraryPathsState.value.map((p) => normalizeMockLibraryPath(p.path))
      state.moviesState.value = state.moviesState.value.filter((m) => {
        const loc = normalizeMockLibraryPath(m.location)
        if (!loc) return true
        if (!mockPathHasLibraryRoot(loc, removedRoot)) return true
        return remainingRoots.some((r) => mockPathHasLibraryRoot(loc, r))
      })
    },

    async revealLibraryPathInFileManager() {
      throw mockHttpError(501, "MOCK_REVEAL_NOT_SUPPORTED")
    },

    async setDefaultImportLibraryPathId(id: string) {
      const trimmed = id.trim()
      if (trimmed && !state.libraryPathsState.value.some((path) => path.id === trimmed)) {
        throw mockHttpError(400, "COMMON_BAD_REQUEST", "unknown defaultImportLibraryPathId")
      }
      state.defaultImportLibraryPathIdMock.value = trimmed
    },

    /** 查找同番号作品并判断数字分片是否已登记。 */
    async checkImportMovieCodes(names: string[]): Promise<ImportMovieCodeCheckDTO> {
      const trimmed = names.map((name) => name.trim()).filter(Boolean)
      if (trimmed.length === 0) {
        throw mockHttpError(400, "COMMON_BAD_REQUEST", "filenames are required")
      }
      const active = state.moviesState.value.filter((movie) => !movie.trashedAt?.trim())
      const items = trimmed.map(/* 根据当前文件和作品资料生成一致的演示结果。 */ (name) => {
        const extractedCode = extractMovieNumber(name)
        const matches: ImportMovieCodeMatchDTO[] = []
        if (extractedCode) {
          const byId = new Map<string, ImportMovieCodeMatchDTO>()
          for (const movie of active) {
            const kind = strongerMovieCodeMatch(
              classifyMovieCodes(extractedCode, movie.code),
              classifyMovieCodes(extractedCode, movie.id),
            )
            if (!kind) continue
            const prev = byId.get(movie.id)
            byId.set(movie.id, {
              movieId: movie.id,
              code: movie.code || extractedCode,
              title: movie.title,
              matchKind: prev ? (strongerMovieCodeMatch(prev.matchKind, kind) || kind) : kind,
            })
          }
          matches.push(...byId.values())
        }
        const part = extractMoviePartIndex(name, extractedCode)
        const fileStatus = matches.length === 0 ? undefined : part === 0 ? "same-code" as const
          : active.some(/* 命中的作品已登记此序号时提示分片已存在。 */ movie => matches.some(/* 匹配作品 ID。 */ match => match.movieId === movie.id) && movie.files?.some(/* 比较明确分片序号。 */ file => file.partIndex === part)) ? "part-exists" as const : "new-part" as const
        return {
          name,
          fileStatus,
          ltxAuto: isLtxFilename(name),
          extractedCode: extractedCode || undefined,
          matches,
        }
      })
      return {
        items,
        matchedCount: items.filter((item) => item.matches.length > 0).length,
      }
    },

    async importMovies(files: File[]): Promise<TaskDTO | null> {
      const selected = files.filter((file) => file.name.trim())
      if (selected.length === 0) {
        return null
      }
      const targetId = state.defaultImportLibraryPathIdMock.value.trim()
      if (!targetId) {
        throw mockHttpError(
          400,
          "IMPORT_TARGET_NOT_CONFIGURED",
          "default import library path is not configured",
        )
      }
      const target = state.libraryPathsState.value.find((path) => path.id === targetId)
      if (!target) {
        throw mockHttpError(404, "IMPORT_TARGET_UNAVAILABLE", "default import library path was not found")
      }
      const now = new Date().toISOString()
      return {
        taskId: `mock-import-${Date.now()}`,
        type: "import.movies",
        status: "completed",
        createdAt: now,
        startedAt: now,
        finishedAt: now,
        progress: 100,
        message: "Movie import completed",
        metadata: {
          targetLibraryPathId: target.id,
          targetPath: target.path,
          totalFiles: selected.length,
          completedFiles: selected.length,
          failedFiles: 0,
          copiedBytes: selected.reduce((sum, file) => sum + file.size, 0),
          totalBytes: selected.reduce((sum, file) => sum + file.size, 0),
        },
      }
    },

    async scanLibraryPaths() {
      // Mock: no backend scan.
      return null
    },

    async listResumableMovieImports(): Promise<ResumableMovieImportSession[]> {
      // Mock 没有真实上传会话，不存在可恢复条目。
      return []
    },

    async abandonMovieImportUpload(): Promise<void> {
      // Mock 没有可放弃的续传会话。
    },

    async getTaskStatus(taskId: string): Promise<TaskDTO> {
      return buildMockCompletedTask(taskId.trim() || "mock-task", "mock")
    },

    async refreshMetadataForLibraryPaths(): Promise<MetadataRefreshQueuedDTO> {
      return { queued: 0, skipped: 0, invalidPaths: [] }
    },
  }
}
