import { mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { afterEach, expect, it, vi } from "vitest"
import ControlInspector from "./ControlInspector.vue"
import { controlAt, innerAt } from "./control-measurement"

vi.mock("vue-i18n", () => ({ useI18n: () => ({ t: (key: string) => key }) }))

afterEach(() => {
  vi.restoreAllMocks()
  document.body.replaceChildren()
})

it("selects the control while keeping a pointer-transparent icon available at the hit coordinates", () => {
  const button = document.createElement("button")
  button.innerHTML = '<svg style="pointer-events:none"><path /></svg>'
  const svg = button.querySelector("svg")!
  vi.spyOn(svg, "getBoundingClientRect").mockReturnValue(new DOMRect(8, 8, 16, 16))
  expect(controlAt(svg.firstElementChild!)).toBe(button)
  expect(innerAt(button, 16, 16)).toBe(svg)
  expect(innerAt(button, 2, 2)).toBe(button)
})

it("blocks business actions during selection and releases capture on a route change or unmount", async () => {
  const wrapper = mount(ControlInspector, { props: { active: true, page: "/library", showTrigger: false } })
  const button = document.body.appendChild(document.createElement("button"))
  button.textContent = "Filter"
  const rect = new DOMRect(10, 30, 40.5, 32)
  vi.spyOn(button, "getBoundingClientRect").mockReturnValue(rect)
  vi.spyOn(button, "getClientRects").mockReturnValue(Object.assign([rect], { item: () => rect }))
  const act = vi.fn()
  button.addEventListener("pointerdown", act)
  button.addEventListener("click", act)
  try {
    button.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true, cancelable: true }))
    button.click()
    await nextTick()
    expect(act).not.toHaveBeenCalled()
    expect(document.querySelector("[data-control-inspector] section")?.textContent).toContain("Filter · 40.5 × 32 CSS px")
    await wrapper.setProps({ page: "/settings" })
    expect(document.querySelector("[data-control-inspector]")).toBeNull()
    button.click()
    expect(act).toHaveBeenCalledOnce()
    window.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyM", altKey: true, shiftKey: true }))
    await nextTick()
    expect(document.querySelector("[data-control-inspector]")).not.toBeNull()
  } finally {
    wrapper.unmount()
  }
  button.click()
  expect(act).toHaveBeenCalledTimes(2)
})
