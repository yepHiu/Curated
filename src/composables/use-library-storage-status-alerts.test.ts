import { flushPromises, mount } from "@vue/test-utils"
import { computed, defineComponent, reactive } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"

const mocks = vi.hoisted(() => ({
  pushAppToast: vi.fn(),
  checkLibraryPathStorageStatus: vi.fn(),
  statuses: [] as Array<Record<string, unknown>>,
}))

const state = reactive(mocks)

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    libraryPathStorageStatuses: computed(() => state.statuses),
    checkLibraryPathStorageStatus: mocks.checkLibraryPathStorageStatus,
  }),
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: mocks.pushAppToast,
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

async function mountStorageStatusHarness() {
  vi.resetModules()
  vi.stubEnv("VITE_USE_WEB_API", "true")
  const { useLibraryStorageStatusAlerts } = await import(
    "@/composables/use-library-storage-status-alerts"
  )
  const Harness = defineComponent({
    setup() {
      useLibraryStorageStatusAlerts()
      return () => null
    },
  })
  return mount(Harness)
}

afterEach(() => {
  vi.clearAllMocks()
  vi.unstubAllEnvs()
  sessionStorage.clear()
  state.statuses = []
  localStorage.clear()
  vi.useRealTimers()
})

describe("useLibraryStorageStatusAlerts", () => {
  it("pushes a storage notification for one offline library path", async () => {
    state.statuses = [
      {
        libraryPathId: "library-b",
        title: "Cold storage",
        path: "F:/Offline/Collections",
        status: "offline",
        message: "The storage device may be offline or disconnected.",
        canRescan: false,
        canImport: false,
      },
    ]
    mocks.checkLibraryPathStorageStatus.mockResolvedValueOnce(undefined)

    const wrapper = await mountStorageStatusHarness()
    await flushPromises()

    expect(mocks.checkLibraryPathStorageStatus).toHaveBeenCalledTimes(1)
    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      expect.stringContaining("toasts.storagePathOffline"),
      expect.objectContaining({ variant: "warning" }),
    )
    const { useNotificationCenter } = await import("./use-notification-center")
    expect(useNotificationCenter().needsYouNotifications.value[0]).toMatchObject({
      type: "storage", title: "notificationCenter.titles.storageOffline",
      source: { route: "/settings?section=library", libraryPathId: "library-b" },
    })
    wrapper.unmount()
  })

  it("aggregates multiple abnormal paths into one toast", async () => {
    state.statuses = [
      {
        libraryPathId: "library-a",
        title: "Archive A",
        path: "D:/Media/A",
        status: "offline",
        message: "offline",
      },
      {
        libraryPathId: "library-b",
        title: "Archive B",
        path: "E:/Media/B",
        status: "volume_mismatch",
        message: "wrong disk",
      },
    ]
    mocks.checkLibraryPathStorageStatus.mockResolvedValueOnce(undefined)

    const wrapper = await mountStorageStatusHarness()
    await flushPromises()

    expect(mocks.pushAppToast).toHaveBeenCalledWith(
      expect.stringContaining("toasts.storagePathsAbnormal"),
      expect.objectContaining({ variant: "warning" }),
    )
    const { useNotificationCenter } = await import("./use-notification-center")
    const center = useNotificationCenter()
    expect(center.unreadCount.value).toBe(2)
    center.clearAll()
    expect(center.unreadCount.value).toBe(2)
    state.statuses = [{ ...state.statuses[0], status: "online" }, state.statuses[1]]
    await flushPromises()
    expect(center.needsYouNotifications.value.map(n => n.source?.libraryPathId)).toEqual(["library-b"])
    center.dismissOne(center.needsYouNotifications.value[0].id)
    state.statuses = [...state.statuses]
    await flushPromises()
    expect(center.unreadCount.value).toBe(0)
    const offline = state.statuses
    state.statuses = offline.map(item => ({ ...item, status: "online" }))
    await flushPromises()
    state.statuses = offline
    await flushPromises()
    expect(center.unreadCount.value).toBe(1)
    state.statuses = []
    await flushPromises()
    expect(center.unreadCount.value).toBe(0)
    wrapper.unmount()
  })

  it("rechecks only abnormal paths and stops after recovery", async () => {
    vi.useFakeTimers()
    state.statuses = [
      { libraryPathId: "a", status: "offline" }, { libraryPathId: "b", status: "online" },
    ]
    const wrapper = await mountStorageStatusHarness()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(mocks.checkLibraryPathStorageStatus).toHaveBeenLastCalledWith(["a"])
    state.statuses = state.statuses.map(item => ({ ...item, status: "online" }))
    await flushPromises()
    await vi.advanceTimersByTimeAsync(120_000)
    expect(mocks.checkLibraryPathStorageStatus).toHaveBeenCalledTimes(2)
    expect(mocks.pushAppToast).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it("does not toast when all library paths are online", async () => {
    state.statuses = [
      {
        libraryPathId: "library-a",
        title: "Archive A",
        path: "D:/Media/A",
        status: "online",
        message: "online",
      },
    ]
    mocks.checkLibraryPathStorageStatus.mockResolvedValueOnce(undefined)

    const wrapper = await mountStorageStatusHarness()
    await flushPromises()

    expect(mocks.pushAppToast).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
