<script setup lang="ts">
import { computed, nextTick, ref, useSlots, type HTMLAttributes } from "vue"
import { useMediaQuery, useResizeObserver } from "@vueuse/core"
import { ChevronUp } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { DynamicScroller, DynamicScrollerItem } from "vue-virtual-scroller"
import type { Movie } from "@/domain/movie/types"
import { Button } from "@/components/ui/button"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import MovieCard from "@/components/jav-library/MovieCard.vue"
import { useLibraryScrollPreserve } from "@/composables/use-library-scroll-preserve"
import {
  estimateVirtualMovieChunkHeight,
  getVirtualMovieFocusChunkIndex,
  resolveVirtualMoviePosterLoadPolicy,
} from "@/lib/library-virtual-scroll"
import {
  RETINA_DESKTOP_DENSITY_QUERY,
  resolveMovieGridDensity,
} from "@/lib/display-density"
import { buildMovieGridChunkStyle } from "@/lib/movie-grid-template"
import { cn } from "@/lib/utils"

interface MovieChunk {
  id: string
  items: Movie[]
  /** 稳定串，供虚拟列表测量缓存；避免每次渲染新建数组触发反复重算 */
  sizeKey: string
}

const props = withDefaults(
  defineProps<{
    movies: readonly Movie[]
    showCardActions?: boolean
    batchMode?: boolean
    batchSelectedIds?: readonly string[]
    emptyFiltered?: boolean
    emptyTitle?: string
    emptyDescription?: string
    scrollPreserveKey?: string
    scrollClass?: HTMLAttributes["class"]
  }>(),
  {
    batchMode: false,
    batchSelectedIds: () => [],
    emptyFiltered: false,
  },
)

const { t } = useI18n()
const slots = useSlots()

const emit = defineEmits<{
  openDetails: [movieId: string]
  openPlayer: [movieId: string]
  toggleFavorite: [payload: { movieId: string; nextValue: boolean }]
  contextMenu: [payload: { event: MouseEvent; movie: Movie }]
  toggleBatchSelect: [payload: { movieId: string; shiftKey: boolean }]
}>()

const hasHeaderSlot = computed(() => Boolean(slots.header))
const hasFooterSlot = computed(() => Boolean(slots.footer))

const batchSelectedSet = computed(() => new Set(props.batchSelectedIds ?? []))

/**
 * 虚拟块高度 = 固定行数 × 行高；块内卡片数 = 列数 × 行数，保证除最后一块外每块都是「整行满列」，
 * 避免固定 12 张/块在 8 列下变成 8+4 后下一块另起网格造成「阶梯断行」。
 */
const ROWS_PER_CHUNK = 4
const PHONE_COLUMNS = 2
const PHONE_GAP_PX = 12
/** 虚拟滚动缓冲区：上下各多渲染的块数，防止快速滚动白屏（与文档「上下各缓冲 5」对齐） */
const BUFFER_CHUNKS = 8
/** 虚拟滚动缓冲区像素：额外像素缓冲，与块数缓冲叠加使用 */
const BUFFER_PX = 1400

const rootEl = ref<HTMLElement | null>(null)
const scrollEl = ref<HTMLElement | null>(null)
const containerWidth = ref(typeof window !== "undefined" ? window.innerWidth : 1200)
const containerHeight = ref(typeof window !== "undefined" ? window.innerHeight : 900)
const retinaDesktopCompact = useMediaQuery(RETINA_DESKTOP_DENSITY_QUERY)
const phoneLayout = useMediaQuery("(width < 40rem)")
const movieGridDensity = computed(() => resolveMovieGridDensity(retinaDesktopCompact.value))
const movieGridChunkStyle = computed(() => {
  const style = buildMovieGridChunkStyle({
    minTrackWidth: movieGridDensity.value.minTrackWidth,
    gap: phoneLayout.value ? `${PHONE_GAP_PX}px` : movieGridDensity.value.gap,
  })
  if (phoneLayout.value) style.gridTemplateColumns = `repeat(${PHONE_COLUMNS}, minmax(0, 1fr))`
  return style
})
const movieCardFrameStyle = computed(() => ({
  maxWidth: movieGridDensity.value.cardMaxWidth,
}))

