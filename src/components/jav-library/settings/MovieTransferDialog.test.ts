import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import MovieTransferDialog from "./MovieTransferDialog.vue"

/** 使用可控的请求队列覆盖选择、预览与危险操作授权。 */
const api = vi.hoisted(() => ({ movieTransfer: vi.fn(), reloadMoviesFromApi: vi.fn() }))
/** 测试不访问 Server。 */
vi.mock("@/services/library-service", () => ({
  /** 复用本测试文件的模拟服务。 */
  useLibraryService: () => api,
}))
/** 通过显示文字定位传送到 body 的按钮。 */
function button(name: string) {
  const el = Array.from(document.querySelectorAll("button")).find(
    // 排除同名的步骤标签与辅助文字。
    (item) => item.textContent?.trim() === name,
  )
  expect(el, name).toBeDefined()
  return el!
}
const paths = [
  { id: "a", path: "/old", title: "Old" },
  { id: "b", path: "/new", title: "New" },
]
const report = {
  id: "transfer",
  source: "/old",
  target: "/new/Old",
  movies: 1,
  videos: 2,
  assets: 3,
  done: 1,
  cleaned: 0,
  bytes: 1024,
  free: 4096,
  total: 8192,
  issues: [],
  token: "plan",
}
/** 清除上一轮任务回执。 */
afterEach(() => {
  vi.resetAllMocks()
})
/** 目录入口必须先读预览，启动时只提交登记 ID 和预览回执。 */
it("binds confirmation to the selected roots and preview", async () => {
  i18n.global.locale.value = "zh-CN"
  const wrapper = mount(MovieTransferDialog, {
    props: { paths },
    attachTo: document.body,
    global: { plugins: [i18n] },
  })
  try {
    api.movieTransfer
      .mockResolvedValueOnce([{ ...report, state: "preview", done: 0 }])
      .mockResolvedValueOnce([{ ...report, state: "completed" }])
    wrapper.vm.open("a")
    await flushPromises()
    button("迁移预览").click()
    await flushPromises()
    expect(api.movieTransfer).toHaveBeenLastCalledWith({
      action: "preview",
      sourceId: "a",
      targetId: "b",
      merge: false,
      token: undefined,
    })
    expect(document.body.textContent).toContain("/new/Old")
    button("开始迁移 1 部").click()
    await flushPromises()
    expect(api.movieTransfer).toHaveBeenLastCalledWith({
      action: "start",
      sourceId: "a",
      targetId: "b",
      merge: false,
      token: "plan",
    })
    expect(button("复核可清理原件")).toBeDefined()
  } finally {
    wrapper.unmount()
  }
})
/** 清理先复核，再取得单独授权；目标不足的预览不可执行。 */
it("requires reviewed token and checkbox before cleaning", async () => {
  i18n.global.locale.value = "zh-CN"
  const wrapper = mount(MovieTransferDialog, {
    props: { paths },
    attachTo: document.body,
    global: { plugins: [i18n] },
  })
  try {
    api.movieTransfer
      .mockResolvedValueOnce([{ ...report, state: "preview", done: 0, problem: "space" }])
      .mockResolvedValueOnce([{ ...report, state: "completed" }])
      .mockResolvedValueOnce([
        {
          ...report,
          state: "reviewed",
          token: "new-token",
          eligible: 1,
          cleanBytes: 1024,
          originals: ["/old/Movie.mp4"],
        },
      ])
      .mockResolvedValueOnce([{ ...report, state: "completed", cleaned: 1 }])
    wrapper.vm.open("a")
    await flushPromises()
    button("迁移预览").click()
    await flushPromises()
    expect(button("开始迁移 1 部").disabled).toBe(true)
    wrapper.vm.open()
    await flushPromises()
    document
      .querySelector<HTMLButtonElement>("[data-movie-transfer] button:not([data-slot=dialog-close])")!
      .click()
    await flushPromises()
    expect(document.body.textContent).toContain("/old/Movie.mp4")
    expect(button("永久删除源视频").disabled).toBe(true)
    document.querySelector<HTMLButtonElement>("[role=checkbox]")!.click()
    await flushPromises()
    button("永久删除源视频").click()
    await flushPromises()
    expect(api.movieTransfer).toHaveBeenLastCalledWith({
      action: "clean",
      jobId: "transfer",
      confirm: true,
      token: "new-token",
    })
  } finally {
    wrapper.unmount()
  }
})
