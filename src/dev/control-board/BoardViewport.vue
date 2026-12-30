<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"

interface WebKitGestureEvent extends UIEvent {
  scale: number
  clientX?: number
  clientY?: number
}

const props = withDefaults(
  defineProps<{
    minScale?: number
    maxScale?: number
  }>(),
  {
    minScale: 0.025,
    maxScale: 3,
  },
)

// Accumulate input locally, including multiple trackpad events in the same frame.
const emit = defineEmits<{ zoom: [percent: number]; manualView: [] }>()
let scale = 1
let panX = 0
let panY = 0
let frame: number | undefined
let lastScale = 0
let headings: HTMLElement[] = []

function snapshot() {
  return { x: panX, y: panY, scale }
}

function restore(view: ReturnType<typeof snapshot>) {
  panX = view.x
  panY = view.y
  scale = view.scale
  paint()
}

const viewportRef = ref<HTMLElement | null>(null)
const contentRef = ref<HTMLElement | null>(null)
const dragging = ref(false)
const spacePressed = ref(false)

let dragStartX = 0
let dragStartY = 0
let panStartX = 0
let panStartY = 0

let gestureStartScale = 1
let gestureAnchorX = 0
let gestureAnchorY = 0
let gestureWorldX = 0
let gestureWorldY = 0

function clampScale(next: number): number {
  return Math.min(props.maxScale, Math.max(props.minScale, next))
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(target.closest("input, textarea, select, [contenteditable=''], [contenteditable='true']"))
}

function isInteractiveElement(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(
    target.closest(
      "button, a, input, textarea, select, [role='slider'], [role='switch'], [role='checkbox'], [role='tab'], [role='menuitem'], [role='option'], [data-board-no-pan]",
    ),
  )
}

function canScrollInner(target: EventTarget | null, dx: number, dy: number): boolean {
  if (!(target instanceof Element)) return false
  const scroller = target.closest("[data-board-scroll-inner]")
  if (!(scroller instanceof HTMLElement)) return false
  const scrollTarget = scroller.querySelector("[data-reka-scroll-area-viewport]") ?? scroller
  if (!(scrollTarget instanceof HTMLElement)) return false

  if (Math.abs(dy) >= Math.abs(dx)) {
    const atTop = scrollTarget.scrollTop <= 0
    const atBottom = scrollTarget.scrollTop + scrollTarget.clientHeight >= scrollTarget.scrollHeight - 1
    return (dy < 0 && !atTop) || (dy > 0 && !atBottom)
  }
  const atLeft = scrollTarget.scrollLeft <= 0
  const atRight = scrollTarget.scrollLeft + scrollTarget.clientWidth >= scrollTarget.scrollWidth - 1
  return (dx < 0 && !atLeft) || (dx > 0 && !atRight)
}

function normalizeWheelDelta(event: WheelEvent, viewport: HTMLElement): { dx: number; dy: number } {
  let factor = 1
  if (event.deltaMode === WheelEvent.DOM_DELTA_LINE) factor = 16
  else if (event.deltaMode === WheelEvent.DOM_DELTA_PAGE) factor = viewport.clientHeight || 800
  let dx = event.deltaX * factor
  let dy = event.deltaY * factor
  // 鼠标 Shift + 滚轮横向平移兜底
  if (event.shiftKey && dx === 0 && dy !== 0 && !event.ctrlKey && !event.metaKey) {
    dx = dy
    dy = 0
  }
  return { dx, dy }
}

function applyZoomAtPoint(nextRawScale: number, anchorX: number, anchorY: number) {
  const prevScale = scale
  const nextScale = clampScale(nextRawScale)
  if (nextScale === prevScale) return
  const worldX = (anchorX - panX) / prevScale
  const worldY = (anchorY - panY) / prevScale
  scale = nextScale
  panX = anchorX - worldX * nextScale
  panY = anchorY - worldY * nextScale
  schedulePaint()
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0 && event.button !== 1) return
  const forcePan = event.button === 1 || spacePressed.value
  if (!forcePan && isInteractiveElement(event.target)) return
  event.preventDefault()
  dragging.value = true
  dragStartX = event.clientX
  dragStartY = event.clientY
  panStartX = panX
  panStartY = panY
  viewportRef.value?.setPointerCapture?.(event.pointerId)
}

function onPointerMove(event: PointerEvent) {
  if (!dragging.value) return
  panX = panStartX + (event.clientX - dragStartX)
  panY = panStartY + (event.clientY - dragStartY)
  schedulePaint()
}

function onPointerUp(event: PointerEvent) {
  if (!dragging.value) return
  dragging.value = false
  viewportRef.value?.releasePointerCapture?.(event.pointerId)
}

