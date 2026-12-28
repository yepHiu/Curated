<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"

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

const scale = defineModel<number>("scale", { default: 1 })
const panX = defineModel<number>("panX", { default: 32 })
const panY = defineModel<number>("panY", { default: 28 })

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
  const prevScale = scale.value
  const nextScale = clampScale(nextRawScale)
  if (nextScale === prevScale) return
  const worldX = (anchorX - panX.value) / prevScale
  const worldY = (anchorY - panY.value) / prevScale
  scale.value = nextScale
  panX.value = anchorX - worldX * nextScale
  panY.value = anchorY - worldY * nextScale
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0 && event.button !== 1) return
  const forcePan = event.button === 1 || spacePressed.value
  if (!forcePan && isInteractiveElement(event.target)) return
  event.preventDefault()
  dragging.value = true
  dragStartX = event.clientX
  dragStartY = event.clientY
  panStartX = panX.value
  panStartY = panY.value
  viewportRef.value?.setPointerCapture?.(event.pointerId)
}

function onPointerMove(event: PointerEvent) {
  if (!dragging.value) return
  panX.value = panStartX + (event.clientX - dragStartX)
  panY.value = panStartY + (event.clientY - dragStartY)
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
  if (rect.left < viewport.left || rect.right > viewport.right || rect.top < viewport.top || rect.bottom > viewport.bottom || scale.value < 0.5) {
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
    applyZoomAtPoint(scale.value * factor, cursorX, cursorY)
    return
  }

  // 允许内嵌 ScrollArea 在还有余量时自行滚动；到边界或普通区域则平滑平移画板
  if (canScrollInner(event.target, dx, dy)) return

  event.preventDefault()
  panX.value -= dx
  panY.value -= dy
}

function onGestureStart(rawEvent: Event) {
  const viewport = viewportRef.value
  if (!viewport) return
  const event = rawEvent as WebKitGestureEvent
  event.preventDefault()
  const rect = viewport.getBoundingClientRect()
  gestureStartScale = scale.value
  gestureAnchorX = typeof event.clientX === "number" ? event.clientX - rect.left : rect.width / 2
  gestureAnchorY = typeof event.clientY === "number" ? event.clientY - rect.top : rect.height / 2
  gestureWorldX = (gestureAnchorX - panX.value) / gestureStartScale
  gestureWorldY = (gestureAnchorY - panY.value) / gestureStartScale
}

function onGestureChange(rawEvent: Event) {
  const event = rawEvent as WebKitGestureEvent
  event.preventDefault()
  const nextScale = clampScale(gestureStartScale * (event.scale || 1))
  scale.value = nextScale
  panX.value = gestureAnchorX - gestureWorldX * nextScale
  panY.value = gestureAnchorY - gestureWorldY * nextScale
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
    scale.value = clampScale(scale.value * factor)
    return
  }
  const rect = viewport.getBoundingClientRect()
  applyZoomAtPoint(scale.value * factor, rect.width / 2, rect.height / 2)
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
  const cw = content.scrollWidth
  const ch = content.scrollHeight
  if (vw <= 0 || vh <= 0 || cw <= 0 || ch <= 0) return
  const nextScale = clampScale(Math.min(vw / cw, vh / ch, 1))
  scale.value = nextScale
  panX.value = (viewport.clientWidth - cw * nextScale) / 2
  panY.value = (viewport.clientHeight - ch * nextScale) / 2
}

function focusElement(selector: string, targetScale?: number, previewBelow?: number) {
  const viewport = viewportRef.value
  const content = contentRef.value
  if (!viewport || !content) return
  const target = content.querySelector(selector)
  if (!(target instanceof HTMLElement)) return
  const nextScale = targetScale === undefined ? scale.value : clampScale(targetScale)
  const contentRect = content.getBoundingClientRect()
  const targetRect = target.getBoundingClientRect()
  const currentScale = scale.value || 1
  const localX = (targetRect.left - contentRect.left) / currentScale
  const localY = (targetRect.top - contentRect.top) / currentScale
  const localW = targetRect.width / currentScale
  const localH = targetRect.height / currentScale
  if (target.hasAttribute("data-board-section")) {
    const sectionScale = clampScale(Math.min(1, (viewport.clientWidth - 48) / localW))
    scale.value = sectionScale
    panX.value = (viewport.clientWidth - localW * sectionScale) / 2 - localX * sectionScale
    panY.value = 24 - localY * sectionScale
    return
  }
  if (previewBelow !== undefined) {
    const top = Math.max(0, previewBelow - viewport.getBoundingClientRect().top + 16)
    const height = viewport.clientHeight - top
    if (height < 72) return
    const fit = clampScale(Math.min(1, (viewport.clientWidth - 32) / localW, (height - 16) / localH))
    scale.value = fit
    panX.value = viewport.clientWidth / 2 - (localX + localW / 2) * fit
    panY.value = top + height / 2 - (localY + localH / 2) * fit
    return
  }
  scale.value = nextScale
  panX.value = viewport.clientWidth / 2 - (localX + localW / 2) * nextScale
  panY.value = viewport.clientHeight / 2 - (localY + localH / 2) * nextScale
}

const transformStyle = computed(() => {
  // 100% 时仅做整数像素平移且不叠加 scale()，保证实际 CSS px 尺寸与业务页面完全一致并可精确测量
  if (Math.abs(scale.value - 1) < 1e-4) {
    return {
      transform: `translate3d(${Math.round(panX.value)}px, ${Math.round(panY.value)}px, 0)`,
      transformOrigin: "0 0",
    }
  }
  return {
    transform: `translate3d(${panX.value}px, ${panY.value}px, 0) scale(${scale.value})`,
    transformOrigin: "0 0",
  }
})

onMounted(() => {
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
    @keydown.left.self.prevent="panX += 96"
    @keydown.right.self.prevent="panX -= 96"
    @keydown.up.self.prevent="panY += 96"
    @keydown.down.self.prevent="panY -= 96"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
  >
    <div
      ref="contentRef"
      data-board-canvas
      class="w-max will-change-transform select-text"
      :class="spacePressed ? 'pointer-events-none' : ''"
      :style="transformStyle"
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
