import { computed, onScopeDispose, ref, watch, type Ref } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { photoStitchOrder, readPhotoEdges, type PhotoEdges } from '@/lib/photo-stitch'
import { getMessagePolicy } from '@/lib/message-policy'

/** Local to this browser or desktop profile. Do not include it in server viewer patches. */
export function usePhotoStitchPreference() {
  return useLocalStorage('curated-photo-auto-stitch', true, { writeDefaults: false, flush: 'sync' })
}

type Reader = {
  enabled: Readonly<Ref<boolean>>
  pages: Readonly<Ref<readonly { imageUrl?: string }[]>>
  index: Ref<number>
  adjacent: Ref<number | undefined>
  blocked: Readonly<Ref<boolean>>
  visible: Ref<boolean>
  failed: Ref<Set<number>>
}

/** One reader instance per book. A detection may change the layout only on page entry. */
export function usePhotoStitch({ enabled, pages, index, adjacent, blocked, visible, failed }: Reader) {
  const order = ref<[number, number]>()
  const notice = ref(false)
  // Only a cold direct open may take one more frame. Ordinary turns never wait.
  const preparing = ref(enabled.value)
  const dismissed = new Set<number>()
  const announced = new Set<number>()
  const loaded = new Set<number>()
  const edges = new Map<number, PhotoEdges>()
  const pending = new Map<number, HTMLImageElement>()
  const bounds = computed(() => [Math.min(index.value, adjacent.value ?? index.value), Math.max(index.value, adjacent.value ?? index.value)] as const)
  let direction = 0
  let accepting = enabled.value
  let frame = 0
  let timeout: ReturnType<typeof setTimeout> | undefined
  let lastNotice = -Infinity

  function stopNotice() {
    clearTimeout(timeout)
    notice.value = false
  }

  function closeEntry() {
    preparing.value = false
    accepting = false
    if (frame) cancelAnimationFrame(frame)
    frame = 0
  }

  function reset() {
    closeEntry()
    stopNotice()
    loaded.clear()
    if (order.value) adjacent.value = undefined
    order.value = undefined
  }

  function manual() {
    const [start, end] = bounds.value
    if (start !== end) dismissed.add(start)
    reset()
  }

  function match(start: number) {
    if (dismissed.has(start) || failed.value.has(start) || failed.value.has(start + 1)) return 0
    const a = edges.get(start), b = edges.get(start + 1)
    return a && b ? photoStitchOrder(a, b) : 0
  }

  /** Never turn back onto the single page we just left. Reject competing matches. */
  function decide() {
    if (!accepting || !enabled.value || blocked.value || adjacent.value != null) return
    const n = index.value
    const before = match(n - 1), after = match(n)
    if (before && after) return
    const start = before && direction <= 0 ? n - 1 : after && direction >= 0 ? n : undefined
    if (start == null || match(start - 1) || match(start + 1)) return
    closeEntry()
    order.value = (before || after) > 0 ? [start, start + 1] : [start + 1, start]
    adjacent.value = n === start ? n + 1 : n - 1
  }

  function enter(step: number) {
    reset()
    direction = step
    accepting = enabled.value
    decide()
  }

  function sample(n: number, image: HTMLImageElement) {
    if (edges.has(n)) return
    const pixels = readPhotoEdges(image)
    if (pixels) edges.set(n, pixels)
  }

  function display(n: number, image: HTMLImageElement) {
    if (!enabled.value || (n !== index.value && n !== adjacent.value)) return
    loaded.add(n)
    sample(n, image)
    if (accepting && !frame) {
      const finish = () => { decide(); closeEntry() }
      if (!preparing.value) frame = requestAnimationFrame(finish)
      else if (!waitingForNeighbor()) finish()
      else frame = requestAnimationFrame(() => { frame = requestAnimationFrame(finish) })
    }
    if (!order.value || !order.value.every(page => loaded.has(page))) return
    const start = bounds.value[0]
    if (announced.has(start)) return
    announced.add(start)
    const now = performance.now()
    if (!visible.value || blocked.value || now - lastNotice < 4000 || !getMessagePolicy('MSG-0052').toast) return
    lastNotice = now
    notice.value = true
    timeout = setTimeout(stopNotice, 1500)
  }

  function waitingForNeighbor() {
    return pending.has(index.value - 1) || pending.has(index.value + 1)
  }

  function cancel(n: number, image: HTMLImageElement) {
    pending.delete(n)
    image.onload = image.onerror = null
    image.src = ''
  }

  function clearWindow() {
    for (const [n, image] of pending) cancel(n, image)
    edges.clear()
  }

  /** Reuse the existing ±1 preload window. Extend it by one in the travel direction only. */
  function preload(n: number, extra = false) {
    const url = pages.value[n]?.imageUrl
    if (!url || pending.has(n) || edges.has(n) || failed.value.has(n)) return
    const image = new Image()
    pending.set(n, image)
    image.decoding = 'async'
    if (extra) image.fetchPriority = 'low'
    if (/^https?:/i.test(url) && !url.startsWith(location.origin + '/')) image.crossOrigin = 'anonymous'
    image.onerror = () => pending.delete(n)
    image.onload = () => {
      if (pending.get(n) !== image || !enabled.value) return
      pending.delete(n)
      sample(n, image)
      if (preparing.value && loaded.has(index.value) && !waitingForNeighbor()) {
        decide()
        closeEntry()
      }
      extendWindow()
    }
    image.src = url
  }

  function extendWindow() {
    const [start, end] = bounds.value
    const step = direction || 1
    const near = step > 0 ? end + 1 : start - 1
    if (edges.has(start) && edges.has(end) && edges.has(near)) preload(near + step, true)
  }

  watch([bounds, enabled, pages], ([[start, end], active, items], previous) => {
    if (previous[2] && previous[2] !== items) { reset(); clearWindow() }
    if (!active) { reset(); clearWindow(); return }
    for (const [n, image] of pending) {
      if (n < start - 1 || n > end + 1) cancel(n, image)
    }
    for (const n of edges.keys()) if (n < start - 4 || n > end + 4) edges.delete(n)
    for (let n = start - 1; n <= end + 1; n++) preload(n)
    extendWindow()
  }, { immediate: true })

  watch(blocked, value => { if (value) { closeEntry(); stopNotice() } })
  watch(visible, value => { if (!value) stopNotice() })
  onScopeDispose(() => { clearWindow(); closeEntry(); stopNotice() })
  return { order, notice, preparing, display, enter, manual, reset }
}