function revealFocus(event: FocusEvent) {
  const target = event.target
  if (!(target instanceof HTMLElement) || !target.matches(":focus-visible")) return
  const frame = target.closest<HTMLElement>("[data-specimen-frame]")
  const viewport = viewportRef.value?.getBoundingClientRect()
  if (!frame || !viewport) return
  const rect = target.getBoundingClientRect()
  if (rect.left < viewport.left || rect.right > viewport.right || rect.top < viewport.top || rect.bottom > viewport.bottom || scale < 0.5) {
    focusElement('[data-specimen-frame="' + frame.dataset.specimenFrame + '"]', 1)
  }
}

function onWheel(event: WheelEvent) {
  const viewport = viewportRef.value
  if (!viewport) return

  const { dx, dy } = normalizeWheelDelta(event, viewport)

  // macOS 触控板捏合（Chrome / Edge / Electron / Firefox 派发 ctrlKey=true wheel）及 Ctrl/⌘+滚轮缩放
  if (event.ctrlKey || event.metaKey) {
    event.preventDefault()
    const rect = viewport.getBoundingClientRect()
    const cursorX = event.clientX - rect.left
    const cursorY = event.clientY - rect.top
    const sensitivity = event.ctrlKey ? 0.01 : 0.004
    const factor = Math.exp(-dy * sensitivity)
    applyZoomAtPoint(scale * factor, cursorX, cursorY)
    return
  }

  // 允许内嵌 ScrollArea 在还有余量时自行滚动；到边界或普通区域则平滑平移画板
  if (canScrollInner(event.target, dx, dy)) return

  event.preventDefault()
  panBy(-dx, -dy)
}

function panBy(x: number, y: number) {
  panX += x
  panY += y
  schedulePaint()
}

function onGestureStart(rawEvent: Event) {
  const viewport = viewportRef.value
  if (!viewport) return
  const event = rawEvent as WebKitGestureEvent
  event.preventDefault()
  const rect = viewport.getBoundingClientRect()
  gestureStartScale = scale
  gestureAnchorX = typeof event.clientX === "number" ? event.clientX - rect.left : rect.width / 2
  gestureAnchorY = typeof event.clientY === "number" ? event.clientY - rect.top : rect.height / 2
  gestureWorldX = (gestureAnchorX - panX) / gestureStartScale
  gestureWorldY = (gestureAnchorY - panY) / gestureStartScale
}

function onGestureChange(rawEvent: Event) {
  const event = rawEvent as WebKitGestureEvent
  event.preventDefault()
  const nextScale = clampScale(gestureStartScale * (event.scale || 1))
  scale = nextScale
  panX = gestureAnchorX - gestureWorldX * nextScale
  panY = gestureAnchorY - gestureWorldY * nextScale
  schedulePaint()
}

function onGestureEnd(rawEvent: Event) {
  rawEvent.preventDefault()
}

function onKeyDown(event: KeyboardEvent) {
  if (event.code !== "Space" || event.repeat || isEditableTarget(event.target)) return
  // 不劫持按钮焦点时的空格激活
  if (event.target instanceof Element && event.target.closest("button, a, [role='checkbox'], [role='switch']")) return
  event.preventDefault()
  spacePressed.value = true
}

function onKeyUp(event: KeyboardEvent) {
  if (event.code === "Space") spacePressed.value = false
}

function onWindowBlur() {
  spacePressed.value = false
  dragging.value = false
}

function zoomBy(factor: number) {
  const viewport = viewportRef.value
  if (!viewport) {
    scale = clampScale(scale * factor)
    return
  }
  const rect = viewport.getBoundingClientRect()
  applyZoomAtPoint(scale * factor, rect.width / 2, rect.height / 2)
}

function resetTo100() {
  const viewport = viewportRef.value
  applyZoomAtPoint(1, (viewport?.clientWidth ?? 0) / 2, (viewport?.clientHeight ?? 0) / 2)
}

function fitOverview() {
  const viewport = viewportRef.value
  const content = contentRef.value
  if (!viewport || !content) return
  const vw = viewport.clientWidth - 48
  const vh = viewport.clientHeight - 48
  // Enlarged headings from a previous page can extend beyond the new canvas.
  for (const heading of headings) heading.style.transform = ""
  lastScale = 0
  const cw = content.scrollWidth
  const ch = content.scrollHeight
  if (vw <= 0 || vh <= 0 || cw <= 0 || ch <= 0) return
  const nextScale = clampScale(Math.min(vw / cw, vh / ch, 1))
  scale = nextScale
  panX = (viewport.clientWidth - cw * nextScale) / 2
  panY = (viewport.clientHeight - ch * nextScale) / 2
  paint()
}

