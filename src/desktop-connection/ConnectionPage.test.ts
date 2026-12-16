import { mount, flushPromises } from "@vue/test-utils"
import { createI18n } from "vue-i18n"
import { afterEach, expect, it, vi } from "vitest"
import ConnectionPage from "./ConnectionPage.vue"
import { connectionMessages } from "./messages"

// 主题系统另有独立覆盖，本测试聚焦连接状态和操作边界。
vi.mock("@/composables/use-theme", () => ({
  /** 提供稳定主题避免系统媒体查询影响状态测试。 */
  useTheme: () => ({ resolvedMode: "dark", setThemePreference: vi.fn() }),
}))
const wrappers: ReturnType<typeof mount>[] = []
// 每例释放发现定时器及模拟桥接。
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.unstubAllGlobals() })

/** 用真实 UI 基元和本地词典挂载，模拟 Electron 的受限连接桥。 */
function render(overrides: Record<string, unknown> = {}) {
  const api = {
    list: vi.fn().mockResolvedValue({ connections: [], desktopVersion: "1.0.0", suggestedUrl: "http://localhost:8081" }),
    discover: vi.fn().mockResolvedValue([]),
    connect: vi.fn().mockResolvedValue({ ok: false, error: "Server unavailable" }),
    cancel: vi.fn().mockResolvedValue(undefined),
    forget: vi.fn().mockResolvedValue(undefined),
    checkUpdate: vi.fn().mockResolvedValue(""),
    ...overrides,
  }
  Object.defineProperty(window, "curatedConnection", { configurable: true, value: api })
  const wrapper = mount(ConnectionPage, { global: { plugins: [createI18n({ legacy: false, locale: "zh-CN", messages: connectionMessages })] } })
  wrappers.push(wrapper)
  return { wrapper, api }
}

// 多播失败不能把手动地址表单标为无效，也不能禁用手动连接。
it("keeps discovery errors local and manual connection available", async () => {
  const { wrapper, api } = render({ discover: vi.fn().mockRejectedValue(new Error("Multicast unavailable")) })
  await flushPromises()
  expect(wrapper.get('[aria-labelledby="discovery-title"]').text()).toContain("Multicast unavailable")
  expect(wrapper.find("form [role=alert]").exists()).toBe(false)
  await wrapper.get("form").trigger("submit")
  await flushPromises()
  expect(api.connect).toHaveBeenCalledWith("http://localhost:8081")
  expect(wrapper.get("form [role=alert]").text()).toContain("Server unavailable")
  expect((wrapper.get("input").element as HTMLInputElement).value).toBe("http://localhost:8081")
})

it("replaces actions on the current address with its status in both lists", async () => {
  const url = "http://localhost:8081"
  const other = "http://home.local:8081"
  const server = { name: "Home", serverId: "id" }
  const { wrapper, api } = render({
    list: vi.fn().mockResolvedValue({ connections: [{ ...server, url }], activeUrl: url, desktopVersion: "1.0.0" }),
    discover: vi.fn().mockResolvedValue([{ ...server, urls: [url, other], version: "1.0.0", expiresAt: Date.now() + 60000 }]),
  })
  await flushPromises()
  for (const section of ["recent-title", "discovery-title"]) {
    const current = wrapper.get(`[aria-labelledby="${section}"] li`)
    expect(current.text()).toContain("当前连接")
    expect(current.find("button").exists()).toBe(false)
  }
  await wrapper.get(`button[aria-label="连接到 Home（${other}）"]`).trigger("click")
  expect(api.connect).toHaveBeenCalledWith(other)
})

it("keeps forget and connect separate and reveals the form when connecting from the list", async () => {
  const url = "https://studio.example.com"
  const { wrapper, api } = render({
    list: vi.fn().mockResolvedValue({ connections: [{ url, name: "Studio", serverId: "studio" }], desktopVersion: "1.0.0" }),
  })
  await flushPromises()
  await wrapper.get('button[aria-label="忘记 Studio"]').trigger("click")
  expect(api.forget).toHaveBeenCalledWith(url)
  expect(api.connect).not.toHaveBeenCalled()
  const main = wrapper.get("main").element
  main.scrollTop = 300
  await wrapper.get(`button[aria-label="连接到 Studio（${url}）"]`).trigger("click")
  expect(main.scrollTop).toBe(0)
  expect(api.connect).toHaveBeenCalledWith(url)
  expect(api.forget).toHaveBeenCalledOnce()
})

// 连接过程中提供取消并防止重复提交，结束后恢复可编辑地址。
it("keeps cancellation available during a pending connection", async () => {
  let finish!: (value: { ok: boolean; error: string }) => void
  const pending = new Promise(resolve => { finish = resolve })
  const { wrapper, api } = render({ connect: vi.fn().mockReturnValue(pending) })
  await flushPromises()
  await wrapper.get("form").trigger("submit")
  expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeDefined()
  expect(wrapper.get('[role="status"]').text()).toContain("正在连接")
  await wrapper.get("form").trigger("submit")
  expect(api.connect).toHaveBeenCalledOnce()
  const cancel = wrapper.findAll("button").find(button => button.text() === "取消")!
  await cancel.trigger("click")
  expect(api.cancel).toHaveBeenCalledOnce()
  finish({ ok: false, error: "Cancelled" })
  await flushPromises()
  expect(wrapper.get("input").attributes("disabled")).toBeUndefined()
})

it("shows local debug tools only for a development Desktop", async () => {
  const production = render()
  await flushPromises()
  expect(production.wrapper.find("[data-connection-debug-trigger]").exists()).toBe(false)
  const development = render({ list: vi.fn().mockResolvedValue({ connections: [], desktopVersion: "0.2.0", development: true }) })
  await flushPromises()
  expect(development.wrapper.get("[data-connection-debug-trigger]").attributes("aria-haspopup")).toBe("dialog")
  await development.wrapper.get("[data-connection-debug-trigger]").trigger("click")
  expect(development.wrapper.getComponent({ name: "DesktopDebugDialog" }).props("open")).toBe(true)
})

it("opens the local settings dialog on request from Network and removes the listener on unmount", async () => {
  const remove = vi.fn()
  const onShowSettings = vi.fn<(show: () => void) => () => void>().mockReturnValue(remove)
  const readSettings = vi.fn().mockResolvedValue({ proxyMode: "direct", proxyUrl: "", loginSupported: false, launchAtLogin: false, restartRequired: false })
  const { wrapper } = render({ onShowSettings, readSettings })
  await flushPromises()
  expect(readSettings).not.toHaveBeenCalled()
  onShowSettings.mock.calls[0]![0]()
  await flushPromises()
  expect(readSettings).toHaveBeenCalledOnce()
  expect(document.querySelector("#desktop-proxy-mode")).toBeTruthy()
  wrapper.unmount()
  expect(remove).toHaveBeenCalledOnce()
})
