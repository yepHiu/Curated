<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useElementSize, useWindowSize } from "@vueuse/core"
import { useI18n } from "vue-i18n"
import { ChevronLeft, ChevronRight, Ellipsis } from "lucide-vue-next"
import { PaginationRoot, PaginationList, PaginationListItem, PaginationEllipsis, PaginationPrev, PaginationNext } from "reka-ui"
import { Button } from "@/components/ui/button"
import { previewBatchStarts, rememberPreview, takePreviewReturn } from "@/lib/book-preview"
import BookPreviewTile from "./BookPreviewTile.vue"
const props = defineProps<{ bookId: string; current?: number; pages: readonly { index: number; width?: number; height?: number; thumbUrl?: string; imageUrl?: string }[]; total: number; kind: "comics" | "photos" }>()
const emit = defineEmits<{ open: [index: number] }>()
const { t } = useI18n()
const container = ref<HTMLElement | null>(null)
const { width } = useElementSize(container)
const { width: viewport } = useWindowSize()
const height = computed(() => viewport.value >= 1280 ? 192 : viewport.value >= 640 ? 176 : 160)
const measured = ref(new Map<number, number>())
const key = computed(() => props.kind + '/' + props.bookId)
const anchor = ref(0)
const grid = ref<HTMLElement>()
let restore: number | undefined
watch(key, (id) => {
  measured.value.clear()
  restore = takePreviewReturn(id)
  anchor.value = restore ?? props.current ?? 0
}, { immediate: true })

const ratios = computed(() => props.pages.map(page => measured.value.get(page.index)
  ?? (page.width && page.height ? page.width / page.height : 2 / 3)))
const starts = computed(() => previewBatchStarts(width.value, height.value, ratios.value))
const currentBatch = computed(() => {
  const end = starts.value.findIndex(start => start > anchor.value)
  return end === -1 ? starts.value.length : end
})
const start = computed(() => starts.value[currentBatch.value - 1]!)
const pages = computed(() => props.pages.slice(start.value, starts.value[currentBatch.value]))

function selectBatch(batch: number) {
  anchor.value = starts.value[batch - 1] ?? 0
}

function open(index: number) {
  rememberPreview(key.value, index)
  emit('open', index)
}

// 等到容器完成实际测量再恢复焦点，避免先滚到占位批次。
watch([width, pages, grid], () => {
  if (restore == null || !width.value) return
  const tile = grid.value?.querySelector<HTMLElement>('[data-preview-index="' + restore + '"]')
  if (!tile) return
  restore = undefined
  tile.focus({ preventScroll: true })
  tile.scrollIntoView?.({ block: 'center' })
}, { flush: 'post' })
</script>
<template>
  <section data-book-page-preview class="glass-card flex min-w-0 flex-col gap-4 rounded-3xl border p-4 sm:p-6">
    <div ref="container" class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-lg font-semibold">{{ t(`${kind}.previewTitle`) }}</h2>
      <p class="text-xs tabular-nums text-muted-foreground" aria-live="polite">{{ t(kind === 'photos' ? 'photos.previewRange' : 'bookBrowser.previewRange', { start: pages.length ? pages[0]!.index + 1 : 0, end: pages.length ? pages[pages.length - 1]!.index + 1 : 0, total }) }}</p>
    </div>
    <div v-if="pages.length" ref="grid" data-book-preview-grid class="flex min-w-0 flex-wrap items-start gap-[12px]" :style="{ '--preview-height': height + 'px' }">
      <BookPreviewTile v-for="(page, i) in pages" :key="`${bookId}:${page.index}`" :src="page.thumbUrl || page.imageUrl"
        :label="t(`${kind}.previewPageAlt`, { page: page.index + 1 })" :page-number="page.index + 1" :retry-label="t('bookBrowser.retryImage')"
        :data-comic-page-preview="kind === 'comics' ? '' : undefined" :data-photo-page-preview="kind === 'photos' ? '' : undefined"
        :data-preview-index="page.index" :current="page.index === current" :ratio="ratios[start + i]"
        @measure="measured.set(page.index, $event)" @open="open(page.index)" />
    </div>
    <p v-else class="py-6 text-sm text-muted-foreground">{{ t(`${kind}.previewEmpty`) }}</p>
    <PaginationRoot
      v-if="pages.length"
      :page="currentBatch"
      :items-per-page="1"
      :total="starts.length"
      :sibling-count="width < 480 ? 0 : 1"
      show-edges
      :aria-label="t('bookBrowser.previewPagination')"
      class="flex flex-wrap items-center justify-center gap-2"
      @update:page="selectBatch"
    >
      <PaginationPrev as-child :aria-label="t('bookBrowser.previousBatch')">
        <Button data-preview-previous variant="outline" size="sm" class="min-h-11 sm:pointer-fine:min-h-8">
          <ChevronLeft data-icon="inline-start" aria-hidden="true" />{{ t('bookBrowser.previousBatch') }}
        </Button>
      </PaginationPrev>
      <PaginationList v-slot="{ items }" class="order-last flex w-full flex-wrap items-center justify-center gap-1 sm:order-none sm:w-auto">
        <template v-for="(item, index) in items" :key="item.type === 'page' ? item.value : `ellipsis-${index}`">
          <PaginationListItem v-if="item.type === 'page'" :value="item.value" as-child :aria-label="t('bookBrowser.batchNumber', { batch: item.value })">
            <Button :data-preview-batch="item.value" :variant="item.value === currentBatch ? 'default' : 'outline'"
              size="sm" class="min-h-11 min-w-11 px-1.5 tabular-nums sm:pointer-fine:min-h-8 sm:pointer-fine:min-w-8">
              {{ item.value }}
            </Button>
          </PaginationListItem>
          <PaginationEllipsis v-else class="flex size-6 shrink-0 items-center justify-center text-muted-foreground">
            <Ellipsis class="size-4" aria-hidden="true" />
            <span class="sr-only">{{ t('bookBrowser.moreBatches') }}</span>
          </PaginationEllipsis>
        </template>
      </PaginationList>
      <PaginationNext as-child :aria-label="t('bookBrowser.nextBatch')">
        <Button data-preview-next variant="outline" size="sm" class="min-h-11 sm:pointer-fine:min-h-8">
          {{ t('bookBrowser.nextBatch') }}<ChevronRight data-icon="inline-end" aria-hidden="true" />
        </Button>
      </PaginationNext>
    </PaginationRoot>
  </section>
</template>