function focusElement(selector: string, targetScale?: number, previewBelow?: number) {
  const viewport = viewportRef.value
  const content = contentRef.value
  if (!viewport || !content) return
  const target = content.querySelector(selector)
  if (!(target instanceof HTMLElement)) return
  const nextScale = targetScale === undefined ? scale : clampScale(targetScale)
  if (frame !== undefined) paint()
  const contentRect = content.getBoundingClientRect()
  const targetRect = target.getBoundingClientRect()
  const currentScale = scale
  const localX = (targetRect.left - contentRect.left) / currentScale
  const localY = (targetRect.top - contentRect.top) / currentScale
  const localW = targetRect.width / currentScale
  const localH = targetRect.height / currentScale
  if (target.hasAttribute("data-board-section")) {
    const sectionScale = clampScale(Math.min(1, (viewport.clientWidth - 48) / localW))
    scale = sectionScale
    panX = (viewport.clientWidth - localW * sectionScale) / 2 - localX * sectionScale
    panY = 24 - localY * sectionScale
    paint()
    return
  }
  if (previewBelow !== undefined) {
    const top = Math.max(0, previewBelow - viewport.getBoundingClientRect().top + 16)
    const height = viewport.clientHeight - top
    if (height < 72) return
    const fit = clampScale(Math.min(1, (viewport.clientWidth - 32) / localW, (height - 16) / localH))
    scale = fit
    panX = viewport.clientWidth / 2 - (localX + localW / 2) * fit
    panY = top + height / 2 - (localY + localH / 2) * fit
    paint()
    return
  }
  scale = nextScale
  panX = viewport.clientWidth / 2 - (localX + localW / 2) * nextScale
  panY = viewport.clientHeight / 2 - (localY + localH / 2) * nextScale
  paint()
}

function schedulePaint() {
  if (frame !== undefined) return
  emit("manualView")
  frame = requestAnimationFrame(() => {
    frame = undefined
    paint()
  })
}

function paint() {
  if (frame !== undefined) cancelAnimationFrame(frame)
  frame = undefined
  const content = contentRef.value
  if (!content) return
  // Preserve exact CSS pixel measurements at 100%.
  content.style.transform = Math.abs(scale - 1) < 1e-4
    ? `translate3d(${Math.round(panX)}px, ${Math.round(panY)}px, 0)`
    : `translate3d(${panX}px, ${panY}px, 0) scale(${scale})`
  if (scale === lastScale) return
  // An inherited scale variable on the canvas invalidates every control's style.
  const labelScale = Math.min(5, Math.max(1, 0.78 / scale))
  for (const heading of headings) heading.style.transform = `scale(${labelScale})`
  lastScale = scale
  emit("zoom", Math.round(scale * 100))
}

onMounted(() => {
  headings = Array.from(contentRef.value!.querySelectorAll<HTMLElement>("[data-section-heading]"))
  const viewport = viewportRef.value
  if (viewport) {
    viewport.addEventListener("wheel", onWheel, { passive: false })
    viewport.addEventListener("gesturestart", onGestureStart, { passive: false })
    viewport.addEventListener("gesturechange", onGestureChange, { passive: false })
    viewport.addEventListener("gestureend", onGestureEnd, { passive: false })
  }
  window.addEventListener("keydown", onKeyDown)
  window.addEventListener("keyup", onKeyUp)
  window.addEventListener("blur", onWindowBlur)
})

onBeforeUnmount(() => {
  if (frame !== undefined) cancelAnimationFrame(frame)
  const viewport = viewportRef.value
  if (viewport) {
    viewport.removeEventListener("wheel", onWheel)
    viewport.removeEventListener("gesturestart", onGestureStart)
    viewport.removeEventListener("gesturechange", onGestureChange)
    viewport.removeEventListener("gestureend", onGestureEnd)
  }
  window.removeEventListener("keydown", onKeyDown)
  window.removeEventListener("keyup", onKeyUp)
  window.removeEventListener("blur", onWindowBlur)
})

defineExpose({
  snapshot,
  restore,
  zoomBy,
  resetTo100,
  fitOverview,
  focusElement,
})
</script>

<template>
  <div
    ref="viewportRef"
    data-board-viewport
    :data-space-pan="spacePressed ? 'true' : undefined"
    class="board-grid-bg relative min-h-0 min-w-0 flex-1 overflow-clip overscroll-none select-none touch-none"
    :class="dragging ? 'cursor-grabbing' : 'cursor-grab'"
    tabindex="0"
    aria-label="控件画板，使用方向键平移"
    @focusin="revealFocus"
    @keydown.left.self.prevent="panBy(96, 0)"
    @keydown.right.self.prevent="panBy(-96, 0)"
    @keydown.up.self.prevent="panBy(0, 96)"
    @keydown.down.self.prevent="panBy(0, -96)"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
  >
    <div
      ref="contentRef"
      data-board-canvas
      class="w-max origin-top-left will-change-transform select-text"
      :class="spacePressed ? 'pointer-events-none' : ''"
    >
      <slot />
    </div>
  </div>
</template>

<style scoped>
.board-grid-bg {
  background-color: color-mix(in srgb, var(--background) 96%, var(--foreground) 4%);
  background-image: radial-gradient(color-mix(in srgb, var(--foreground) 12%, transparent) 1px, transparent 1px);
  background-size: 20px 20px;
}
</style>
