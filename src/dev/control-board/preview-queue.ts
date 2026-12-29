import { onBeforeUnmount, provide, type InjectionKey } from "vue"

export interface PreviewTicket {
  prioritize(): void
  finish(): void
}

interface Task {
  element: HTMLElement
  iframe: boolean
  start: () => void
}

// Keep fixed-size placeholders in layout so search and fit can measure them
// before the real preview is mounted. A mounted preview keeps its local state.
export function createPreviewQueue() {
  const waiting = new Map<Element, Task>()
  const visible = new Set<Element>()
  const active = new Set<Task>()
  let frame: number | undefined
  let disposed = false
  let inspectAll = false
  const observer = typeof IntersectionObserver === "undefined" ? undefined : new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (!waiting.has(entry.target)) continue
      if (entry.isIntersecting) visible.add(entry.target)
      else visible.delete(entry.target)
    }
    schedule()
  }, { rootMargin: "160px" })

  function schedule() {
    if (!disposed && frame === undefined && waiting.size) frame = requestAnimationFrame(drain)
  }

  function remove(task: Task) {
    observer?.unobserve(task.element)
    waiting.delete(task.element)
    visible.delete(task.element)
  }

  function start(task: Task) {
    remove(task)
    if (task.iframe) active.add(task)
    task.start()
  }

  function drain() {
    frame = undefined
    let remaining = 32
    for (const task of waiting.values()) {
      if (observer && !inspectAll && !visible.has(task.element)) continue
      if (task.iframe) {
        if (active.size >= 2) continue
      } else {
        if (!remaining) {
          schedule()
          continue
        }
        remaining--
      }
      start(task)
    }
  }

  function enqueue(task: Task): PreviewTicket {
    waiting.set(task.element, task)
    if (observer) observer.observe(task.element)
    if (!observer || inspectAll) schedule()
    return {
      // Explicit navigation and try mode need not wait for background work.
      prioritize() {
        if (waiting.has(task.element)) start(task)
      },
      finish() {
        if (waiting.has(task.element)) remove(task)
        if (active.delete(task)) schedule()
      },
    }
  }

  function dispose() {
    disposed = true
    observer?.disconnect()
    if (frame !== undefined) cancelAnimationFrame(frame)
    waiting.clear()
    active.clear()
    visible.clear()
  }

  function setInspecting(open: boolean) {
    inspectAll = open
    schedule()
  }

  return { enqueue, dispose, setInspecting }
}

export const previewQueueKey: InjectionKey<ReturnType<typeof createPreviewQueue>> = Symbol("board preview queue")

export function providePreviewQueue() {
  const queue = createPreviewQueue()
  provide(previewQueueKey, queue)
  onBeforeUnmount(queue.dispose)
  return queue
}
