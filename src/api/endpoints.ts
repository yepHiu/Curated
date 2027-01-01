import type { ActorCurationContract } from "./actor-curation"
import { HttpClientError, httpClient } from "./http-client"
import {
  assertApiResponse,
  isConnectedClientsDTO,
  isBackupManifestDTO,
  isBackupFileSelectionDTO,
  isBackupFileInspectionDTO,
  isBackupRestorePreflightDTO,
  isBackupVerificationDTO,
  isHealthDTO,
  isHomepageDailyRecommendationsDTO,
  isLibraryHealthRepairDTO,
  isLibraryHealthReportDTO,
  isDirectoryRepairReport,
  isMovieDetailDTO,
  isMovieUserCoverPreviewDTO,
  isMoviesPageDTO,
  isImportMovieCodeCheckDTO,
  isSavedViewDTO,
  isSavedViewsDTO,
  isRecommendationFeedbackDTO,
  isRecommendationFeedbackListDTO,
  isActorMergeAuditDTO,
  isActorMergeAuditListDTO,
  isActorMergePreviewDTO,
  isPersonalInsightsBreakdownDTO,
  isCaptureInsights,
  isCapturePreference,
  isPersonalInsightsOverviewDTO,
} from "./guards"

function filenameFromContentDisposition(h: string | null): string {
  if (!h) {
    return "curated-export.webp"
  }
  const star = /filename\*=UTF-8''([^;\s]+)/i.exec(h)
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1])
    } catch {
      return star[1]
    }
  }
  const q = /filename="([^"]+)"/i.exec(h)
  if (q?.[1]) {
    return q[1]
  }
  return "curated-export.webp"
}
import type {
  ActorListItemDTO,
  ActorMergeAuditDTO,
  ActorMergeAuditListDTO,
  ActorMergePreviewDTO,
  ActorMergePreviewRequest,
  ApplyActorMergeRequest,
  ActorProfileDTO,
  ActorsListDTO,
  AddLibraryPathBody,
  AddLibraryPathResultDTO,
  AddPlaybackWatchTimeBody,
  AppUpdateStatusDTO,
  AppUpdateInstallBody,
  BackupCreateBody,
  BackupManifestDTO,
  BackupFileSelectionDTO,
  BackupFileInspectionDTO,
  BackupPathBody,
  BackupRestorePreflightDTO,
  BackupVerificationDTO,
  ConnectedClientsDTO,
  CreateCuratedFrameBody,
  CreateMovieImportUploadBody,
  CuratedFrameFacetListDTO,
  CuratedFrameStatsDTO,
  CreatePlaybackSessionBody,
  CreateSavedViewBody,
  CreateMovieClipBody,
  CuratedFramesListDTO,
  DevPerformanceSummaryDTO,
  HealthDTO,
  HomepageDailyRecommendationsDTO,
  CreateRecommendationFeedbackBody,
  RecommendationFeedbackDTO,
  RecommendationFeedbackListDTO,
  RefreshHomepageDailyRecommendationsBody,
  CheckLibraryPathStorageStatusBody,
  LibraryPathStorageStatusDTO,
  DirectoryRepairReport,
  LibraryPathStorageStatusListDTO,
  LibraryHealthRepairDTO,
  LibraryHealthReportDTO,
  LibraryPathDTO,
  UpdateLibraryPathBody,
  ListActorsParams,
  ListCuratedFramesParams,
  ListMoviesParams,
  MetadataRefreshQueuedDTO,
  MovieImportUploadProgress,
  NativePlaybackLaunchDTO,
  MetadataScrapeByPathsBody,
  MovieImportUploadDTO,
  CheckImportMovieCodesBody,
  ImportMovieCodeCheckDTO,
  MovieCommentDTO,
  MovieDetailDTO,
  MovieUserCoverPreviewDTO,
  PreviewMovieUserCoverBody,
  SetMovieUserCoverBody,
  MoviesPageDTO,
  PlaybackDescriptorDTO,
  PlaybackSessionStatusDTO,
  PatchActorExternalLinksBody,
  PatchCuratedFrameTagsBody,
  PostCuratedFramesExportBody,
  PatchMovieBody,
  StartLibraryHealthRepairBody,
  StartLibraryHealthActionBody,
  PatchSettingsBody,
  PlayedMoviesListDTO,
  PlaybackProgressListDTO,
  PlaybackWatchTimeDailyListDTO,
  PersonalInsightsBreakdownDTO,
  PersonalInsightsDimension,
  PersonalInsightsOverviewDTO,
  PersonalInsightsRange,
  ProxyJavBusPingRequestBody,
  ProxyJavBusPingResponse,
  PutMovieCommentBody,
  PutPlaybackProgressBody,
  PatchSavedViewBody,
  ReorderSavedViewsBody,
  SavedViewDTO,
  SavedViewsDTO,
  SettingsDTO,
  StartScanBody,
  RecentTasksDTO,
  TaskDTO,
} from "./types"

const DEFAULT_RESUMABLE_IMPORT_THRESHOLD_BYTES = 512 * 1024 * 1024
const DEFAULT_UPLOAD_CHUNK_MAX_ATTEMPTS = 3
const DEFAULT_UPLOAD_CHUNK_RETRY_DELAY_MS = 500

interface MovieImportApiOptions {
  onUploadProgress?: (progress: MovieImportUploadProgress) => void
  resumableThresholdBytes?: number
  resumableChunkMaxAttempts?: number
  resumableChunkRetryDelayMs?: number
  /** 续传既有会话（GET 状态 → 只补传缺失分片 → commit），而不是新建会话。 */
  resumeUploadId?: string
  /** 新建续传会话成功后回调（供调用方写入本地账本）。 */
  onUploadSessionCreated?: (upload: MovieImportUploadDTO) => void
}

