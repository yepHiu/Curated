import { computed, ref, watch, type ComputedRef, type Ref } from "vue"
import { HttpClientError } from "@/api/http-client"
import type { TaskDTO } from "@/api/types"
import { useCuratedCaptureQueue, type CaptureJob } from "@/composables/use-curated-capture-queue"
import { usePlayerClipCapture } from "@/composables/use-player-clip-capture"
import type { Movie } from "@/domain/movie/types"
import {
  disposeCuratedCaptureFeedbackAudio,
  playCuratedCaptureTriggerCue,
} from "@/lib/curated-frames/capture-feedback-sound"
import { listCuratedFramesPage } from "@/lib/curated-frames/db"
import { getCuratedCaptureFeedbackSoundEnabled } from "@/lib/curated-frames/settings-storage"
import type { FrameMarkerInput } from "@/lib/player-frame-markers"
import { formatPlaybackClock as formatClock } from "@/lib/player-playback-timeline"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UsePlayerCuratedCaptureOptions {
  libraryService: Pick<LibraryService, "createMovieClip" | "getTaskStatus" | "cancelMovieClip" | "extractMovieFrame">
  t: (key: string, params?: Record<string, unknown>) => string
  movie: ComputedRef<Movie>
  selectedFileId: ComputedRef<string | undefined>
  videoRef: Ref<HTMLVideoElement | null>
  currentTime: Ref<number>
  totalDurationSec: ComputedRef<number>
  getAbsolutePlaybackTime: (localTimeSec?: number) => number
  getPlaybackLoadSeq: () => number
  isPlaybackDisposed: () => boolean
  seekToAbsolutePlaybackTime: (targetSec: number) => Promise<void> | void
}

const FRAME_MARKERS_PAGE_SIZE = 200
const CLIP_PROCESSING_TIMEOUT_MS = 150_000
const CLIP_STATUS_MAX_FAILURES = 5

