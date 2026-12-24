import { vi } from "vitest"

/** jsdom 没有布局引擎，按实际被观察的节点投递尺寸。 */
export function stubPlayerResize() {
  const callbacks = new Map<Element, ResizeObserverCallback>()
  vi.stubGlobal("ResizeObserver", class {
    callback: ResizeObserverCallback
    constructor(callback: ResizeObserverCallback) { this.callback = callback }
    observe(target: Element) { callbacks.set(target, this.callback) }
    unobserve(target: Element) { callbacks.delete(target) }
    disconnect() {
      for (const [target, callback] of callbacks) if (callback === this.callback) callbacks.delete(target)
    }
  })
  return (target: Element, width: number, height: number) => {
    const callback = callbacks.get(target)
    if (!callback) throw new Error("Expected a resize observer on " + target.tagName)
    const entry = { target, contentRect: { width, height } } as ResizeObserverEntry
    callback([entry], {} as ResizeObserver)
  }
}
