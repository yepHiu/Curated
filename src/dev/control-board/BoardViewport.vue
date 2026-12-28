<script setup lang="ts">
import { computed, ref } from "vue"

const props = withDefaults(
  defineProps<{
    minScale?: number
    maxScale?: number
  }>(),
  {
    minScale: 0.2,
    maxScale: 2.5,
  },
)

const scale = defineModel<number>("scale", { default: 1 })
const panX = defineModel<number>("panX", { default: 32 })
const panY = defineModel<number>("panY", { default: 28 })

const viewportRef = ref<HTMLElement | null>(null)
const contentRef = ref<HTMLElement | null>(null)
const dragging = ref(false)
let dragStartX = 0
let dragStartY = 0
let panStartX = 0
let panStartY = 0

function clampScale(next: number): number {
  return Math.min(props.maxScale, Math.max(props.minScale, Math.round(next * 100) / 100))
}

function isInteractiveElement(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(
    target.closest(
      "button, a, input, textarea, select, [role='slider'], [role='switch'], [role='checkbox'], [role='menuitem'], [role='option'], [data-board-no-pan]",
    ),
  )
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0 && event.button !== 1) return
  if (event.button === 0 && isInteractiveElement(event.target)) return
  dragging.value = true
  dragStartX = event.clientX
  dragStartY = event.clientY
  panStartX = panX.value
  panStartY = panY.value
  viewportRef.value?.setPointerCapture?.(event.pointerId)
}

function onPointerMove(event: PointerEvent) {
  if (!dragging.value) return
  panX.value = Math.round(panStartX + (event.clientX - dragStartX))
  panY.value = Math.round(panStartY + (event.clientY - dragStartY))
}

function onPointerUp(event: PointerEvent) {
  if (!dragging.value) return
  dragging.value = false
  viewportRef.value?.releasePointerCapture?.(event.pointerId)
}

function onWheel(event: WheelEvent) {
  const viewport = viewportRef.value
  if (!viewport) return

  if (event.ctrlKey || event.metaKey) {
    event.preventDefault()
    const rect = viewport.getBoundingClientRect()
    const cursorX = event.clientX - rect.left
    const cursorY = event.clientY - rect.top
    const prevScale = scale.value
    const factor = Math.exp(-event.deltaY * 0.0025)
    const nextScale = clampScale(prevScale * factor)
    if (nextScale === prevScale) return
    const worldX = (cursorX - panX.value) / prevScale
    const worldY = (cursorY - panY.value) / prevScale
    scale.value = nextScale
    panX.value = Math.round(cursorX - worldX * nextScale)
    panY.value = Math.round(cursorY - worldY * nextScale)
    return
  }

  // 允许触控板双指自由平移画板；若内部有独立可滚动区域且未到边界则让其自行滚动
  if (event.target instanceof Element && event.target.closest("[data-board-scroll-inner]")) {
    return
  }
  event.preventDefault()
  panX.value = Math.round(panX.value - event.deltaX)
  panY.value = Math.round(panY.value - event.deltaY)
}

function zoomBy(factor: number) {
  const viewport = viewportRef.value
  const prevScale = scale.value
  const nextScale = clampScale(prevScale * factor)
  if (nextScale === prevScale) return
  if (!viewport) {
    scale.value = nextScale
    return
  }
  const rect = viewport.getBoundingClientRect()
  const cx = rect.width / 2
  const cy = rect.height / 2
  const worldX = (cx - panX.value) / prevScale
  const worldY = (cy - panY.value) / prevScale
  scale.value = nextScale
  panX.value = Math.round(cx - worldX * nextScale)
  panY.value = Math.round(cy - worldY * nextScale)
}

function resetTo100() {
  scale.value = 1
  panX.value = Math.round(panX.value)
  panY.value = Math.round(panY.value)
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
  panX.value = Math.round((viewport.clientWidth - cw * nextScale) / 2)
  panY.value = 24
}

function focusElement(selector: string, targetScale?: number) {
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
  scale.value = nextScale
  panX.value = Math.round(viewport.clientWidth / 2 - (localX + localW / 2) * nextScale)
  panY.value = Math.round(viewport.clientHeight / 2 - (localY + localH / 2) * nextScale)
}

const transformStyle = computed(() => {
  const x = Math.round(panX.value)
  const y = Math.round(panY.value)
  // 100% 时不叠加 scale()，保证实际 CSS px 尺寸与业务页面完全一致并可被测量控件精确读取
  if (scale.value === 1) {
    return {
      transform: `translate3d(${x}px, ${y}px, 0)`,
      transformOrigin: "0 0",
    }
  }
  return {
    transform: `translate3d(${x}px, ${y}px, 0) scale(${scale.value})`,
    transformOrigin: "0 0",
  }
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
    class="board-grid-bg relative min-h-0 flex-1 overflow-hidden select-none touch-none"
    :class="dragging ? 'cursor-grabbing' : 'cursor-grab'"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
    @wheel="onWheel"
  >
    <div
      ref="contentRef"
      data-board-canvas
      class="w-max will-change-transform select-text"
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