function relativePathForFile(file: File): string {
  const candidate = (file as File & { webkitRelativePath?: string }).webkitRelativePath
  return candidate?.trim() || file.name
}

function shouldUseResumableImport(
  files: File[],
  thresholdBytes = DEFAULT_RESUMABLE_IMPORT_THRESHOLD_BYTES,
): boolean {
  return thresholdBytes > 0 && files.some((file) => file.size >= thresholdBytes)
}

function movieImportUploadManifest(files: File[]): CreateMovieImportUploadBody {
  return { files: movieImportUploadFileManifests(files) }
}

/** 导出给适配层写入本地续传账本（relativePath + size + lastModified 指纹）。 */
export function movieImportUploadFileManifests(files: File[]): CreateMovieImportUploadBody["files"] {
  return files.map((file) => ({
    relativePath: relativePathForFile(file),
    size: file.size,
    lastModified: file.lastModified,
  }))
}

function findUploadFileSource(files: File[], relativePath: string, fallbackIndex: number): File {
  const fallback = files[fallbackIndex]
  const matched = files.find((file) => relativePathForFile(file) === relativePath)
  if (matched) return matched
  if (fallback) return fallback
  throw new Error(`Missing source file for upload path ${relativePath}`)
}

function isRetryableUploadError(error: unknown): boolean {
  return error instanceof HttpClientError && error.retryable
}

function waitForUploadRetry(delayMs: number): Promise<void> {
  if (delayMs <= 0) {
    return Promise.resolve()
  }
  return new Promise((resolve) => window.setTimeout(resolve, delayMs))
}

async function putMovieImportChunkWithRetry(
  path: string,
  chunk: Blob,
  options: Parameters<typeof httpClient.putBinaryWithProgress<void | MovieImportUploadDTO>>[2],
  retryOptions: {
    maxAttempts: number
    retryDelayMs: number
  },
): Promise<void> {
  const maxAttempts = Math.max(1, retryOptions.maxAttempts)
  for (let attempt = 1; attempt <= maxAttempts; attempt += 1) {
    try {
      await httpClient.putBinaryWithProgress<void | MovieImportUploadDTO>(path, chunk, options)
      return
    } catch (error) {
      if (attempt >= maxAttempts || !isRetryableUploadError(error)) {
        throw error
      }
      await waitForUploadRetry(retryOptions.retryDelayMs * attempt)
    }
  }
}

async function uploadMovieFileChunks(
  upload: MovieImportUploadDTO,
  files: File[],
  options: {
    onUploadProgress?: (progress: MovieImportUploadProgress) => void
    chunkMaxAttempts?: number
    chunkRetryDelayMs?: number
  } = {},
): Promise<void> {
  const chunkSize = upload.chunkSize > 0 ? upload.chunkSize : 32 * 1024 * 1024
  // 续传时服务端已收到的字节作为进度基线，本次只累加新上传的分片
  let completedBytes = Math.max(0, Math.min(upload.bytesReceived, upload.totalBytes))
  const chunkRetryOptions = {
    maxAttempts: options.chunkMaxAttempts ?? DEFAULT_UPLOAD_CHUNK_MAX_ATTEMPTS,
    retryDelayMs: options.chunkRetryDelayMs ?? DEFAULT_UPLOAD_CHUNK_RETRY_DELAY_MS,
  }

  for (let fileIndex = 0; fileIndex < upload.files.length; fileIndex += 1) {
    const uploadFile = upload.files[fileIndex]
    const sourceFile = findUploadFileSource(files, uploadFile.relativePath, fileIndex)
    if (sourceFile.size !== uploadFile.size) {
      throw new Error(
        `Selected file does not match upload session entry ${uploadFile.relativePath}; start a new import instead`,
      )
    }
    const persistedChunks = new Map((uploadFile.chunks ?? []).map((chunk) => [chunk.index, chunk]))
    const missing: number[] = []
    for (let index = 0; index * chunkSize < sourceFile.size; index++) {
      const offset = index * chunkSize
      const persisted = persistedChunks.get(index)
      if (!persisted) missing.push(index)
      else if (persisted.offset !== offset || persisted.size !== Math.min(chunkSize, sourceFile.size - offset)) {
        throw new Error(
          `Upload session chunk layout mismatch for ${uploadFile.relativePath}; start a new import instead`,
        )
      }
    }
    if (!missing.length) continue

    const active = new Map<number, number>()
    function report() {
      let loaded = completedBytes
      for (const bytes of active.values()) loaded += bytes
      loaded = Math.min(upload.totalBytes, loaded)
      options.onUploadProgress?.({
        loaded,
        total: upload.totalBytes,
        percent: upload.totalBytes > 0 ? Math.round((loaded / upload.totalBytes) * 100) : 0,
      })
    }
    async function send(chunkIndex: number) {
      const offset = chunkIndex * chunkSize
      const chunk = sourceFile.slice(offset, offset + chunkSize)
      let sentAt: number | undefined
      await putMovieImportChunkWithRetry(
        `/import/movies/uploads/${encodeURIComponent(upload.uploadId)}/files/${encodeURIComponent(uploadFile.fileId)}/chunks/${chunkIndex}?ack=minimal`,
        chunk,
        {
          headers: {
            "Content-Type": "application/octet-stream",
            "X-Curated-Offset": String(offset),
            "X-Curated-Chunk-Size": String(chunk.size),
          },
          diagnosticContext: { uploadId: upload.uploadId, fileId: uploadFile.fileId, chunkIndex, offset },
          onUploadProgress: ({ loaded }) => {
            if (loaded >= chunk.size) sentAt = performance.now()
            // Count a retry's high-water mark once, even if another PUT finishes first.
            active.set(chunkIndex, Math.max(active.get(chunkIndex) ?? 0, Math.min(loaded, chunk.size)))
            report()
          },
        },
        chunkRetryOptions,
      )
      const waitMs = sentAt === undefined ? 0 : performance.now() - sentAt
      active.delete(chunkIndex)
      completedBytes += chunk.size
      report()
      return waitMs
    }

    // Probe one missing chunk. Old servers and fast acknowledgements stay serial.
    const waitMs = await send(missing[0])
    const workers = (upload.maxParallelChunks ?? 1) >= 2 && waitMs >= 40 ? 2 : 1
    let next = 1
    let stopped = false
    async function worker() {
      while (!stopped && next < missing.length) {
        try {
          await send(missing[next++])
        } catch (error) {
          stopped = true
          throw error
        }
      }
    }
    const results = await Promise.allSettled(Array.from({ length: workers }, worker))
    for (const result of results) if (result.status === "rejected") throw result.reason
  }
}