export function usePlayerCuratedCapture(options: UsePlayerCuratedCaptureOptions) {
  const curatedShutterActive = ref(false)
  const curatedCaptureError = ref("")
  const curatedCaptureAnnouncement = ref("")
  const curatedCaptureFeedbackSoundEnabled = ref(getCuratedCaptureFeedbackSoundEnabled())
  const clipExportTask = ref<TaskDTO | null>(null)
  const clipExportUrl = ref("")
  const clipExportError = ref("")
  const clipFormat = ref<"gif" | "mp4" | "webm">("gif")

  let clipPollTimer: number | null = null
  let clipPollGeneration = 0
  let clipPollFailures = 0
  let clipFeedbackDismissTimer: number | null = null
  let clipProcessingTimer: number | null = null
  let curatedShutterTimer: number | null = null

  const captureMovie = computed(() => ({
    ...options.movie.value,
    playbackFileId: options.selectedFileId.value,
  }))

  const clipCapture = usePlayerClipCapture({
    mediaTime: () =>
      options.videoRef.value
        ? options.getAbsolutePlaybackTime(options.videoRef.value.currentTime)
        : options.currentTime.value,
    // HTMLVideoElement.currentTime is not reactive. Feed the state machine the
    // reactive playback clock instead, refreshing it from the live video element
    // when a press starts so consecutive clips never reuse a cached timestamp.
    currentTime: options.currentTime,
    duration: computed(() => options.totalDurationSec.value),
    minDurationSec: 0.4,
    maxDurationSec: 6,
    longPressMs: 400,
    onClipReady: submitClipExport,
  })
  const clipCapturePhase = clipCapture.phase
  const clipCaptureIsRecording = clipCapture.isRecording
  const clipCaptureElapsedSec = clipCapture.elapsedSec
  const clipCaptureProgress = clipCapture.progress

  const captureQueue = useCuratedCaptureQueue()
  let pendingCaptureJob: CaptureJob | undefined

  const receiptJob = computed(() => {
    const jobs = captureQueue.jobs.value.filter(
      (job) =>
        job.movie.id === options.movie.value.id &&
        job.movie.playbackFileId === options.selectedFileId.value &&
        job.phase !== "ready",
    )
    return jobs.find((job) => job.phase === "error" || job.phase === "export-error") ?? jobs[jobs.length - 1]
  })

  const capturePreviewOpen = ref(false)
  const capturePreviewUrl = ref("")

  const captureLiveAnnouncement = computed(() => {
    const phase = clipCapturePhase.value
    if (phase === "recording") return options.t("player.clipRecording")
    if (phase === "processing") return clipExportError.value || options.t("player.clipProcessing")
    if (phase === "success") return options.t("player.clipSavedToLibrary")
    if (phase === "error") return clipExportError.value || options.t("player.clipExportFailed")
    const job = receiptJob.value
    if (job?.error) return job.error
    if (job?.committed) return options.t("curated.captureBatchSaved", { n: captureQueue.savedCount.value })
    return curatedCaptureError.value || curatedCaptureAnnouncement.value
  })

  function viewCapture(job: CaptureJob) {
    if (!job.candidate) return
    if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
    capturePreviewUrl.value = URL.createObjectURL(job.candidate.blob)
    capturePreviewOpen.value = true
  }

  watch(capturePreviewOpen, (open) => {
    if (open) return
    if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
    capturePreviewUrl.value = ""
  })

  function cancelCuratedPress() {
    clipCapture.cancelPress()
    if (pendingCaptureJob) captureQueue.dismiss(pendingCaptureJob)
    pendingCaptureJob = undefined
  }

  /** 进度条萃取帧标记：进入播放器按片加载；播放中新萃取实时追加 */
  const frameMarkers = ref<FrameMarkerInput[]>([])

  function appendCuratedFrameMarker(saved: { id: string; positionSec: number }) {
    if (frameMarkers.value.some((marker) => marker.id === saved.id)) return
    frameMarkers.value = [...frameMarkers.value, { id: saved.id, positionSec: saved.positionSec }]
  }

  watch(
    () =>
      captureQueue.jobs.value
        .filter((job) => job.committed)
        .map((job) => job.key)
        .join(","),
    () => {
      for (const job of captureQueue.jobs.value) {
        if (
          job.committed &&
          job.candidate &&
          job.movie.id === options.movie.value.id &&
          job.movie.playbackFileId === options.selectedFileId.value
        ) {
          appendCuratedFrameMarker(job.candidate)
        }
      }
    },
  )

  /** 重试保存当前分片采集，只把同来源结果加入时间轴。 */
  async function retryCapture(job: CaptureJob) {
    const result = await captureQueue.submit(job)
    if (
      result.ok &&
      options.movie.value.id === job.movie.id &&
      job.movie.playbackFileId === options.selectedFileId.value
    ) {
      appendCuratedFrameMarker(result)
    }
  }

  /** 播放源确定后按分片加载标记，丢弃切片或换片期间的迟到分页结果。 */
  async function loadCuratedFrameMarkers() {
    const movieId = options.movie.value.id
    const fileId = options.selectedFileId.value
    const loadSeq = options.getPlaybackLoadSeq()
    const singleFile = (options.movie.value.fileCount ?? 1) <= 1
    try {
      const collected: FrameMarkerInput[] = []
      for (let offset = 0; ; offset += FRAME_MARKERS_PAGE_SIZE) {
        const page = await listCuratedFramesPage({
          movieId,
          limit: FRAME_MARKERS_PAGE_SIZE,
          offset,
        })
        collected.push(
          ...page.items
            .filter((row) => row.fileId === fileId || (!row.fileId && singleFile))
            .map((row) => ({ id: row.id, positionSec: row.positionSec })),
        )
        if (page.items.length === 0 || offset + page.items.length >= page.total) break
      }
      if (
        movieId === options.movie.value.id &&
        fileId === options.selectedFileId.value &&
        loadSeq === options.getPlaybackLoadSeq()
      ) {
        frameMarkers.value = [
          ...new Map([...collected, ...frameMarkers.value].map((marker) => [marker.id, marker] as const)).values(),
        ]
      }
    } catch {
      // 标记是增强展示，加载失败时静默降级为无标记
    }
  }

  function onFrameMarkerSeek(sec: number) {
    void options.seekToAbsolutePlaybackTime(sec)
  }

  /** 锁定当前分片和时间准备截图或短片段采集。 */
  function beginCuratedPress() {
    if (clipCapture.phase.value !== "idle") return
    const video = options.videoRef.value
    if (!video || video.seeking || video.readyState < 2) return
    options.currentTime.value = options.getAbsolutePlaybackTime(video.currentTime)
    pendingCaptureJob = captureQueue.prepare(video, captureMovie.value, options.currentTime.value)
    if (!pendingCaptureJob) {
      curatedCaptureError.value = options.t("curated.captureQueueFull")
      curatedCaptureAnnouncement.value = curatedCaptureError.value
      return
    }
    void playCuratedCaptureTriggerCue(curatedCaptureFeedbackSoundEnabled.value)
    curatedShutterActive.value = true
    if (curatedShutterTimer) clearTimeout(curatedShutterTimer)
    curatedShutterTimer = window.setTimeout(() => {
      curatedShutterActive.value = false
    }, 220)
    clipCapture.startPress()
  }

  async function savePendingCuratedFrame() {
    const job = pendingCaptureJob
    pendingCaptureJob = undefined
    if (!job) return { ok: false as const, reason: options.t("player.captureNoVideo") }
    return captureQueue.submit(job)
  }

  function clearClipProcessingTimer() {
    if (clipProcessingTimer !== null) window.clearTimeout(clipProcessingTimer)
    clipProcessingTimer = null
  }

  function scheduleClipFeedbackDismiss(delayMs: number) {
    if (clipFeedbackDismissTimer !== null) window.clearTimeout(clipFeedbackDismissTimer)
    clipFeedbackDismissTimer = window.setTimeout(() => {
      clipCapture.reset()
      clipExportTask.value = null
      clipExportUrl.value = ""
      clipExportError.value = ""
      clipFeedbackDismissTimer = null
    }, delayMs)
  }

  function failClipExport(message: string) {
    if (clipPollTimer !== null) window.clearTimeout(clipPollTimer)
    clipPollTimer = null
    clearClipProcessingTimer()
    clipExportError.value = message
    clipCapture.phase.value = "error"
    scheduleClipFeedbackDismiss(3600)
  }

  async function pollClipExportTask(taskId: string, generation = clipPollGeneration) {
    if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
    if (clipPollTimer !== null) window.clearTimeout(clipPollTimer)
    let task: TaskDTO
    try {
      task = await options.libraryService.getTaskStatus(taskId)
      if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
      clipPollFailures = 0
      clipExportError.value = ""
    } catch (err) {
      if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
      clipPollFailures++
      if ((err instanceof HttpClientError && !err.retryable) || clipPollFailures >= CLIP_STATUS_MAX_FAILURES) {
        failClipExport(options.t("player.clipStatusUnavailable"))
        return
      }
      clipExportError.value = options.t("curated.clipStatusRetrying")
      clipPollTimer = window.setTimeout(
        () => void pollClipExportTask(taskId, generation),
        Math.min(30_000, 1000 * 2 ** Math.min(clipPollFailures, 5)),
      )
      return
    }
    clipExportTask.value = task
    if (task.status === "completed") {
      clearClipProcessingTimer()
      const artifactUrl = typeof task.metadata?.artifactUrl === "string" ? task.metadata.artifactUrl : ""
      clipExportUrl.value = artifactUrl
      clipCapture.phase.value = artifactUrl ? "success" : "error"
      if (artifactUrl) {
        scheduleClipFeedbackDismiss(1600)
      } else {
        clipExportError.value = options.t("player.clipExportMissingArtifact")
        scheduleClipFeedbackDismiss(3600)
      }
      return
    }
    if (["failed", "partial_failed", "cancelled"].includes(task.status)) {
      failClipExport(task.errorMessage || task.message || options.t("player.clipExportFailed"))
      return
    }
    clipPollTimer = window.setTimeout(
      () => void pollClipExportTask(taskId, generation),
      document.visibilityState === "hidden" ? 5000 : 1000,
    )
  }

  /** 冻结采集文件后发起片段导出并跟踪任务。 */
  async function submitClipExport(input: { startSec: number; endSec: number }) {
    const generation = ++clipPollGeneration
    clipPollFailures = 0
    if (clipFeedbackDismissTimer !== null) window.clearTimeout(clipFeedbackDismissTimer)
    if (clipProcessingTimer !== null) window.clearTimeout(clipProcessingTimer)
    clipProcessingTimer = window.setTimeout(() => {
      if (
        generation !== clipPollGeneration ||
        options.isPlaybackDisposed() ||
        clipCapture.phase.value !== "processing"
      ) {
        return
      }
      clipPollGeneration++
      failClipExport(options.t("player.clipExportTimedOut"))
    }, CLIP_PROCESSING_TIMEOUT_MS)
    const movieId = pendingCaptureJob?.movie.id ?? options.movie.value.id
    const clipFileId = pendingCaptureJob?.movie.playbackFileId ?? options.selectedFileId.value
    clipExportError.value = ""
    clipExportUrl.value = ""
    clipExportTask.value = null
    try {
      const video = options.videoRef.value
      if (!video) {
        throw new Error(options.t("player.captureNoVideo"))
      }
      const frameResult = await savePendingCuratedFrame()
      if (!frameResult.ok) {
        throw new Error(frameResult.reason)
      }
      if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
      if (movieId === options.movie.value.id) appendCuratedFrameMarker(frameResult)
      const task = await options.libraryService.createMovieClip(movieId, {
        fileId: clipFileId,
        format: clipFormat.value,
        startSec: input.startSec,
        endSec: input.endSec,
        fps: 10,
        width: 640,
        curatedFrameId: frameResult.id,
      })
      if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
      if (!task?.taskId) throw new Error(options.t("player.clipExportFailed"))
      clipExportTask.value = task
      clipCapture.taskId.value = task.taskId
      await pollClipExportTask(task.taskId, generation)
    } catch (err) {
      if (generation !== clipPollGeneration || options.isPlaybackDisposed()) return
      failClipExport(err instanceof Error ? err.message : options.t("player.clipExportUnavailable"))
    }
  }

  /** 捕获文件身份和时间，异步提取该来源的高清帧。 */
  async function extractSourceFrame() {
    const movie = { ...captureMovie.value, actors: [...options.movie.value.actors] }
    const position = options.getAbsolutePlaybackTime(options.videoRef.value?.currentTime ?? options.currentTime.value)
    const job = captureQueue.prepareSource(movie, position, () =>
      options.libraryService.extractMovieFrame(movie.id, position, movie.playbackFileId),
    )
    if (!job) {
      curatedCaptureError.value = options.t("curated.captureQueueFull")
      return
    }
    const result = await captureQueue.submit(job)
    if (result.ok && options.movie.value.id === movie.id) appendCuratedFrameMarker(result)
  }

  async function cancelClipExport() {
    const taskId = clipCapture.taskId.value
    if (!taskId) return
    try {
      await options.libraryService.cancelMovieClip(taskId)
      clipPollGeneration++
      if (clipPollTimer !== null) clearTimeout(clipPollTimer)
      clearClipProcessingTimer()
      clipCapture.reset()
      clipExportError.value = ""
    } catch {
      clipExportError.value = options.t("curated.clipCancelFailed")
    }
  }

  async function runCuratedCapture() {
    const job = pendingCaptureJob
    if (!job) return
    curatedCaptureError.value = ""
    const result = await savePendingCuratedFrame()
    if (options.isPlaybackDisposed() || options.movie.value.id !== job.movie.id) return
    if (!result.ok) {
      curatedCaptureAnnouncement.value = options.t("player.captureFeedbackError", { reason: result.reason })
      return
    }
    appendCuratedFrameMarker(result)
    curatedCaptureAnnouncement.value = options.t("player.captureFeedbackSuccess", {
      time: formatClock(result.positionSec),
    })
  }

  /** 为当前分片生成可重试的截图任务。 */
  function captureSingleFrame() {
    const video = options.videoRef.value
    if (!video || video.seeking || video.readyState < 2) return
    const job = captureQueue.prepare(video, captureMovie.value, options.getAbsolutePlaybackTime(video.currentTime))
    if (!job) {
      curatedCaptureError.value = options.t("curated.captureQueueFull")
      return
    }
    void playCuratedCaptureTriggerCue(curatedCaptureFeedbackSoundEnabled.value)
    void retryCapture(job)
  }

  function toggleClipRecording() {
    if (clipCapture.phase.value === "recording" || clipCapture.phase.value === "armed") {
      clipCapture.finishPress()
    } else {
      beginCuratedPress()
    }
  }

  function finishCuratedKeyup() {
    const result = clipCapture.finishPress()
    if (result.wasLongPress) return
    // When the recorder reaches its six-second cap it finishes automatically
    // before the keyup event arrives. Consume the click suppression marker so
    // releasing the key does not create an extra static frame.
    if (clipCapture.consumeClick()) return
    void runCuratedCapture()
  }

  function finishClipRecordingIfActive() {
    if (clipCapture.isRecording.value) {
      const result = clipCapture.finishPress()
      if (!result.wasLongPress) void runCuratedCapture()
    }
  }

  function revokePreviewUrl() {
    if (capturePreviewUrl.value) URL.revokeObjectURL(capturePreviewUrl.value)
  }

  function resetForSourceChange() {
    cancelCuratedPress()
    capturePreviewOpen.value = false
    clipPollGeneration += 1
    clipCapture.reset()
    if (clipPollTimer !== null) {
      clearTimeout(clipPollTimer)
      clipPollTimer = null
    }
    if (clipFeedbackDismissTimer !== null) {
      clearTimeout(clipFeedbackDismissTimer)
      clipFeedbackDismissTimer = null
    }
    clearClipProcessingTimer()
    frameMarkers.value = []
  }

  function cleanupCuratedCapture() {
    if (clipPollTimer !== null) clearTimeout(clipPollTimer)
    if (clipFeedbackDismissTimer !== null) clearTimeout(clipFeedbackDismissTimer)
    clearClipProcessingTimer()
    disposeCuratedCaptureFeedbackAudio()
    if (curatedShutterTimer) clearTimeout(curatedShutterTimer)
  }

  return {
    curatedShutterActive,
    curatedCaptureError,
    curatedCaptureAnnouncement,
    clipExportError,
    clipFormat,
    clipCapture,
    clipCapturePhase,
    clipCaptureIsRecording,
    clipCaptureElapsedSec,
    clipCaptureProgress,
    captureQueue,
    receiptJob,
    capturePreviewOpen,
    capturePreviewUrl,
    captureLiveAnnouncement,
    frameMarkers,
    viewCapture,
    cancelCuratedPress,
    retryCapture,
    loadCuratedFrameMarkers,
    onFrameMarkerSeek,
    beginCuratedPress,
    extractSourceFrame,
    cancelClipExport,
    captureSingleFrame,
    toggleClipRecording,
    finishCuratedKeyup,
    finishClipRecordingIfActive,
    revokePreviewUrl,
    resetForSourceChange,
    cleanupCuratedCapture,
  }
}
