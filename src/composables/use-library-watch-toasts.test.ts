import { flushPromises, mount } from "@vue/test-utils"
import { defineComponent } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { TaskDTO } from "@/api/types"

const mocks = vi.hoisted(() => ({
  translate: vi.fn(),
  getRecentTasks: vi.fn(),
  pushAppToast: vi.fn(),
  reloadMoviesFromApi: vi.fn(),
  reloadComicsFromApi: vi.fn(),
  bumpMovieImageVersion: vi.fn(),
  subscribeBackendEvents: vi.fn(),
}))

vi.mock("@/api/endpoints", () => ({
  api: {
    getRecentTasks: mocks.getRecentTasks,
  },
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: mocks.pushAppToast,
  taskTerminalToastVariant: (status: TaskDTO["status"]) => {
    if (status === "completed") return "success"
    if (status === "partial_failed") return "warning"
    if (status === "failed") return "destructive"
    return "default"
  },
}))

vi.mock("@/lib/image-version", () => ({
  bumpMovieImageVersion: mocks.bumpMovieImageVersion,
}))

vi.mock("@/lib/backend-events", () => ({
  subscribeBackendEvents: mocks.subscribeBackendEvents,
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    reloadMoviesFromApi: mocks.reloadMoviesFromApi,
  }),
}))

vi.mock("@/services/comic-library-service", () => ({
  useComicLibraryService: () => ({
    reloadComicsFromApi: mocks.reloadComicsFromApi,
  }),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) => {
      mocks.translate(key, { ...params })
      return key === "toasts.libraryWatchScanDone" ? `${key}: ${params?.message ?? ""}` : key
    },
  }),
}))

function makeFsnotifyScanTask(overrides: Partial<TaskDTO> = {}): TaskDTO {
  const metadata = {
    trigger: "fsnotify",
    paths: ["E:/JAV/Curated"],
    scanTotal: 24,
    scanProcessed: 24,
    scanImported: 0,
    scanUpdated: 0,
    scanSkipped: 24,
    ...(overrides.metadata ?? {}),
  }
  return {
    taskId: "scan-1",
    type: "scan.library",
    status: "completed",
    createdAt: "2026-05-02T00:00:00.000Z",
    startedAt: "2026-05-02T00:00:01.000Z",
    finishedAt: "2026-05-02T00:00:02.000Z",
    progress: 100,
    message: "Scan finished: 24 discovered, 0 imported, 0 updated, 24 skipped",
    ...overrides,
    metadata,
  }
}

function makeComicFsnotifyScanTask(overrides: Partial<TaskDTO> = {}): TaskDTO {
  const metadata = {
    trigger: "fsnotify",
    paths: ["D:/Comics"],
    filesDiscovered: 3,
    imported: 1,
    updated: 0,
    skipped: 2,
    ...(overrides.metadata ?? {}),
  }
  return {
    taskId: "scan-comics-1",
    type: "scan.comics",
    status: "completed",
    createdAt: "2026-06-28T00:00:00.000Z",
    startedAt: "2026-06-28T00:00:01.000Z",
    finishedAt: "2026-06-28T00:00:02.000Z",
    progress: 100,
    message: "Comic scan complete",
    ...overrides,
    metadata,
  }
}

function makeLinkedScrapeTask(): TaskDTO {
  return {
    taskId: "scrape-1",
    type: "scrape.movie",
    status: "completed",
    createdAt: "2026-05-02T00:00:03.000Z",
    startedAt: "2026-05-02T00:00:04.000Z",
    finishedAt: "2026-05-02T00:00:05.000Z",
    progress: 100,
    message: "Metadata saved for ABC-100",
    metadata: {
      movieId: "movie-1",
      parentScanTaskId: "scan-1",
    },
  }
}

async function mountLibraryWatchHarness() {
  vi.resetModules()
  vi.stubEnv("VITE_USE_WEB_API", "true")
  const { useLibraryWatchToasts } = await import("@/composables/use-library-watch-toasts")
  const Harness = defineComponent({
    setup() {
      useLibraryWatchToasts()
      return () => null
    },
  })
  return mount(Harness)
}

