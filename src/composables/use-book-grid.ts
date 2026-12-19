import { computed, nextTick, ref, useTemplateRef, type Ref } from "vue"
import { useMediaQuery, useResizeObserver } from "@vueuse/core"
import type { DynamicScroller } from "vue-virtual-scroller"
import {
  estimateVirtualMovieChunkHeight,
  getVirtualMovieFocusChunkIndex,
  resolveVirtualMoviePosterLoadPolicy,
} from "@/lib/library-virtual-scroll"
import {
  BOOK_VIRTUAL_ROWS_PER_CHUNK,
  parseBookGridColumnCount,
} from "@/lib/book-virtual-scroll"
import {
  RETINA_DESKTOP_DENSITY_QUERY,
  resolveMovieGridDensity,
} from "@/lib/display-density"
import { buildMovieGridChunkStyle } from "@/lib/movie-grid-template"
import { useLibraryScrollPreserve } from "@/composables/use-library-scroll-preserve"

/** 两库共享列数、分块估高和按墙面地址恢复滚动位置的逻辑。 */
export function useBookGrid(preserveKey: Ref<string>) {
  const rootEl = useTemplateRef<HTMLElement>("rootEl")
  const scroller = useTemplateRef<InstanceType<typeof DynamicScroller>>("scroller")
  const { scrollTop } = useLibraryScrollPreserve({
    scrollElRef: computed(() => (scroller.value?.$el as HTMLElement | undefined) ?? null),
    preserveKey,
  })
  const containerWidth = ref(typeof window !== "undefined" ? window.innerWidth : 1200)
  const containerHeight = ref(typeof window !== "undefined" ? window.innerHeight : 900)
  const retinaDesktopCompact = useMediaQuery(RETINA_DESKTOP_DENSITY_QUERY)
  // 低于三列窄卡宽度时启用双列密度，与加载占位使用同一断点。
  const narrow = computed(() => containerWidth.value < 504)
  const density = computed(() => narrow.value
    ? { minTrackWidth: "160px", minTrackPx: 160, gap: "12px", gapPxEstimate: 12, cardMaxWidth: "min(100%, 240px)" }
    : resolveMovieGridDensity(retinaDesktopCompact.value))
  const gridChunkStyle = computed(() =>
    buildMovieGridChunkStyle({
      minTrackWidth: density.value.minTrackWidth,
      gap: density.value.gap,
    }),
  )
  const cardFrameStyle = computed(() => ({
    maxWidth: density.value.cardMaxWidth,
  }))

  useResizeObserver(rootEl, (entries) => {
    const rect = entries[0]?.contentRect
    if (!rect) return
    if (rect.width > 0) {
      containerWidth.value = rect.width
    }
    if (rect.height > 0) {
      containerHeight.value = rect.height
    }
  })

  const columnCountFallback = computed(() =>
    Math.max(
      1,
      Math.floor(
        (containerWidth.value + density.value.gapPxEstimate) /
          (density.value.minTrackPx + density.value.gapPxEstimate),
      ),
    ),
  )

  /** 首块布局后从 getComputedStyle 读取，与 auto-fill 真实列数对齐。 */
  const measuredGridColumns = ref(0)

  /** 把块网格节点的真实列数写回，后续分块容量跟随实测列数。 */
  function onChunkGridRef(el: unknown) {
    const node =
      el && typeof el === "object" && el !== null && "$el" in el
        ? (el as { $el: unknown }).$el
        : el
    if (!node || !(node instanceof HTMLElement)) return
    void nextTick(() => {
      const n = parseBookGridColumnCount(node)
      if (node.isConnected && n > 0 && measuredGridColumns.value !== n) {
        measuredGridColumns.value = n
      }
    })
  }

  const effectiveColumnCount = computed(() =>
    measuredGridColumns.value > 0 ? measuredGridColumns.value : columnCountFallback.value,
  )

  const chunkCapacity = computed(() =>
    Math.max(1, effectiveColumnCount.value * BOOK_VIRTUAL_ROWS_PER_CHUNK),
  )

  const estimatedChunkHeight = computed(() => {
    if (narrow.value) {
      const columns = effectiveColumnCount.value
      const gap = density.value.gapPxEstimate
      const cardWidth = Math.min(240, (containerWidth.value - (columns - 1) * gap) / columns)
      // 2:3 海报扣除左右内距，再加顶部内距及正文区。
      return Math.ceil((cardWidth - 20) * 1.5 + 10 + 84 + gap) * BOOK_VIRTUAL_ROWS_PER_CHUNK
    }
    return estimateVirtualMovieChunkHeight({
      containerWidth: containerWidth.value,
      columnCount: effectiveColumnCount.value,
      rowsPerChunk: BOOK_VIRTUAL_ROWS_PER_CHUNK,
      gapPx: density.value.gapPxEstimate,
    })
  })

  const focusChunkIndex = computed(() =>
    getVirtualMovieFocusChunkIndex({
      scrollTop: scrollTop.value,
      viewportHeight: containerHeight.value,
      chunkHeight: estimatedChunkHeight.value,
    }),
  )

  /** 按块与焦点距离决定封面 loading / fetchpriority。 */
  function posterLoadPolicyForChunk(index: number) {
    return resolveVirtualMoviePosterLoadPolicy(index, focusChunkIndex.value)
  }

  return { gridChunkStyle, cardFrameStyle, onChunkGridRef, chunkCapacity, estimatedChunkHeight, posterLoadPolicyForChunk }
}
