import { flushPromises, mount } from "@vue/test-utils"
import { createMemoryHistory, createRouter, RouterView } from "vue-router"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { i18n as globalI18n } from "@/i18n"
import ControlBoardPage from "./ControlBoardPage.vue"

beforeEach(() => {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
  if (typeof globalThis.ResizeObserver === "undefined") {
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver
  }
  if (typeof globalThis.IntersectionObserver === "undefined") {
    globalThis.IntersectionObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
      takeRecords() { return [] }
    } as unknown as typeof IntersectionObserver
  }
})

afterEach(() => {
  document.body.replaceChildren()
  vi.restoreAllMocks()
})

describe("ControlBoardPage", () => {
  it("renders a standalone page and returns to home on Escape after direct entry", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/", name: "home", component: { render: () => null } },
        { path: "/control-board", name: "control-board", component: ControlBoardPage },
      ],
    })
    await router.push("/control-board")
    const wrapper = mount(RouterView, {
      global: { plugins: [globalI18n, router] },
      attachTo: document.body,
    })
    expect(wrapper.find("main[data-control-board-page]").exists()).toBe(true)
    const sections = Array.from(document.querySelectorAll<HTMLElement>("[data-board-section]"))
    expect(sections.map(section => section.dataset.boardSection)).toEqual([
      "typography", "surfaces", "icons", "primitives", "overlays", "business",
    ])
    expect(document.querySelector("[data-specimen-render-error]")).toBeNull()

    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }))
    await flushPromises()
    expect(router.currentRoute.value.name).toBe("home")
    expect(wrapper.find("[data-control-board-page]").exists()).toBe(false)
    wrapper.unmount()
  })
})