async function pollAfterEmptySnapshot(tasks: TaskDTO[]) {
  mocks.getRecentTasks.mockResolvedValueOnce({ tasks: [] }).mockResolvedValueOnce({ tasks })
  const wrapper = await mountLibraryWatchHarness()
  await flushPromises()
  await vi.advanceTimersByTimeAsync(2000)
  return wrapper
}

afterEach(() => {
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.clearAllMocks()
  mocks.getRecentTasks.mockReset()
  vi.unstubAllEnvs()
  sessionStorage.clear()
})

describe("useLibraryWatchToasts", () => {
  it("totals a burst and isolates parent scans, repeated deliveries and later bursts", async () => {
    vi.useFakeTimers()
    const wrapper = await pollAfterEmptySnapshot([])
    const emit = mocks.subscribeBackendEvents.mock.calls[0][0].onTaskUpdated
    emit(makeFsnotifyScanTask({ metadata: { scanImported: 3 } }))
    emit(makeFsnotifyScanTask({ taskId: "second", metadata: { scanUpdated: 2 } }))
    expect(mocks.translate).toHaveBeenCalledWith("toasts.libraryWatchScanDoneWithChanges",
      expect.objectContaining({ imported: 3, updated: 2 }))
    const group = () => mocks.pushAppToast.mock.lastCall?.[1].notification.group
    const firstGroup = group()
    emit(makeFsnotifyScanTask({ taskId: "later", finishedAt: "2026-05-02T01:00:00Z", metadata: { scanUpdated: 2 } }))
    expect(group()).not.toBe(firstGroup)
    emit(makeLinkedScrapeTask())
    const scrapeGroup = group()
    emit(makeLinkedScrapeTask())
    emit({ ...makeLinkedScrapeTask(), taskId: "failed", status: "failed" })
    expect(group()).toBe(scrapeGroup)
    expect(mocks.translate).toHaveBeenCalledWith("library.batchScrapeSummary", { ok: 1, fail: 1 })
    emit({ ...makeLinkedScrapeTask(), taskId: "another", metadata: { parentScanTaskId: "second" } })
    expect(group()).not.toBe(scrapeGroup)
    wrapper.unmount()
  })

  it("silently syncs history after a restart and still announces new linked scrapes", async () => {
    vi.useFakeTimers()
    const history = [makeLinkedScrapeTask(), makeComicFsnotifyScanTask(), makeFsnotifyScanTask()]
    const next = { ...makeLinkedScrapeTask(), taskId: "scrape-2" }
    mocks.getRecentTasks.mockResolvedValueOnce({ tasks: history })
      .mockResolvedValueOnce({ tasks: [next, ...history] })

    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()
    expect(mocks.pushAppToast).not.toHaveBeenCalled()
    expect(mocks.reloadComicsFromApi).toHaveBeenCalledTimes(1)
    expect(mocks.reloadMoviesFromApi).toHaveBeenCalledWith(["movie-1"])

    const stream = mocks.subscribeBackendEvents.mock.calls[0][0]
    stream.onResync()
    await flushPromises()
    stream.onTaskUpdated(next)
    expect(mocks.pushAppToast).toHaveBeenCalledTimes(1)
    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      "toasts.libraryWatchScrapeDoneGeneric",
      expect.objectContaining({ variant: "success" }),
    )
    wrapper.unmount()
  })

  it("announces a task completed after startup even when it is in the first snapshot", async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date("2026-12-17T00:00:01.500Z"))
    const recent = makeComicFsnotifyScanTask({ finishedAt: "2026-12-17T00:00:01Z" })
    const fresh = makeFsnotifyScanTask({ finishedAt: "2026-12-17T00:00:02Z" })
    mocks.getRecentTasks.mockImplementationOnce(async () => {
      vi.setSystemTime(new Date("2026-12-17T00:00:02.500Z"))
      return { tasks: [fresh, recent] }
    })

    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()
    expect(mocks.pushAppToast).toHaveBeenCalledTimes(1)
    expect(mocks.pushAppToast).toHaveBeenCalledWith("toasts.libraryWatchScanDoneNoChanges", expect.anything())
    wrapper.unmount()
  })

  it("keeps live events active while retrying the first snapshot", async () => {
    vi.useFakeTimers()
    const live = makeComicFsnotifyScanTask()
    const tasks = [live, makeFsnotifyScanTask({ status: "failed" })]
    mocks.getRecentTasks.mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce({ tasks })
      .mockResolvedValueOnce({ tasks })

    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()
    const stream = mocks.subscribeBackendEvents.mock.calls[0][0]
    stream.onTaskUpdated(live)
    expect(mocks.pushAppToast).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(4000)
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(3)
    expect(mocks.pushAppToast).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it("handles fsnotify scan completion from backend events", async () => {
    vi.useFakeTimers()
    mocks.getRecentTasks.mockResolvedValueOnce({ tasks: [] })
    mocks.subscribeBackendEvents.mockReturnValue({ close: vi.fn() })

    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()

    const options = mocks.subscribeBackendEvents.mock.calls[0][0]
    options.onTaskUpdated(makeFsnotifyScanTask())
    await flushPromises()

    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      "toasts.libraryWatchScanDoneNoChanges",
      expect.objectContaining({ variant: "success" }),
    )
    expect(mocks.reloadMoviesFromApi).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it("closes backend event subscriptions on unmount", async () => {
    vi.useFakeTimers()
    const close = vi.fn()
    mocks.getRecentTasks.mockResolvedValueOnce({ tasks: [] })
    mocks.subscribeBackendEvents.mockReturnValue({ close })

    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()

    wrapper.unmount()

    expect(close).toHaveBeenCalledTimes(1)
  })

  it("summarizes fsnotify scan completion without exposing the raw backend message", async () => {
    vi.useFakeTimers()
    const wrapper = await pollAfterEmptySnapshot([makeFsnotifyScanTask()])

    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      "toasts.libraryWatchScanDoneNoChanges",
      expect.objectContaining({ variant: "success" }),
    )
    expect(mocks.pushAppToast).not.toHaveBeenCalledWith(
      expect.stringContaining("Scan finished:"),
      expect.anything(),
    )
    expect(mocks.reloadMoviesFromApi).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it("reloads comics when a comic fsnotify scan completes", async () => {
    vi.useFakeTimers()
    const wrapper = await pollAfterEmptySnapshot([makeComicFsnotifyScanTask()])

    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      "toasts.comicLibraryWatchScanDoneWithChanges",
      expect.objectContaining({ variant: "success" }),
    )
    expect(mocks.reloadComicsFromApi).toHaveBeenCalledTimes(1)
    expect(mocks.reloadMoviesFromApi).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it("suppresses a redundant no-change scan after a changed scan for the same paths", async () => {
    vi.useFakeTimers()
    const changed = makeFsnotifyScanTask({
      taskId: "scan-changed",
      finishedAt: "2026-05-02T00:00:02.000Z",
      message: "Scan finished: 2 discovered, 2 imported, 0 updated, 0 skipped",
      metadata: {
        scanTotal: 2,
        scanProcessed: 2,
        scanImported: 2,
        scanUpdated: 0,
        scanSkipped: 0,
      },
    })
    const noChange = makeFsnotifyScanTask({
      taskId: "scan-no-change",
      finishedAt: "2026-05-02T00:00:07.000Z",
      message: "Scan finished: 2 discovered, 0 imported, 0 updated, 2 skipped",
      metadata: {
        scanTotal: 2,
        scanProcessed: 2,
        scanImported: 0,
        scanUpdated: 0,
        scanSkipped: 2,
      },
    })
    const wrapper = await pollAfterEmptySnapshot([noChange, changed])

    expect(mocks.pushAppToast).toHaveBeenCalledTimes(1)
    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      "toasts.libraryWatchScanDoneWithChanges",
      expect.objectContaining({ variant: "success" }),
    )
    expect(mocks.pushAppToast).not.toHaveBeenCalledWith(
      "toasts.libraryWatchScanDoneNoChanges",
      expect.anything(),
    )

    wrapper.unmount()
  })

  it("counts early child scrapes before their parent scan finishes", async () => {
    vi.useFakeTimers()
    const first = makeLinkedScrapeTask()
    const wrapper = await pollAfterEmptySnapshot([{
      ...first, metadata: { ...first.metadata, parentScanTrigger: "fsnotify" },
    }])
    const emit = mocks.subscribeBackendEvents.mock.calls[0][0].onTaskUpdated
    emit(makeFsnotifyScanTask())
    emit({ ...first, taskId: "second" })
    expect(mocks.translate).toHaveBeenCalledWith("library.batchScrapeSummary", { ok: 2, fail: 0 })
    wrapper.unmount()
  })

  it("reloads the library when a linked scrape completion appears without its parent scan", async () => {
    vi.useFakeTimers()
    const wrapper = await pollAfterEmptySnapshot([makeLinkedScrapeTask()])

    expect(mocks.reloadMoviesFromApi).toHaveBeenCalledWith(["movie-1"])
    expect(mocks.bumpMovieImageVersion).toHaveBeenCalledWith("movie-1")
    expect(mocks.pushAppToast).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it("slows polling while connected and catches up after reconnect and overflow", async () => {
    // 使用假时钟验证挂载、健康连接、降级与卸载四个阶段。
    vi.useFakeTimers()
    mocks.getRecentTasks.mockResolvedValue({ tasks: [] })
    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()
    const stream = mocks.subscribeBackendEvents.mock.calls[0][0]
    stream.onOpen()
    await vi.advanceTimersByTimeAsync(59_999)
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(2)
    stream.onError()
    await vi.advanceTimersByTimeAsync(2000)
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(3)
    stream.onOpen()
    await flushPromises()
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(4)
    stream.onResync()
    await flushPromises()
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(5)
    expect(mocks.getRecentTasks).toHaveBeenLastCalledWith(100)
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(5)
  })

  it("recovers over 40 events and only invalidates when the last known task falls out of the window", async () => {
    // 同秒的 100 条记录占满窗口。先补查 45 条，再模拟完全失去衔接的情况。
    vi.useFakeTimers()
    const history = Array.from({ length: 100 }, /* 使用无变更任务隔离整库刷新。 */ (_, i) =>
      makeFsnotifyScanTask({ taskId: `old-${i}` }))
    const scrapes = Array.from({ length: 45 }, /* 每个任务都应补取对应的影片。 */ (_, i) => ({
      ...makeLinkedScrapeTask(), taskId: `scrape-${i}`, metadata: { movieId: `movie-${i}` },
    }))
    mocks.getRecentTasks.mockResolvedValueOnce({ tasks: history })
      .mockResolvedValueOnce({ tasks: [...scrapes, ...history.slice(0, 55)] })
      .mockResolvedValueOnce({ tasks: history })
    const wrapper = await mountLibraryWatchHarness()
    await flushPromises()
    const stream = mocks.subscribeBackendEvents.mock.calls[0][0]
    stream.onResync()
    await flushPromises()
    expect(mocks.reloadMoviesFromApi).toHaveBeenCalledTimes(1)
    expect(mocks.reloadMoviesFromApi.mock.calls[0][0]).toHaveLength(45)
    expect(mocks.reloadComicsFromApi).not.toHaveBeenCalled()
    stream.onResync()
    await flushPromises()
    expect(mocks.reloadMoviesFromApi).toHaveBeenLastCalledWith()
    expect(mocks.reloadComicsFromApi).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it("serializes gap recovery and ignores a late result after unmount", async () => {
    // 多次缺口信号不能产生重叠请求。
    let finish!: (value: { tasks: TaskDTO[] }) => void
    const response = new Promise<{ tasks: TaskDTO[] }>((resolve) => {
      // 控制响应到达时间，重现并发请求。
      finish = resolve
    })
    mocks.getRecentTasks.mockReturnValueOnce(response)
    const wrapper = await mountLibraryWatchHarness()
    const stream = mocks.subscribeBackendEvents.mock.calls[0][0]
    stream.onResync()
    stream.onResync()
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    finish({ tasks: [makeLinkedScrapeTask()] })
    await flushPromises()
    expect(mocks.reloadMoviesFromApi).not.toHaveBeenCalled()
    expect(mocks.getRecentTasks).toHaveBeenCalledTimes(1)
  })
})
