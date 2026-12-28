import { mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { describe, expect, it, vi } from "vitest"
import BoardViewport from "./BoardViewport.vue"

function mockRect(el: Element, width = 1000, height = 800) {
  vi.spyOn(el, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, width, height))
}

describe("BoardViewport macOS trackpad gestures", () => {
  it("supports fine-grained macOS pinch-zoom via ctrl+wheel without rounding away small deltas", async () => {
    const wrapper = mount(BoardViewport, {
      props: { scale: 1, panX: 0, panY: 0 },
      slots: { default: "<div class='w-40 h-40'>Canvas</div>" },
    })
    const viewport = wrapper.get("[data-board-viewport]").element
    mockRect(viewport)

    for (let i = 0; i < 6; i += 1) {
      const ev = new WheelEvent("wheel", {
        bubbles: true,
        cancelable: true,
        ctrlKey: true,
        clientX: 400,
        clientY: 300,
        deltaY: -1,
      })
      viewport.dispatchEvent(ev)
      expect(ev.defaultPrevented).toBe(true)
    }
    await nextTick()
    const emitted = wrapper.emitted("update:scale") as number[][]
    expect(emitted.length).toBe(6)
    expect(emitted.at(-1)![0]).toBeGreaterThan(1.05)
  })

  it("accumulates sub-pixel two-finger trackpad pan deltas and prevents browser navigation/scroll", async () => {
    const wrapper = mount(BoardViewport, {
      props: { scale: 1, panX: 0, panY: 0 },
      slots: { default: "<div>Canvas</div>" },
    })
    const viewport = wrapper.get("[data-board-viewport]").element
    mockRect(viewport)

    for (let i = 0; i < 5; i += 1) {
      const ev = new WheelEvent("wheel", {
        bubbles: true,
        cancelable: true,
        deltaX: 0.4,
        deltaY: 0.4,
      })
      viewport.dispatchEvent(ev)
      expect(ev.defaultPrevented).toBe(true)
    }
    await nextTick()
    const emittedX = wrapper.emitted("update:panX") as number[][]
    const emittedY = wrapper.emitted("update:panY") as number[][]
    expect(emittedX.at(-1)![0]).toBeCloseTo(-2, 4)
    expect(emittedY.at(-1)![0]).toBeCloseTo(-2, 4)
  })

  it("supports Safari/WebKit gesturestart/gesturechange/gestureend pinch zoom", async () => {
    const wrapper = mount(BoardViewport, {
      props: { scale: 1, panX: 0, panY: 0 },
      slots: { default: "<div>Canvas</div>" },
    })
    const viewport = wrapper.get("[data-board-viewport]").element
    mockRect(viewport)

    const startEv = Object.assign(new Event("gesturestart", { bubbles: true, cancelable: true }), {
      scale: 1,
      clientX: 500,
      clientY: 400,
    })
    const changeEv = Object.assign(new Event("gesturechange", { bubbles: true, cancelable: true }), {
      scale: 1.5,
      clientX: 500,
      clientY: 400,
    })
    const endEv = new Event("gestureend", { bubbles: true, cancelable: true })

    viewport.dispatchEvent(startEv)
    viewport.dispatchEvent(changeEv)
    viewport.dispatchEvent(endEv)
    await nextTick()

    expect(startEv.defaultPrevented).toBe(true)
    expect(changeEv.defaultPrevented).toBe(true)
    expect(endEv.defaultPrevented).toBe(true)
    const emitted = wrapper.emitted("update:scale") as number[][]
    expect(emitted.at(-1)![0]).toBeCloseTo(1.5, 4)
  })

  it("blocks ordinary drag on interactive controls but allows Space+drag panning anywhere", async () => {
    const wrapper = mount(BoardViewport, {
      props: { scale: 1, panX: 10, panY: 20 },
      slots: { default: "<button type='button' data-btn>Click</button>" },
      attachTo: document.body,
    })
    const viewport = wrapper.get("[data-board-viewport]")
    const btn = wrapper.get("[data-btn]")

    const pointerDown = (target: Element, clientX: number, clientY: number) =>
      target.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true, cancelable: true, button: 0, clientX, clientY }))
    const pointerMove = (clientX: number, clientY: number) =>
      viewport.element.dispatchEvent(new MouseEvent("pointermove", { bubbles: true, cancelable: true, clientX, clientY }))
    const pointerUp = (clientX: number, clientY: number) =>
      viewport.element.dispatchEvent(new MouseEvent("pointerup", { bubbles: true, cancelable: true, clientX, clientY }))

    pointerDown(btn.element, 100, 100)
    pointerMove(160, 140)
    pointerUp(160, 140)
    await nextTick()
    expect(wrapper.emitted("update:panX")).toBeUndefined()

    window.dispatchEvent(new KeyboardEvent("keydown", { code: "Space" }))
    await nextTick()
    expect(viewport.attributes("data-space-pan")).toBe("true")

    pointerDown(btn.element, 100, 100)
    pointerMove(160, 140)
    pointerUp(160, 140)
    await nextTick()
    expect((wrapper.emitted("update:panX") as number[][]).at(-1)![0]).toBe(70)
    expect((wrapper.emitted("update:panY") as number[][]).at(-1)![0]).toBe(60)

    window.dispatchEvent(new KeyboardEvent("keyup", { code: "Space" }))
    wrapper.unmount()
  })
})