function setScrollerRef(value: unknown) {
  if (value instanceof HTMLElement) {
    scrollEl.value = value
    return
  }

  if (
    value &&
    typeof value === "object" &&
    "$el" in value &&
    (value as { $el?: unknown }).$el instanceof HTMLElement
  ) {
    scrollEl.value = (value as { $el: HTMLElement }).$el
    return
  }

  scrollEl.value = null
}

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
      (containerWidth.value + movieGridDensity.value.gapPxEstimate) /
        (movieGridDensity.value.minTrackPx + movieGridDensity.value.gapPxEstimate),
    ),
  ),
)

/** 首块（或任意可见块）布局后从 getComputedStyle 读取，与 auto-fill 真实列数对齐 */
const measuredGridColumns = ref(0)

function parseGridColumnCount(el: HTMLElement): number {
  const raw = getComputedStyle(el).gridTemplateColumns
  if (!raw || raw === "none") return 0
  const trimmed = raw.trim()
  const repeatMatch = trimmed.match(/repeat\s*\(\s*(\d+)/i)
  if (repeatMatch) {
    return Math.max(1, parseInt(repeatMatch[1]!, 10))
  }
  const parts = trimmed.split(/\s+/).filter((p) => p.length > 0)
  return parts.length
}

function onChunkGridRef(el: unknown) {
  const node =
    el && typeof el === "object" && el !== null && "$el" in el
      ? (el as { $el: unknown }).$el
      : el
  if (!node || !(node instanceof HTMLElement)) return
  void nextTick(() => {
    const n = parseGridColumnCount(node)
    if (n > 0 && measuredGridColumns.value !== n) {
      measuredGridColumns.value = n
    }
  })
}

const effectiveColumnCount = computed(() => {
  if (phoneLayout.value) return PHONE_COLUMNS
  return measuredGridColumns.value || columnCountFallback.value
})

const chunkCapacity = computed(() => Math.max(1, effectiveColumnCount.value * ROWS_PER_CHUNK))

const estimatedChunkHeight = computed(() =>
  estimateVirtualMovieChunkHeight({
    containerWidth: containerWidth.value,
    columnCount: effectiveColumnCount.value,
    rowsPerChunk: ROWS_PER_CHUNK,
    gapPx: phoneLayout.value ? PHONE_GAP_PX : movieGridDensity.value.gapPxEstimate,
  }),
)

function buildChunkSizeKey(items: Movie[]): string {
  if (items.length === 0) {
    return ""
  }
  let key = ""
  for (let i = 0; i < items.length; i++) {
    const m = items[i]!
    key += `${m.id}:${m.isFavorite ? 1 : 0}:${m.tags.length}:${m.userTags.length}:`
  }
  return key
}

const movieChunks = computed<MovieChunk[]>(() => {
  const { movies } = props
  const total = movies.length
  if (total === 0) {
    return []
  }
  const size = chunkCapacity.value
  const chunks: MovieChunk[] = []
  for (let offset = 0; offset < total; offset += size) {
    const items = movies.slice(offset, offset + size)
    chunks.push({
      id: `chunk-${offset}-${size}`,
      items,
      sizeKey: buildChunkSizeKey(items),
    })
  }
  return chunks
})

const isMovieChunk = (value: unknown): value is MovieChunk =>
  typeof value === "object" &&
  value !== null &&
  "id" in value &&
  "items" in value &&
  "sizeKey" in value &&
  Array.isArray((value as MovieChunk).items)

const getChunk = (value: unknown): MovieChunk =>
  isMovieChunk(value)
    ? value
    : {
        id: "invalid-chunk",
        items: [],
        sizeKey: "",
      }

const preserveKey = computed(() => props.scrollPreserveKey?.trim() ?? "")
const { scrollTop, scrollToTop } = useLibraryScrollPreserve({
  scrollElRef: scrollEl,
  preserveKey,
})
const showScrollToTop = computed(() => scrollTop.value >= 560)
const focusChunkIndex = computed(() =>
  getVirtualMovieFocusChunkIndex({
    scrollTop: scrollTop.value,
    viewportHeight: containerHeight.value,
    chunkHeight: estimatedChunkHeight.value,
  }),
)

function posterLoadPolicyForChunk(index: number) {
  return resolveVirtualMoviePosterLoadPolicy(index, focusChunkIndex.value)
}
</script>

<template>
  <div
    v-if="props.movies.length || hasHeaderSlot || hasFooterSlot"
    ref="rootEl"
    class="relative h-full min-h-0"
  >
    <DynamicScroller
      v-if="props.movies.length"
      :ref="setScrollerRef"
      data-movie-scroll-region
      :items="movieChunks"
      key-field="id"
      :min-item-size="estimatedChunkHeight"
      :buffer="BUFFER_PX"
      :pool-size="BUFFER_CHUNKS * 2 + 7"
      :class="cn('h-full min-h-0 overflow-y-auto', props.scrollClass)"
    >
      <template #before>
        <div v-if="hasHeaderSlot" class="pb-5 lg:pb-6">
          <slot name="header" />
        </div>
      </template>

      <template #default="{ item, index, active }">
        <DynamicScrollerItem
          :item="item"
          :active="active"
          :data-index="index"
          :size-dependencies="[getChunk(item).sizeKey]"
          :min-size="estimatedChunkHeight"
        >
          <!-- 块间距必须留在被 DynamicScrollerItem 测量的 grid 内容里；外层 item-class padding 不参与高度测量，会让第 4/5 行跨块粘连。 -->
          <div
            class="grid w-full overflow-x-hidden max-sm:[--movie-card-padding:0.5rem]"
            :ref="(el) => onChunkGridRef(el)"
            :style="movieGridChunkStyle"
          >
            <div
              v-for="movie in getChunk(item).items"
              :key="movie.id"
              class="flex min-w-0 justify-center"
            >
              <div class="w-full min-w-0" :style="movieCardFrameStyle">
              <MovieCard
                :movie="movie"
                :show-card-actions="props.showCardActions"
                :max-tags="phoneLayout ? 2 : undefined"
                :batch-mode="props.batchMode"
                :batch-checked="batchSelectedSet.has(movie.id)"
                :poster-loading="posterLoadPolicyForChunk(index).loading"
                :poster-fetch-priority="posterLoadPolicyForChunk(index).fetchPriority"
                :show-favorite="false"
                @open-details="emit('openDetails', $event)"
                @open-player="emit('openPlayer', $event)"
                @toggle-favorite="emit('toggleFavorite', $event)"
                @context-menu="emit('contextMenu', { event: $event, movie })"
                @toggle-batch-select="emit('toggleBatchSelect', $event)"
              />
              </div>
            </div>
          </div>
        </DynamicScrollerItem>
      </template>
      <template #after>
        <div v-if="hasFooterSlot" class="pt-6 pb-4">
          <slot name="footer" />
        </div>
      </template>
    </DynamicScroller>

    <div
      v-else
      :ref="setScrollerRef"
      data-movie-scroll-region
      :class="cn('h-full min-h-0 overflow-y-auto', props.scrollClass)"
    >
      <div v-if="hasHeaderSlot" class="pb-5 lg:pb-6">
        <slot name="header" />
      </div>

      <MediaEmptyState :filtered="emptyFiltered" :title="emptyTitle" :description="emptyDescription" />
      <div v-if="hasFooterSlot" class="pt-6 pb-4">
        <slot name="footer" />
      </div>
    </div>

    <Button
      v-show="showScrollToTop"
      type="button"
      variant="outline"
      size="sm"
      class="absolute right-3 bottom-3 z-20 h-10 rounded-full border-border/70 bg-background/85 px-3 text-foreground shadow-lg shadow-black/10 backdrop-blur-sm transition-all duration-200 hover:border-primary/45 hover:bg-background focus-visible:ring-ring/70 motion-reduce:transition-none sm:right-4 sm:bottom-4"
      data-movie-back-to-top
      :title="t('library.backToTop')"
      :aria-label="t('library.backToTop')"
      @click="scrollToTop"
    >
      <ChevronUp class="size-4" />
      <span class="hidden sm:inline">{{ t("library.backToTop") }}</span>
      <span class="sr-only sm:hidden">{{ t("library.backToTop") }}</span>
    </Button>
  </div>

  <div
    v-else
    :ref="setScrollerRef"
    data-movie-scroll-region
    :class="cn('h-full min-h-0 overflow-y-auto', props.scrollClass)"
  >
    <MediaEmptyState :filtered="emptyFiltered" :title="emptyTitle" :description="emptyDescription" />
  </div>
</template>
