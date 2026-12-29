import { mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { createMemoryHistory, createRouter } from "vue-router"
import { i18n } from "@/i18n"
import DevEnvironmentBadge from "./DevEnvironmentBadge.vue"

function renderBadge() {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: "/", component: {} },
    { path: "/control-board", component: {} },
  ] })
  return mount(DevEnvironmentBadge, { global: { plugins: [i18n, router] } })
}

afterEach(() => vi.unstubAllEnvs())

describe("DevEnvironmentBadge", () => {
  it("does not show developer entries in production", () => {
    vi.stubEnv("DEV", false)
    expect(renderBadge().find("button, a").exists()).toBe(false)
  })

  it("opens debug tools", async () => {
    const wrapper = renderBadge()
    await wrapper.get('[aria-label="Open debug tools"]').trigger("click")
    expect(wrapper.emitted("showDebugTools")).toHaveLength(1)
  })

  it("opens the inspector directly beside debug", async () => {
    const wrapper = renderBadge()
    await wrapper.get("[data-dev-debug-trigger] + button").trigger("click")
    expect(wrapper.emitted("inspect")).toHaveLength(1)
    expect(wrapper.emitted("showDebugTools")).toBeUndefined()
  })

  it("links to the control board beside measure control", () => {
    const wrapper = renderBadge()
    expect(wrapper.get("[data-control-board-trigger]").attributes("href")).toBe("/control-board")
    expect(wrapper.emitted("inspect")).toBeUndefined()
    expect(wrapper.emitted("showDebugTools")).toBeUndefined()
  })

  it("keeps the dev watermark without a separate perf entry", () => {
    const wrapper = renderBadge()

    expect(wrapper.text()).toContain("dev")
    expect(wrapper.text()).not.toContain("perf")
  })
})