async function commitMovieImport(uploadId: string): Promise<TaskDTO> {
  const path = `/import/movies/uploads/${encodeURIComponent(uploadId)}`
  try {
    return await httpClient.post<TaskDTO>(`${path}/commit?async=1`)
  } catch (error) {
    // The response may be lost after Server persisted the commit intent.
    if (!(error instanceof TypeError) && !isRetryableUploadError(error)) throw error
    const current = await httpClient.get<MovieImportUploadDTO>(path).catch(() => null)
    if (current?.state === "committed" || current?.state === "committing") return current.task
    throw error
  }
}

async function resumeMovieImportUpload(
  uploadId: string,
  files: File[],
  options: MovieImportApiOptions = {},
): Promise<TaskDTO> {
  const upload = await httpClient.get<MovieImportUploadDTO>(
    `/import/movies/uploads/${encodeURIComponent(uploadId)}`,
  )
  if (upload.state === "committed") return upload.task
  if (upload.state === "committing") return commitMovieImport(upload.uploadId)
  if (upload.state !== "uploading") {
    throw new Error(`Upload session ${uploadId} is no longer accepting chunks`)
  }
  await uploadMovieFileChunks(upload, files, {
    onUploadProgress: options.onUploadProgress,
    chunkMaxAttempts: options.resumableChunkMaxAttempts,
    chunkRetryDelayMs: options.resumableChunkRetryDelayMs,
  })
  return commitMovieImport(uploadId)
}

function normalizeActorMergePreviewResponse(value: unknown): unknown {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return value
  }
  const record = value as Record<string, unknown>
  if (record.requiredDecisions === null) {
    return { ...record, requiredDecisions: [] }
  }
  return value
}

const actorCurationApi: ActorCurationContract = {
  actorTagOptions: () => httpClient.get("/library/actors/tags"),
  curationHistory: (subject, cursor) => httpClient.get("/library/actors/curation", { ...subject, cursor }),
  editCuration: edit => httpClient.patch("/library/actors/curation", edit),
  linkPhotoModels: after => httpClient.post(`/library/photos/link-models?after=${encodeURIComponent(after ?? "")}`, {}),
  actorPhotos: (actorId, offset) => httpClient.get("/library/photos", { actorId, offset, limit: 24 }),
}

