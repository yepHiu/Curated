import { mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import ControlBoardOverlay from "./ControlBoardOverlay.vue"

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
})

afterEach(() => {
  document.body.replaceChildren()
  vi.restoreAllMocks()
})

describe("ControlBoardOverlay", () => {
  it("opens as a full-screen overlay, closes on Escape, and restores focus to the trigger", async () => {
    const trigger = document.body.appendChild(document.createElement("button"))
    trigger.textContent = "Open"
    trigger.focus()

    const wrapper = mount(ControlBoardOverlay, {
      props: {
        open: false,
        "onUpdate:open": (value: boolean) => {
          void wrapper.setProps({ open: value })
        },
      },
      attachTo: document.body,
    })

    expect(document.querySelector("[data-control-board-overlay]")).toBeNull()

    await wrapper.setProps({ open: true })
    await nextTick()
    expect(document.querySelector("[data-control-board-overlay]")).not.toBeNull()
    expect(document.querySelector("[data-board-coverage-summary]")).not.toBeNull()

    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }))
    await nextTick()
    await nextTick()
    expect(document.querySelector("[data-control-board-overlay]")).toBeNull()
    expect(document.activeElement).toBe(trigger)

    wrapper.unmount()
  })
})
