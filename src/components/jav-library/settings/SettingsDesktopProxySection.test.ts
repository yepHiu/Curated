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

it("opens the local editor and distinguishes active and pending settings on return", async () => {
  const getDesktopProxyStatus = vi.fn().mockResolvedValue({ active: "system", saved: "system", restartRequired: false })
  const openDesktopProxySettings = vi.fn()
  const unsubscribe = vi.fn()
  const onDesktopProxyChanged = vi.fn<(callback: () => void) => () => void>().mockReturnValue(unsubscribe)
  window.javLibrary = { getDesktopProxyStatus, openDesktopProxySettings, onDesktopProxyChanged }
  const wrapper = render()
  await flushPromises()
  expect(wrapper.text()).toContain("桌面端代理设置")
  expect(wrapper.find('[data-scope="desktop"]').exists()).toBe(true)
  expect(wrapper.text()).toContain("系统代理")
  expect(wrapper.text()).not.toContain("重新打开")
  await wrapper.get("button").trigger("click")
  expect(openDesktopProxySettings).toHaveBeenCalledWith()
  getDesktopProxyStatus.mockResolvedValue({ active: "system", saved: "direct", restartRequired: true })
  const notify = onDesktopProxyChanged.mock.calls[0]![0]
  notify()
  await flushPromises()
  expect(wrapper.text()).toContain("系统代理")
  expect(wrapper.get('[role="status"]').text()).toContain("不使用代理")
  getDesktopProxyStatus.mockResolvedValue({ active: "manual", saved: "manual", restartRequired: true })
  notify()
  await flushPromises()
  expect(wrapper.get('[role="status"]').text()).toContain("重新打开 Desktop")
  wrapper.unmount()
  expect(unsubscribe).toHaveBeenCalledOnce()
})

it("reports failures without displaying internal error details", async () => {
  window.javLibrary = {
    getDesktopProxyStatus: vi.fn().mockRejectedValue(new Error("private path")),
    openDesktopProxySettings: vi.fn().mockRejectedValue(new Error("private path")),
  }
  const wrapper = render()
  await flushPromises()
  expect(wrapper.text()).toContain("无法读取")
  await wrapper.get("button").trigger("click")
  await flushPromises()
  expect(wrapper.text()).toContain("无法打开")
  expect(wrapper.text()).not.toContain("private path")
})
