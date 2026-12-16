import { flushPromises, mount } from "@vue/test-utils"
import { createI18n } from "vue-i18n"
import { afterEach, expect, it, vi } from "vitest"
import messages from "@/locales/zh-CN.json"
import SettingsDesktopProxySection from "./SettingsDesktopProxySection.vue"

const wrappers: ReturnType<typeof mount>[] = []
function render() {
  const i18n = createI18n({ legacy: false, locale: "zh-CN", messages: { "zh-CN": messages } })
  const wrapper = mount(SettingsDesktopProxySection, { global: { plugins: [i18n] } })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  delete window.javLibrary
})

it("hides the card in browsers and on Desktop shells without the proxy bridge", () => {
  expect(render().find("[data-desktop-proxy]").exists()).toBe(false)
  window.javLibrary = { getServerConnections: vi.fn() }
  expect(render().find("[data-desktop-proxy]").exists()).toBe(false)
})

it("edits the shared proxy inline and updates when the launcher saves", async () => {
  const manual = { active: "system", proxyMode: "manual", proxyUrl: "http://localhost:7890", restartRequired: true }
  const getDesktopProxyStatus = vi.fn().mockResolvedValue(manual)
  const saveDesktopProxy = vi.fn().mockResolvedValue({ ...manual, proxyUrl: "socks5://localhost:1080" })
  const unsubscribe = vi.fn()
  const onDesktopProxyChanged = vi.fn<(callback: () => void) => () => void>().mockReturnValue(unsubscribe)
  const openServerConnections = vi.fn()
  window.javLibrary = { getDesktopProxyStatus, saveDesktopProxy, onDesktopProxyChanged, openServerConnections }
  const wrapper = render()
  await flushPromises()
  expect(wrapper.text()).toContain("桌面端代理设置")
  expect(wrapper.find('[data-scope="desktop"]').exists()).toBe(true)
  const input = wrapper.get<HTMLInputElement>("#desktop-proxy-url")
  expect(input.element.value).toBe(manual.proxyUrl)
  await input.setValue("socks5://localhost")
  await wrapper.get("form").trigger("submit")
  await flushPromises()
  expect(saveDesktopProxy).toHaveBeenCalledWith({ proxyMode: "manual", proxyUrl: "socks5://localhost" })
  expect(input.element.value).toBe("socks5://localhost:1080")
  expect(openServerConnections).not.toHaveBeenCalled()
  expect(wrapper.get('[role="status"]').text()).toContain("系统代理")
  getDesktopProxyStatus.mockResolvedValue({ active: "direct", proxyMode: "direct", proxyUrl: "", restartRequired: false })
  onDesktopProxyChanged.mock.calls[0]![0]()
  await flushPromises()
  expect(wrapper.find("#desktop-proxy-url").exists()).toBe(false)
  expect(wrapper.find('[role="status"]').exists()).toBe(false)
  wrapper.unmount()
  expect(unsubscribe).toHaveBeenCalledOnce()
})

it("allows retrying reads and preserves a failed draft without disclosing IPC errors", async () => {
  window.javLibrary = {
    getDesktopProxyStatus: vi.fn().mockRejectedValueOnce(new Error("private path")).mockResolvedValue({ active: "manual", proxyMode: "manual", proxyUrl: "http://localhost:7890", restartRequired: false }),
    saveDesktopProxy: vi.fn().mockRejectedValue(new Error("private path")),
  }
  const wrapper = render()
  await flushPromises()
  expect(wrapper.text()).toContain("无法读取")
  await wrapper.get("button").trigger("click")
  await flushPromises()
  const input = wrapper.get<HTMLInputElement>("#desktop-proxy-url")
  await input.setValue("invalid")
  await wrapper.get("form").trigger("submit")
  await flushPromises()
  expect(wrapper.text()).toContain("未能保存")
  expect(input.element.value).toBe("invalid")
  expect(wrapper.text()).not.toContain("private path")
})
