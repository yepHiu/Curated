import { onBeforeUnmount, onMounted } from "vue"
import { useI18n } from "vue-i18n"
import { api } from "@/api/endpoints"
import type { TaskDTO } from "@/api/types"
import { pushAppToast, taskTerminalToastVariant } from "@/composables/use-app-toast"
import { isUnchangedMovieScan } from "@/lib/movie-scan-changes"
import { bumpMovieImageVersion } from "@/lib/image-version"
import {
  subscribeBackendEvents,
  type BackendEventSubscription,
} from "@/lib/backend-events"
import { useComicLibraryService } from "@/services/comic-library-service"
import { useLibraryService } from "@/services/library-service"

const USE_WEB = import.meta.env.VITE_USE_WEB_API === "true"
const POLL_MS = 2000
const HEALTHY_POLL_MS = 60_000
const RECENT_LIMIT = 100
const REDUNDANT_NO_CHANGE_SCAN_WINDOW_MS = 15_000

/** 同标签页刷新后仍会去拉 recent tasks；持久化已弹过的 taskId，避免每次 F5 重复 toast */
const SEEN_TOAST_STORAGE_KEY = "curated-library-watch-toast-seen-ids"
const MAX_PERSISTED_SEEN_IDS = 400

function readSeenToastIds(): Set<string> {
  try {
    const raw = sessionStorage.getItem(SEEN_TOAST_STORAGE_KEY)
    if (!raw) return new Set()
    const arr = JSON.parse(raw) as unknown
    if (!Array.isArray(arr)) return new Set()
    return new Set(arr.filter((x): x is string => typeof x === "string" && x.length > 0))
  } catch {
    return new Set()
  }
}

function persistSeenToastIds(seen: Set<string>) {
  try {
    let ids = [...seen]
    if (ids.length > MAX_PERSISTED_SEEN_IDS) {
      ids = ids.slice(-MAX_PERSISTED_SEEN_IDS)
      seen.clear()
      for (const id of ids) {
        seen.add(id)
      }
    }
    sessionStorage.setItem(SEEN_TOAST_STORAGE_KEY, JSON.stringify(ids))
  } catch {
    /* quota / private mode */
  }
}

function isTerminalStatus(s: TaskDTO["status"]): boolean {
  return (
    s === "completed" ||
    s === "failed" ||
    s === "partial_failed" ||
    s === "cancelled"
  )
}

function isMovieFsnotifyScan(task: TaskDTO): boolean {
  const tr = task.metadata?.trigger
  return task.type === "scan.library" && tr === "fsnotify"
}

function isComicFsnotifyScan(task: TaskDTO): boolean {
  const tr = task.metadata?.trigger
  return task.type === "scan.comics" && tr === "fsnotify"
}

function parentScanId(task: TaskDTO): string {
  const p = task.metadata?.parentScanTaskId
  return typeof p === "string" ? p : ""
}

function movieId(task: TaskDTO): string {
  const mid = task.metadata?.movieId
  return typeof mid === "string" ? mid : ""
}

function taskMetaString(task: TaskDTO, key: string): string {
  const value = task.metadata?.[key]
  return typeof value === "string" ? value : ""
}

function taskFinishedMs(task: TaskDTO): number {
  const raw = task.finishedAt?.trim()
  if (!raw) return 0
  const ms = Date.parse(raw)
  return Number.isFinite(ms) ? ms : 0
}

function scanPathsKey(task: TaskDTO): string {
  const raw = task.metadata?.paths
  if (!Array.isArray(raw)) return ""
  const paths = raw.filter((x): x is string => typeof x === "string" && x.trim().length > 0)
  if (paths.length === 0) return ""
  return [...paths].sort().join("\u0000")
}

function taskHasMetadata(task: TaskDTO, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(task.metadata ?? {}, key)
}

function taskMetaNumber(task: TaskDTO, key: string): number {
  const value = task.metadata?.[key]
  if (typeof value === "number" && Number.isFinite(value)) {
    return value
  }
  if (typeof value === "string") {
    const n = Number(value)
    return Number.isFinite(n) ? n : 0
  }
  return 0
}

function fsnotifyScanChanged(task: TaskDTO): boolean {
  return taskMetaNumber(task, "scanImported") + taskMetaNumber(task, "scanUpdated") > 0
}