export const api = {
  ...actorCurationApi,
  health(): Promise<HealthDTO> {
    return httpClient
      .get<unknown>("/health")
      .then((value) => assertApiResponse("GET /health", value, isHealthDTO))
  },

  getDevPerformanceSummary(): Promise<DevPerformanceSummaryDTO> {
    return httpClient.get<DevPerformanceSummaryDTO>("/dev/performance")
  },

  listConnectedClients(): Promise<ConnectedClientsDTO> {
    return httpClient
      .get<unknown>("/connected-clients")
      .then((value) => assertApiResponse("GET /connected-clients", value, isConnectedClientsDTO))
  },

  getAppUpdateStatus(): Promise<AppUpdateStatusDTO> {
    return httpClient.get<AppUpdateStatusDTO>("/app-update/status")
  },

  checkAppUpdateNow(): Promise<AppUpdateStatusDTO> {
    return httpClient.post<AppUpdateStatusDTO>("/app-update/check")
  },

  downloadAppUpdateInstaller(): Promise<AppUpdateStatusDTO> {
    return httpClient.post<AppUpdateStatusDTO>("/app-update/download")
  },

  installAppUpdate(body: AppUpdateInstallBody = {}): Promise<AppUpdateStatusDTO> {
    return httpClient.post<AppUpdateStatusDTO>("/app-update/install", body)
  },

  clearDownloadedAppUpdateInstaller(): Promise<AppUpdateStatusDTO> {
    return httpClient.delete<AppUpdateStatusDTO>("/app-update/downloaded-installer")
  },

  latestBackup(): Promise<BackupFileSelectionDTO> {
    return httpClient.get<unknown>("/maintenance/backups/latest")
      .then(value => assertApiResponse("GET /maintenance/backups/latest", value, isBackupFileSelectionDTO))
  },

  inspectBackupFile(file: File): Promise<BackupFileInspectionDTO> {
    const body = new FormData()
    body.append("file", file)
    return httpClient.postFormWithProgress<unknown>("/maintenance/backups/inspect-file", body)
      .then(value => assertApiResponse("POST /maintenance/backups/inspect-file", value, isBackupFileInspectionDTO))
  },

  createBackup(body: BackupCreateBody): Promise<BackupManifestDTO> {
    // Snapshotting, compression and integrity checks scale with the library size.
    // Keep waiting for the server result instead of aborting after the normal 30 seconds.
    return httpClient
      .post<unknown>("/maintenance/backups", body, undefined, { timeoutMs: 0 })
      .then((value) => assertApiResponse("POST /maintenance/backups", value, isBackupManifestDTO))
  },

  verifyBackup(body: BackupPathBody): Promise<BackupVerificationDTO> {
    return httpClient
      .post<unknown>("/maintenance/backups/verify", body, undefined, { timeoutMs: 0 })
      .then((value) => assertApiResponse("POST /maintenance/backups/verify", value, isBackupVerificationDTO))
  },

  preflightBackupRestore(body: BackupPathBody): Promise<BackupRestorePreflightDTO> {
    return httpClient
      .post<unknown>("/maintenance/backups/preflight", body, undefined, { timeoutMs: 0 })
      .then((value) => assertApiResponse("POST /maintenance/backups/preflight", value, isBackupRestorePreflightDTO))
  },

  scanLibraryHealth(findingLimit = 500): Promise<LibraryHealthReportDTO> {
    const q = new URLSearchParams({ findingLimit: String(findingLimit) })
    return httpClient
      .post<unknown>(`/library/health/scan?${q.toString()}`)
      .then((value) => assertApiResponse("POST /library/health/scan", value, isLibraryHealthReportDTO))
  },

  startLibraryHealthRepair(body: StartLibraryHealthRepairBody): Promise<LibraryHealthRepairDTO> {
    return httpClient
      .post<unknown>("/library/health/repairs", body)
      .then((value) => assertApiResponse("POST /library/health/repairs", value, isLibraryHealthRepairDTO))
  },

  getLibraryHealthRepair(repairId: string): Promise<LibraryHealthRepairDTO> {
    return httpClient
      .get<unknown>(`/library/health/repairs/${encodeURIComponent(repairId)}`)
      .then((value) => assertApiResponse("GET /library/health/repairs/{id}", value, isLibraryHealthRepairDTO))
  },

  startLibraryHealthAction(body: StartLibraryHealthActionBody): Promise<TaskDTO> {
    return httpClient.post<TaskDTO>("/library/health/actions", body)
  },

  listPlayedMovies(): Promise<PlayedMoviesListDTO> {
    return httpClient.get<PlayedMoviesListDTO>("/library/played-movies")
  },

  getHomepageDailyRecommendations(): Promise<HomepageDailyRecommendationsDTO> {
    return httpClient
      .get<unknown>("/homepage/recommendations")
      .then((value) => assertApiResponse("GET /homepage/recommendations", value, isHomepageDailyRecommendationsDTO))
  },

  refreshHomepageDailyRecommendations(
    body?: RefreshHomepageDailyRecommendationsBody,
  ): Promise<HomepageDailyRecommendationsDTO> {
    return httpClient
      .post<unknown>("/homepage/recommendations/refresh", body)
      .then((value) => assertApiResponse("POST /homepage/recommendations/refresh", value, isHomepageDailyRecommendationsDTO))
  },

  listHomepageRecommendationFeedback(): Promise<RecommendationFeedbackListDTO> {
    return httpClient
      .get<unknown>("/homepage/recommendations/feedback")
      .then((value) => assertApiResponse("GET /homepage/recommendations/feedback", value, isRecommendationFeedbackListDTO))
  },

  createHomepageRecommendationFeedback(body: CreateRecommendationFeedbackBody): Promise<RecommendationFeedbackDTO> {
    return httpClient
      .post<unknown>("/homepage/recommendations/feedback", body)
      .then((value) => assertApiResponse("POST /homepage/recommendations/feedback", value, isRecommendationFeedbackDTO))
  },

  deleteHomepageRecommendationFeedback(id: string): Promise<void> {
    return httpClient.delete(`/homepage/recommendations/feedback/${encodeURIComponent(id)}`)
  },

  recordPlayedMovie(movieId: string): Promise<void> {
    return httpClient.post<void>(`/library/played-movies/${encodeURIComponent(movieId)}`)
  },

  listMovies(params?: ListMoviesParams): Promise<MoviesPageDTO> {
    return httpClient
      .get<unknown>("/library/movies", params as Record<string, string | number | undefined>)
      .then((value) => assertApiResponse("GET /library/movies", value, isMoviesPageDTO))
  },

  listSavedViews(): Promise<SavedViewsDTO> {
    return httpClient
      .get<unknown>("/library/saved-views")
      .then((value) => assertApiResponse("GET /library/saved-views", value, isSavedViewsDTO))
  },

  createSavedView(body: CreateSavedViewBody): Promise<SavedViewDTO> {
    return httpClient
      .post<unknown>("/library/saved-views", body)
      .then((value) => assertApiResponse("POST /library/saved-views", value, isSavedViewDTO))
  },

  patchSavedView(id: string, body: PatchSavedViewBody): Promise<SavedViewDTO> {
    return httpClient
      .patch<unknown>(`/library/saved-views/${encodeURIComponent(id)}`, body)
      .then((value) => assertApiResponse("PATCH /library/saved-views/:id", value, isSavedViewDTO))
  },

  deleteSavedView(id: string): Promise<void> {
    return httpClient.delete(`/library/saved-views/${encodeURIComponent(id)}`)
  },

  reorderSavedViews(body: ReorderSavedViewsBody): Promise<SavedViewsDTO> {
    return httpClient
      .put<unknown>("/library/saved-views/order", body)
      .then((value) => assertApiResponse("PUT /library/saved-views/order", value, isSavedViewsDTO))
  },

  getActorProfile(name: string): Promise<ActorProfileDTO> {
    return httpClient.get<ActorProfileDTO>("/library/actors/profile", { name })
  },

  listActors(params?: ListActorsParams): Promise<ActorsListDTO> {
    const { actorTags = [], ...query } = params ?? {}
    if (!actorTags.length) return httpClient.get<ActorsListDTO>("/library/actors", query)
    const tags = new URLSearchParams()
    for (const tag of actorTags) tags.append("actorTag", tag)
    if (query.actorTag) tags.append("actorTag", query.actorTag)
    return httpClient.get<ActorsListDTO>("/library/actors?" + tags, { ...query, actorTag: undefined })
  },

  patchActorUserTags(name: string, userTags: string[]): Promise<ActorListItemDTO> {
    const q = new URLSearchParams({ name })
    return httpClient.patch<ActorListItemDTO>(`/library/actors/tags?${q.toString()}`, { userTags })
  },

  patchActorExternalLinks(name: string, externalLinks: string[]): Promise<ActorProfileDTO> {
    const q = new URLSearchParams({ name })
    const body: PatchActorExternalLinksBody = { externalLinks }
    return httpClient.patch<ActorProfileDTO>(`/library/actors/external-links?${q.toString()}`, body)
  },

  scrapeActorProfile(name: string): Promise<TaskDTO> {
    const q = new URLSearchParams({ name })
    return httpClient.post<TaskDTO>(`/library/actors/scrape?${q.toString()}`)
  },

  previewActorMerge(body: ActorMergePreviewRequest): Promise<ActorMergePreviewDTO> {
    return httpClient
      .post<unknown>("/library/actors/merge-preview", body)
      .then((value) =>
        assertApiResponse(
          "POST /library/actors/merge-preview",
          normalizeActorMergePreviewResponse(value),
          isActorMergePreviewDTO,
        ),
      )
  },

  applyActorMerge(body: ApplyActorMergeRequest): Promise<ActorMergeAuditDTO> {
    return httpClient
      .post<unknown>("/library/actors/merge", body)
      .then((value) => assertApiResponse("POST /library/actors/merge", value, isActorMergeAuditDTO))
  },

  listActorMergeAudits(params?: { limit?: number; offset?: number }): Promise<ActorMergeAuditListDTO> {
    return httpClient
      .get<unknown>("/library/actors/merge-audits", params)
      .then((value) => assertApiResponse("GET /library/actors/merge-audits", value, isActorMergeAuditListDTO))
  },

  getCaptureInsights(params: { range: PersonalInsightsRange; timezone: string }) {
    return httpClient.get<unknown>("/insights/captures", params)
      .then(value => assertApiResponse("GET /insights/captures", value, isCaptureInsights))
  },

  setCaptureRecommendations(enabled: boolean) {
    return httpClient.put<unknown>("/insights/captures/recommendations", { enabled })
      .then(value => assertApiResponse("PUT /insights/captures/recommendations", value, isCapturePreference))
  },

  getPersonalInsightsOverview(params: {
    range: PersonalInsightsRange
    timezone: string
  }): Promise<PersonalInsightsOverviewDTO> {
    return httpClient
      .get<unknown>("/insights/overview", params)
      .then((value) => assertApiResponse("GET /insights/overview", value, isPersonalInsightsOverviewDTO))
  },

  getPersonalInsightsBreakdown(params: {
    range: PersonalInsightsRange
    timezone: string
    dimension: PersonalInsightsDimension
    limit?: number
  }): Promise<PersonalInsightsBreakdownDTO> {
    return httpClient
      .get<unknown>("/insights/breakdown", params)
      .then((value) => assertApiResponse("GET /insights/breakdown", value, isPersonalInsightsBreakdownDTO))
  },

  getMovie(movieId: string): Promise<MovieDetailDTO> {
    return httpClient
      .get<unknown>(`/library/movies/${encodeURIComponent(movieId)}`)
      .then((value) => assertApiResponse("GET /library/movies/:id", value, isMovieDetailDTO))
  },

  /** 烘一张尚未保存的多帧封面，供随后框选 2:3。 */
  previewMovieUserCover(movieId: string, body: PreviewMovieUserCoverBody): Promise<MovieUserCoverPreviewDTO> {
    return httpClient
      .post<unknown>(`/library/movies/${encodeURIComponent(movieId)}/user-cover/preview`, body)
      .then((value) => assertApiResponse("POST /library/movies/:id/user-cover/preview", value, isMovieUserCoverPreviewDTO))
  },

  /** 保存单帧或已合成的用户封面，并返回更新后的详情。 */
  setMovieUserCover(movieId: string, body: SetMovieUserCoverBody): Promise<MovieDetailDTO> {
    return httpClient
      .post<unknown>(`/library/movies/${encodeURIComponent(movieId)}/user-cover`, body)
      .then((value) => assertApiResponse("POST /library/movies/:id/user-cover", value, isMovieDetailDTO))
  },

  /** 删除用户封面，恢复刮削海报。 */
  restoreMovieUserCover(movieId: string): Promise<MovieDetailDTO> {
    return httpClient
      .delete<unknown>(`/library/movies/${encodeURIComponent(movieId)}/user-cover`)
      .then((value) => assertApiResponse("DELETE /library/movies/:id/user-cover", value, isMovieDetailDTO))
  },

  /** 请求所选文件的播放描述，允许带续播目标和取消信号。 */
  getMoviePlayback(movieId: string, options?: { fileId?: string; clientVideoCodecs?: string | null; startPositionSec?: number; signal?: AbortSignal }): Promise<PlaybackDescriptorDTO> {
    const query = new URLSearchParams()
    if (options?.fileId) query.set("fileId", options.fileId)
    if (options?.clientVideoCodecs) query.set("clientVideoCodecs", options.clientVideoCodecs)
    if (options?.startPositionSec !== undefined) query.set("startPositionSec", String(options.startPositionSec))
    const suffix = query.size ? `?${query}` : ""
    return httpClient.get<PlaybackDescriptorDTO>(`/library/movies/${encodeURIComponent(movieId)}/playback${suffix}`, undefined, options?.signal)
  },

  /** 将当前文件和时间交给服务端原生播放器。 */
  launchNativePlayback(movieId: string, startPositionSec?: number, fileId?: string): Promise<NativePlaybackLaunchDTO> {
    return httpClient.post<NativePlaybackLaunchDTO>(
      `/library/movies/${encodeURIComponent(movieId)}/native-play${fileId ? `?fileId=${encodeURIComponent(fileId)}` : ""}`,
      startPositionSec !== undefined ? { startPositionSec } : {},
    )
  },

  /** 为所选文件创建独立播放会话，保留请求取消语义。 */
  createPlaybackSession(movieId: string, body: CreatePlaybackSessionBody, signal?: AbortSignal): Promise<PlaybackDescriptorDTO> {
    return httpClient.post<PlaybackDescriptorDTO>(
      `/library/movies/${encodeURIComponent(movieId)}/playback-session${body.fileId ? `?fileId=${encodeURIComponent(body.fileId)}` : ""}`,
      body,
      signal,
    )
  },

  getPlaybackSession(sessionId: string): Promise<PlaybackSessionStatusDTO> {
    return httpClient.get<PlaybackSessionStatusDTO>(`/playback/sessions/${encodeURIComponent(sessionId)}`)
  },

  deletePlaybackSession(sessionId: string): Promise<void> {
    return httpClient.delete(`/playback/sessions/${encodeURIComponent(sessionId)}`)
  },

  getMovieComment(movieId: string): Promise<MovieCommentDTO> {
    return httpClient.get<MovieCommentDTO>(`/library/movies/${encodeURIComponent(movieId)}/comment`)
  },

  putMovieComment(movieId: string, body: PutMovieCommentBody): Promise<MovieCommentDTO> {
    return httpClient.put<MovieCommentDTO>(`/library/movies/${encodeURIComponent(movieId)}/comment`, body)
  },

  patchMovie(movieId: string, body: PatchMovieBody): Promise<MovieDetailDTO> {
    return httpClient
      .patch<unknown>(`/library/movies/${encodeURIComponent(movieId)}`, body)
      .then((value) => assertApiResponse("PATCH /library/movies/:id", value, isMovieDetailDTO))
  },

  deleteMovie(movieId: string, opts?: { permanent?: boolean }): Promise<void> {
    const q =
      opts?.permanent === true ? `?${new URLSearchParams({ permanent: "true" }).toString()}` : ""
    return httpClient.delete(`/library/movies/${encodeURIComponent(movieId)}${q}`)
  },

  restoreMovie(movieId: string): Promise<void> {
    return httpClient.post<void>(`/library/movies/${encodeURIComponent(movieId)}/restore`)
  },

  getSettings(): Promise<SettingsDTO> {
    return httpClient.get<SettingsDTO>("/settings")
  },

  patchSettings(body: PatchSettingsBody): Promise<SettingsDTO> {
    return httpClient.patch<SettingsDTO>("/settings", body)
  },

  checkImportMovieCodes(body: CheckImportMovieCodesBody): Promise<ImportMovieCodeCheckDTO> {
    return httpClient
      .post<ImportMovieCodeCheckDTO>("/import/movies/code-check", body)
      .then((value) => assertApiResponse("POST /import/movies/code-check", value, isImportMovieCodeCheckDTO))
  },

  importMovies(
    files: File[],
    options?: MovieImportApiOptions,
  ): Promise<TaskDTO> {
    if (options?.resumeUploadId?.trim()) {
      return resumeMovieImportUpload(options.resumeUploadId.trim(), files, options)
    }
    if (shouldUseResumableImport(files, options?.resumableThresholdBytes)) {
      return httpClient
        .post<MovieImportUploadDTO>("/import/movies/uploads", movieImportUploadManifest(files))
        .then(async (upload) => {
          options?.onUploadSessionCreated?.(upload)
          await uploadMovieFileChunks(upload, files, {
            onUploadProgress: options?.onUploadProgress,
            chunkMaxAttempts: options?.resumableChunkMaxAttempts,
            chunkRetryDelayMs: options?.resumableChunkRetryDelayMs,
          })
          return commitMovieImport(upload.uploadId)
        })
    }

    const form = new FormData()
    const totalBytes = files.reduce((sum, file) => sum + file.size, 0)
    if (totalBytes > 0) {
      form.set("totalBytes", String(totalBytes))
    }
    for (const file of files) {
      const relativePath = relativePathForFile(file)
      form.append("relativePath", relativePath)
      form.append("files", file, relativePath)
    }
    return httpClient.postFormWithProgress<TaskDTO>("/import/movies", form, {
      onUploadProgress: options?.onUploadProgress,
    })
  },

  getMovieImportUpload(uploadId: string): Promise<MovieImportUploadDTO> {
    return httpClient.get<MovieImportUploadDTO>(
      `/import/movies/uploads/${encodeURIComponent(uploadId)}`,
    )
  },

  deleteMovieImportUpload(uploadId: string): Promise<void> {
    return httpClient.delete(`/import/movies/uploads/${encodeURIComponent(uploadId)}`)
  },

  addLibraryPath(body: AddLibraryPathBody): Promise<AddLibraryPathResultDTO> {
    return httpClient.post<AddLibraryPathResultDTO>("/library/paths", body)
  },

  deleteLibraryPath(id: string): Promise<void> {
    return httpClient.delete(`/library/paths/${encodeURIComponent(id)}`)
  },

  updateLibraryPathTitle(id: string, body: UpdateLibraryPathBody): Promise<LibraryPathDTO> {
    return httpClient.patch<LibraryPathDTO>(`/library/paths/${encodeURIComponent(id)}`, body)
  },

  listLibraryPathStorageStatus(): Promise<LibraryPathStorageStatusListDTO> {
    return httpClient.get<LibraryPathStorageStatusListDTO>("/library/paths/storage-status")
  },

  checkLibraryPathStorageStatus(
    body?: CheckLibraryPathStorageStatusBody,
  ): Promise<LibraryPathStorageStatusListDTO> {
    return httpClient.post<LibraryPathStorageStatusListDTO>(
      "/library/paths/storage-status/check",
      body ?? {},
    )
  },

  async repairMovieDirectory(id: string, previewId?: string): Promise<DirectoryRepairReport> {
    const body = previewId === undefined ? { action: "preview" } : { action: "apply", previewId }
    const value = await httpClient.post<unknown>(
      `/library/paths/${encodeURIComponent(id)}/directory-repair`, body, undefined, { timeoutMs: 0 },
    )
    return assertApiResponse("POST /library/paths/{id}/directory-repair", value, isDirectoryRepairReport)
  },

  rebindLibraryPathStorage(id: string): Promise<LibraryPathStorageStatusDTO> {
    return httpClient.post<LibraryPathStorageStatusDTO>(
      `/library/paths/${encodeURIComponent(id)}/storage-binding/rebind`,
    )
  },

  startScan(body?: StartScanBody): Promise<TaskDTO> {
    return httpClient.post<TaskDTO>("/scans", body)
  },

  refreshMovieMetadata(movieId: string): Promise<TaskDTO> {
    return httpClient.post<TaskDTO>(`/library/movies/${encodeURIComponent(movieId)}/scrape`)
  },

  revealMovieInFileManager(movieId: string): Promise<void> {
    return httpClient.post<void>(`/library/movies/${encodeURIComponent(movieId)}/reveal`)
  },

  revealLibraryPathInFileManager(id: string): Promise<void> {
    return httpClient.post<void>(`/library/paths/${encodeURIComponent(id)}/reveal`)
  },

  revealLogDirectory(): Promise<void> {
    return httpClient.post<void>("/settings/logs/reveal")
  },

  startMetadataRefreshByPaths(body: MetadataScrapeByPathsBody): Promise<MetadataRefreshQueuedDTO> {
    return httpClient.post<MetadataRefreshQueuedDTO>("/library/metadata-scrape", body)
  },

  getTaskStatus(taskId: string): Promise<TaskDTO> {
    return httpClient.get<TaskDTO>(`/tasks/${encodeURIComponent(taskId)}`)
  },

  /** 使用所选源文件导出片段。 */
  createMovieClip(movieId: string, body: CreateMovieClipBody): Promise<TaskDTO> {
    return httpClient.post<TaskDTO>(`/library/movies/${encodeURIComponent(movieId)}/clips${body.fileId ? `?fileId=${encodeURIComponent(body.fileId)}` : ""}`, body)
  },
  cancelMovieClip(taskId: string): Promise<void> {
    return httpClient.delete(`/tasks/${encodeURIComponent(taskId)}/clip`)
  },
  /** 从所选文件的片内时间提取源帧。 */
  async extractMovieFrame(movieId: string, positionSec: number, fileId?: string): Promise<Blob> {
    const { blob } = await httpClient.postBlob(`/library/movies/${encodeURIComponent(movieId)}/frame${fileId ? `?fileId=${encodeURIComponent(fileId)}` : ""}`, { positionSec })
    return blob
  },

  getRecentTasks(limit?: number): Promise<RecentTasksDTO> {
    return httpClient.get<RecentTasksDTO>("/tasks/recent", {
      limit: limit ?? undefined,
    } as Record<string, string | number | undefined>)
  },

  listPlaybackProgress(): Promise<PlaybackProgressListDTO> {
    return httpClient.get<PlaybackProgressListDTO>("/playback/progress")
  },

  /** 保存当前文件进度，同时维护作品最后播放入口。 */
  putPlaybackProgress(movieId: string, body: PutPlaybackProgressBody): Promise<void> {
    return httpClient.put<void>(`/playback/progress/${encodeURIComponent(movieId)}${body.fileId ? `?fileId=${encodeURIComponent(body.fileId)}` : ""}`, body)
  },

  deletePlaybackProgress(movieId: string): Promise<void> {
    return httpClient.delete(`/playback/progress/${encodeURIComponent(movieId)}`)
  },

  listPlaybackWatchTimeDaily(days?: number): Promise<PlaybackWatchTimeDailyListDTO> {
    return httpClient.get<PlaybackWatchTimeDailyListDTO>("/playback/watch-time/daily", {
      days: days ?? undefined,
    })
  },

  addPlaybackWatchTimeDaily(body: AddPlaybackWatchTimeBody): Promise<void> {
    return httpClient.post<void>("/playback/watch-time/daily", body)
  },

  listCuratedFrames(params?: ListCuratedFramesParams): Promise<CuratedFramesListDTO> {
    const tags = [
      ...(params?.tags ?? []),
      ...(params?.tag ? [params.tag] : []),
    ]
      .map((value) => value.trim())
      .filter(Boolean)
    const uniqueTags = [...new Set(tags)]
    return httpClient.get<CuratedFramesListDTO>("/curated-frames", {
      q: params?.q,
      actor: params?.actor,
      movieId: params?.movieId,
      tag: uniqueTags.length > 0 ? uniqueTags.join(",") : undefined,
      limit: params?.limit,
      offset: params?.offset,
    })
  },

  getCuratedFrameStats(): Promise<CuratedFrameStatsDTO> {
    return httpClient.get<CuratedFrameStatsDTO>("/curated-frames/stats")
  },

  listCuratedFrameTags(): Promise<CuratedFrameFacetListDTO> {
    return httpClient.get<CuratedFrameFacetListDTO>("/curated-frames/tags")
  },

  listCuratedFrameActors(): Promise<CuratedFrameFacetListDTO> {
    return httpClient.get<CuratedFrameFacetListDTO>("/curated-frames/actors")
  },

  createCuratedFrame(body: CreateCuratedFrameBody): Promise<void> {
    return httpClient.post<void>("/curated-frames", body)
  },

  createCuratedFrameUpload(body: CreateCuratedFrameBody, image: Blob): Promise<void> {
    const form = new FormData()
    const { imageBase64: _imageBase64, ...metadata } = body
    void _imageBase64
    form.set("metadata", JSON.stringify(metadata))
    form.set("image", image, "frame.png")
    return httpClient.postForm<void>("/curated-frames", form)
  },

  patchCuratedFrameTags(id: string, body: PatchCuratedFrameTagsBody): Promise<void> {
    return httpClient.patch<void>(`/curated-frames/${encodeURIComponent(id)}/tags`, body)
  },

  deleteCuratedFrame(id: string): Promise<void> {
    return httpClient.delete(`/curated-frames/${encodeURIComponent(id)}`)
  },

  async postCuratedFramesExport(body: PostCuratedFramesExportBody): Promise<{ blob: Blob; filename: string }> {
    const { blob, contentDisposition } = await httpClient.postBlob("/curated-frames/export", body)
    return { blob, filename: filenameFromContentDisposition(contentDisposition) }
  },

  pingProvider(name: string): Promise<import("./types").ProviderHealthDTO> {
    return httpClient.post<import("./types").ProviderHealthDTO>("/providers/ping", { name })
  },

  pingAllProviders(): Promise<import("./types").PingAllProvidersResponse> {
    return httpClient.post<import("./types").PingAllProvidersResponse>("/providers/ping-all")
  },

  pingProxyJavbus(body?: ProxyJavBusPingRequestBody): Promise<ProxyJavBusPingResponse> {
    return httpClient.post<ProxyJavBusPingResponse>("/proxy/ping-javbus", body ?? {})
  },

  pingProxyGoogle(body?: ProxyJavBusPingRequestBody): Promise<ProxyJavBusPingResponse> {
    return httpClient.post<ProxyJavBusPingResponse>("/proxy/ping-google", body ?? {})
  },

  listAIModels(body: { baseUrl: string; apiKey?: string }) {
    return httpClient.post<import("./types").AIModelsResponse>("/ai/provider/models", body)
  },

  testAIProvider(
    body?: import("./types").AIProviderTestRequestBody,
  ): Promise<import("./types").AIProviderTestResponse> {
    return httpClient.post<import("./types").AIProviderTestResponse>("/ai/provider/test", body ?? {})
  },

  runAIAction(name: string, body: import("./types").AIActionRequestBody): Promise<import("./types").AIActionPreviewDTO> {
    return httpClient.post<import("./types").AIActionPreviewDTO>(
      `/ai/actions/${encodeURIComponent(name)}`,
      body,
    )
  },

  confirmAITool(body: import("./types").AIToolApplyRequestBody): Promise<import("./types").AIToolApplyDTO> {
    return httpClient.post<import("./types").AIToolApplyDTO>("/ai/confirm", body)
  },

  setMovieFieldProtection(
    movieId: string,
    body: import("./types").MovieFieldProtectionBody,
  ): Promise<MovieDetailDTO> {
    return httpClient.post<MovieDetailDTO>(
      `/library/movies/${encodeURIComponent(movieId)}/field-protection`,
      body,
    )
  },

  listMetadataScrapeBatches(
    params?: { limit?: number; offset?: number },
  ): Promise<import("./types").MetadataScrapeBatchListDTO> {
    const qs = new URLSearchParams()
    if (params?.limit) qs.set("limit", String(params.limit))
    if (params?.offset) qs.set("offset", String(params.offset))
    const suffix = qs.toString() ? `?${qs.toString()}` : ""
    return httpClient.get<import("./types").MetadataScrapeBatchListDTO>(`/metadata/scrape-batches${suffix}`)
  },

  getMetadataScrapeBatch(batchId: string): Promise<import("./types").MetadataScrapeBatchDetailDTO> {
    return httpClient.get<import("./types").MetadataScrapeBatchDetailDTO>(
      `/metadata/scrape-batches/${encodeURIComponent(batchId)}`,
    )
  },

  revertMetadataScrapeBatch(
    batchId: string,
    changeIds?: string[],
  ): Promise<import("./types").RevertMetadataScrapeResultDTO> {
    return httpClient.post<import("./types").RevertMetadataScrapeResultDTO>(
      `/metadata/scrape-batches/${encodeURIComponent(batchId)}/revert`,
      changeIds && changeIds.length > 0 ? { changeIds } : {},
    )
  },

  listFileRecoveryCandidates(): Promise<import("./types").FileRecoverySnapshotDTO> {
    return httpClient.get<import("./types").FileRecoverySnapshotDTO>("/maintenance/file-recovery/candidates")
  },

  confirmFileRecoveryCandidate(candidateId: string): Promise<import("./types").MovieFileRecoveryCandidateDTO> {
    return httpClient.post<import("./types").MovieFileRecoveryCandidateDTO>(
      `/maintenance/file-recovery/candidates/${encodeURIComponent(candidateId)}/confirm`,
      {},
    )
  },

  rejectFileRecoveryCandidate(candidateId: string): Promise<{ id: string; status: string }> {
    return httpClient.post<{ id: string; status: string }>(
      `/maintenance/file-recovery/candidates/${encodeURIComponent(candidateId)}/reject`,
      {},
    )
  },
}
