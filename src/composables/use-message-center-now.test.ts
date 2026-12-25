import { defineComponent, ref } from "vue"
import { flushPromises, mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import type { TaskDTO } from "@/api/types"

function taskFixture(partial: Partial<TaskDTO> & Pick<TaskDTO, "taskId" | "type" | "status">): TaskDTO {
  return {
    createdAt: "2026-08-16T00:00:00Z",
    progress: 0,
    ...partial,
  }
}

const trackerState = vi.hoisted(() => ({
  activeTask: { value: null as TaskDTO | null },
  progressTask: { value: null as TaskDTO | null },
}))

vi.mock("@/composables/use-scan-task-tracker", () => ({
  useScanTaskTracker: () => trackerState,
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

const getRecentTasks = vi.hoisted(() => vi.fn())
vi.mock("@/api/endpoints", () => ({ api: { getRecentTasks } }))

async function mountNow(open = ref(false)) {
  const { useMessageCenterNow } = await import("./use-message-center-now")
  const Harness = defineComponent({
    setup() {
      const { nowItems } = useMessageCenterNow(open)
      return { nowItems }
    },
    template: `<div data-items>{{ nowItems.map((item) => item.id).join(",") }}</div>`,
  })
  return mount(Harness)
}

describe("useMessageCenterNow", () => {
  it("summarizes an in-progress import without using the scan dock copy", async () => {
    trackerState.activeTask.value = taskFixture({
      taskId: "import-1",
      type: "import.movies",
      status: "running",
      message: "Copying",
      metadata: { completedFiles: 2, totalFiles: 5 },
    })
    trackerState.progressTask.value = trackerState.activeTask.value

    const wrapper = await mountNow()
    expect(wrapper.get("[data-items]").text()).toBe("MSG-0002")
  })

  it("reads the global queue only while open and ignores stale responses", async () => {
    vi.stubEnv("VITE_USE_WEB_API", "true")
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    const open = ref(false)
    trackerState.progressTask.value = null
    trackerState.activeTask.value = taskFixture({ taskId: "film", type: "scrape.movie", status: "running" })
    const wrapper = await mountNow(open)
    try {
      expect(getRecentTasks).not.toHaveBeenCalled()
      const snapshot = { scrapeQueue: { running: 2, waiting: 3, finished: 4 } }
      getRecentTasks.mockResolvedValueOnce(snapshot)
      open.value = true
      await flushPromises()
      expect(wrapper.text()).toBe("MSG-0004")
      expect(wrapper.vm.nowItems[0]?.message).toContain('"total":9')
      let finish!: (result: typeof snapshot) => void
      getRecentTasks.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      await vi.advanceTimersByTimeAsync(2000)
      open.value = false
      await flushPromises()
      finish(snapshot)
      await vi.advanceTimersByTimeAsync(4000)
      expect(getRecentTasks).toHaveBeenCalledTimes(2)
      getRecentTasks.mockResolvedValueOnce({ tasks: [] })
      open.value = true
      await flushPromises()
      expect(wrapper.text()).toBe("MSG-0003")
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
      vi.unstubAllEnvs()
    }
  })

  it("hides terminal tasks from the Now section", async () => {
    trackerState.activeTask.value = taskFixture({
      taskId: "scan-1",
      type: "scan.library",
      status: "completed",
      message: "done",
    })
    trackerState.progressTask.value = trackerState.activeTask.value

    const wrapper = await mountNow()
    expect(wrapper.get("[data-items]").text()).toBe("")
  })
})