function fsnotifyScanNoChange(task: TaskDTO): boolean {
  const hasScanCounters =
    taskHasMetadata(task, "scanTotal") ||
    taskHasMetadata(task, "scanImported") ||
    taskHasMetadata(task, "scanUpdated") ||
    taskHasMetadata(task, "scanSkipped")
  return hasScanCounters && !fsnotifyScanChanged(task)
}

/** Polls GET /api/tasks/recent and shows toasts for fsnotify-driven scan + linked scrape completions. */
/** 仅处理本会话开始后结束的任务，避免首次拉 recent 时对历史 asset.download 全员 bump */
let libraryWatchAppMountedAtMs = 0

function taskFinishedAfterSessionStart(task: TaskDTO): boolean {
  const raw = task.finishedAt?.trim()
  if (!raw) return false
  const ms = Date.parse(raw)
  return Number.isFinite(ms) && ms >= libraryWatchAppMountedAtMs
}

export function useLibraryWatchToasts() {
  const { t } = useI18n()
  const libraryService = useLibraryService()
  const comicService = useComicLibraryService()
  let timer: ReturnType<typeof setTimeout> | undefined
  let reconnecting = false
  let connected = false
  let disposed = false
  let polling = false
  let catchUp = false
  let gap = false
  let hasRecentSnapshot = false
  let lastRecentHead: string | undefined
  const seenToastIds = readSeenToastIds()
  const fsnotifyScanParents = new Set<string>()
  const bumpedAssetDownloadTaskIds = new Set<string>()
  const changedScanFinishedAtByPaths = new Map<string, number>()
  let backendEventsSubscription: BackendEventSubscription | null = null

  function markToastSeen(taskId: string) {
    seenToastIds.add(taskId)
    persistSeenToastIds(seenToastIds)
  }

  function libraryWatchScanToastMessage(task: TaskDTO): string {
    const hasScanCounters =
      taskHasMetadata(task, "scanTotal") ||
      taskHasMetadata(task, "scanImported") ||
      taskHasMetadata(task, "scanUpdated") ||
      taskHasMetadata(task, "scanSkipped")
    if (!hasScanCounters) {
      return t("toasts.libraryWatchScanDone", { message: task.message ?? "" })
    }

    const discovered = taskMetaNumber(task, "scanTotal")
    const imported = taskMetaNumber(task, "scanImported")
    const updated = taskMetaNumber(task, "scanUpdated")
    const skipped = taskMetaNumber(task, "scanSkipped")
    if (imported + updated === 0) {
      return t("toasts.libraryWatchScanDoneNoChanges", { discovered, skipped })
    }
    return t("toasts.libraryWatchScanDoneWithChanges", {
      discovered,
      imported,
      updated,
      skipped,
    })
  }

  function comicLibraryWatchScanToastMessage(task: TaskDTO): string {
    const hasScanCounters =
      taskHasMetadata(task, "filesDiscovered") ||
      taskHasMetadata(task, "imported") ||
      taskHasMetadata(task, "updated") ||
      taskHasMetadata(task, "skipped")
    if (!hasScanCounters) {
      return t("toasts.comicLibraryWatchScanDone", { message: task.message ?? "" })
    }

    const discovered = taskMetaNumber(task, "filesDiscovered")
    const imported = taskMetaNumber(task, "imported")
    const updated = taskMetaNumber(task, "updated")
    const skipped = taskMetaNumber(task, "skipped")
    if (imported + updated === 0) {
      return t("toasts.comicLibraryWatchScanDoneNoChanges", { discovered, skipped })
    }
    return t("toasts.comicLibraryWatchScanDoneWithChanges", {
      discovered,
      imported,
      updated,
      skipped,
    })
  }

  function rememberChangedFsnotifyScan(task: TaskDTO) {
    if (!fsnotifyScanChanged(task)) return
    const key = scanPathsKey(task)
    const finishedMs = taskFinishedMs(task)
    if (!key || finishedMs <= 0) return
    const previous = changedScanFinishedAtByPaths.get(key) ?? 0
    if (finishedMs > previous) {
      changedScanFinishedAtByPaths.set(key, finishedMs)
    }
  }

  function shouldSuppressRedundantNoChangeScan(task: TaskDTO): boolean {
    if (!isUnchangedMovieScan(task)) return false
    const key = scanPathsKey(task)
    const finishedMs = taskFinishedMs(task)
    if (!key || finishedMs <= 0) return false
    const changedFinishedMs = changedScanFinishedAtByPaths.get(key) ?? 0
    return (
      changedFinishedMs > 0 &&
      finishedMs >= changedFinishedMs &&
      finishedMs - changedFinishedMs <= REDUNDANT_NO_CHANGE_SCAN_WINDOW_MS
    )
  }

  /** 合并扫描、刮削及资源更新，同一批次仅发出一次刷新请求。 */
  function processTasks(
    tasks: TaskDTO[],
    { invalidate = false, silent = false }: { invalidate?: boolean; silent?: boolean } = {},
  ) {
    for (const task of tasks) {
      if (isTerminalStatus(task.status) && isMovieFsnotifyScan(task)) {
        rememberChangedFsnotifyScan(task)
      }
    }

    const changedMovies = new Set<string>()
    let needsMovieReload = invalidate
    let needsComicReload = invalidate
    for (const task of tasks) {
      if (!isTerminalStatus(task.status) || !isMovieFsnotifyScan(task)) {
        continue
      }
      fsnotifyScanParents.add(task.taskId)
      if (seenToastIds.has(task.taskId)) {
        continue
      }
      if (shouldSuppressRedundantNoChangeScan(task)) {
        markToastSeen(task.taskId)
        continue
      }
      markToastSeen(task.taskId)
      if (!isUnchangedMovieScan(task)) needsMovieReload = true
      if (silent && !taskFinishedAfterSessionStart(task)) continue
      const scanFailed = task.status === "failed"
      pushAppToast(libraryWatchScanToastMessage(task), {
        variant: taskTerminalToastVariant(task.status),
        ...(scanFailed || !fsnotifyScanNoChange(task)
          ? {
              notification: {
                messageId: scanFailed ? ("MSG-0013" as const) : ("MSG-0027" as const),
                type: "scan" as const,
                title: scanFailed
                  ? t("notificationCenter.titles.scanFailed")
                  : t("notificationCenter.titles.scanDone"),
                source: { taskId: task.taskId },
              },
            }
          : {}),
      })
    }

    for (const task of tasks) {
      if (!isTerminalStatus(task.status) || !isComicFsnotifyScan(task)) {
        continue
      }
      if (seenToastIds.has(task.taskId)) {
        continue
      }
      markToastSeen(task.taskId)
      needsComicReload = true
      if (silent && !taskFinishedAfterSessionStart(task)) continue
      pushAppToast(comicLibraryWatchScanToastMessage(task), {
        variant: taskTerminalToastVariant(task.status),
        notification: {
          messageId: "MSG-0027",
          type: "scan",
          title: t("notificationCenter.titles.scanDone"),
          source: { taskId: task.taskId },
        },
      })
    }

    const isFsnotifyLinkedScrape = (task: TaskDTO) => {
      const parent = parentScanId(task)
      return (
        taskMetaString(task, "parentScanTrigger") === "fsnotify" ||
        taskMetaString(task, "trigger") === "fsnotify" ||
        (!!parent && fsnotifyScanParents.has(parent))
      )
    }

    for (const task of tasks) {
      if (!isTerminalStatus(task.status) || task.type !== "scrape.movie") {
        continue
      }
      if (seenToastIds.has(task.taskId)) {
        continue
      }
      markToastSeen(task.taskId)
      const mid = movieId(task).trim()
      if (mid && task.status === "completed") {
        changedMovies.add(mid)
        bumpMovieImageVersion(mid)
      } else {
        needsMovieReload = true
      }
      if (!isFsnotifyLinkedScrape(task) || (silent && !taskFinishedAfterSessionStart(task))) {
        continue
      }
      const code = taskMetaString(task, "number").trim()
      const toastKey =
        task.status === "completed"
          ? code
            ? "toasts.libraryWatchScrapeDone"
            : "toasts.libraryWatchScrapeDoneGeneric"
          : code
            ? "toasts.libraryWatchScrapeFailed"
            : "toasts.libraryWatchScrapeFailedGeneric"
      pushAppToast(t(toastKey, { code }), {
        variant: taskTerminalToastVariant(task.status),
        notification: {
          messageId: "MSG-0028",
          type: "scrape",
          title:
            task.status === "completed"
              ? t("notificationCenter.titles.scrapeDone")
              : t("notificationCenter.titles.scrapeFailed"),
          source: { taskId: task.taskId },
        },
      })
    }

    if (needsMovieReload) {
      void libraryService.reloadMoviesFromApi()
    } else if (changedMovies.size) {
      void libraryService.reloadMoviesFromApi([...changedMovies])
    }
    if (needsComicReload) {
      void comicService.reloadComicsFromApi()
    }

    for (const task of tasks) {
      if (
        !isTerminalStatus(task.status) ||
        task.type !== "asset.download" ||
        task.status !== "completed"
      ) {
        continue
      }
      if (bumpedAssetDownloadTaskIds.has(task.taskId)) continue
      if (!taskFinishedAfterSessionStart(task)) continue
      const mid = movieId(task)
      if (!mid) continue
      bumpedAssetDownloadTaskIds.add(task.taskId)
      bumpMovieImageVersion(mid)
    }

    if (fsnotifyScanParents.size > 300) {
      fsnotifyScanParents.clear()
    }
    if (changedScanFinishedAtByPaths.size > 300) {
      changedScanFinishedAtByPaths.clear()
    }
  }

  /** 使用单次定时器，上一轮结束后才安排下一轮。 */
  function schedule() {
    clearTimeout(timer)
    if (disposed || polling) return
    timer = setTimeout(poll, connected && !gap ? HEALTHY_POLL_MS : POLL_MS)
  }

  /** 订阅异常、缓冲溢出与恢复前台时立即对账，在途请求最多追加一次补查。 */
  async function poll() {
    if (disposed) return
    clearTimeout(timer)
    if (polling) {
      catchUp = true
      return
    }
    polling = true
    const recovering = gap || reconnecting
    gap = false
    try {
      const { tasks } = await api.getRecentTasks(RECENT_LIMIT)
      if (disposed) return
      // 上次最新的任务仍在窗口内时，即使历史已满也能补齐其后的所有终态。
      const lostHistory = recovering && tasks.length >= RECENT_LIMIT &&
        !tasks.some(/* 按 ID 区分同秒结束的任务。 */ task => task.taskId === lastRecentHead)
      // 重启后 sessionStorage 可能为空。首次成功拉取只同步资料库和去重记录，实时事件照常提醒。
      processTasks(tasks, { invalidate: lostHistory, silent: !hasRecentSnapshot })
      hasRecentSnapshot = true
      lastRecentHead = tasks[0]?.taskId
    } catch {
      gap = true
    } finally {
      polling = false
      if (catchUp) {
        catchUp = false
        void poll()
      } else schedule()
    }
  }

  /** 隐藏标签页可能错过任务流，恢复可见时重新读取。 */
  function checkVisibility() {
    if (document.visibilityState === "visible") {
      gap = true
      void poll()
    }
  }

  onMounted(() => {
    // Mock 模式无需连接或轮询。
    if (!USE_WEB) return
    libraryWatchAppMountedAtMs = Date.now() - 15_000
    document.addEventListener("visibilitychange", checkVisibility)
    backendEventsSubscription = subscribeBackendEvents({
      /** 初次连接复用挂载时的补查，重连后主动补齐。 */
      onOpen() {
        connected = true
        if (reconnecting || gap) {
          reconnecting = false
          gap = true
          void poll()
        } else schedule()
      },
      /** EventSource 会自动重连，期间恢复短轮询。 */
      onError() {
        connected = false
        reconnecting = true
        gap = true
        schedule()
      },
      /** 慢订阅者发生丢帧时主动补查终态。 */
      onResync() {
        gap = true
        void poll()
      },
      /** 只在完成后更新资料库。 */
      onTaskUpdated(task) {
        if (!disposed && isTerminalStatus(task.status)) processTasks([task])
      },
    })
    void poll()
  })

  onBeforeUnmount(() => {
    // 迟到的请求不能触发刷新或重新启动轮询。
    disposed = true
    clearTimeout(timer)
    document.removeEventListener("visibilitychange", checkVisibility)
    backendEventsSubscription?.close()
    backendEventsSubscription = null
  })
}
