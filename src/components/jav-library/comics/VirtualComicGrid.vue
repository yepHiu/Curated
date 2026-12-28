<script setup lang="ts">
import type { BookBatchToggle } from "@/composables/use-book-batch-selection"
import BookCardContextMenu from "@/components/jav-library/books/BookCardContextMenu.vue"
import { computed } from "vue"
import { DynamicScroller, DynamicScrollerItem } from "vue-virtual-scroller"
import { BOOK_VIRTUAL_BUFFER_CHUNKS, BOOK_VIRTUAL_BUFFER_PX, buildBookVirtualChunks, type BookVirtualChunk } from "@/lib/book-virtual-scroll"
import { useBookGrid } from "@/composables/use-book-grid"
import type { ComicBook } from "@/domain/comic/types"
import ComicCard from "@/components/jav-library/comics/ComicCard.vue"

const props = withDefaults(
  defineProps<{
    scrollPreserveKey?: string
    comics: readonly ComicBook[]
    selectedComicId?: string
    canOrganize?: boolean
    batchMode?: boolean
    batchSelectedIds?: readonly string[]
  }>(),
  {
    batchMode: false,
    batchSelectedIds: () => [],
  },
)

const emit = defineEmits<{
  organize: [book: ComicBook]
  openDetails: [comicId: string]
  openReader: [comicId: string, pageIndex: number]
  toggleFavorite: [payload: { comicId: string; nextValue: boolean }]
  toggleBatchSelect: [payload: BookBatchToggle]
}>()

const batchSelectedSet = computed(() => new Set(props.batchSelectedIds ?? []))
const {
  gridChunkStyle, cardFrameStyle, onChunkGridRef,
  chunkCapacity, estimatedChunkHeight, posterLoadPolicyForChunk,
} = useBookGrid(computed(() => props.scrollPreserveKey ?? ""))

/** 用 id / 收藏 / 标签数组成测量缓存键，避免无关重渲染反复测高。 */
function comicChunkSizeKey(comic: ComicBook): string {
  return `${comic.id}:${comic.isFavorite ? 1 : 0}:${comic.tags.length}`
}

const comicChunks = computed(() =>
  buildBookVirtualChunks(props.comics, chunkCapacity.value, comicChunkSizeKey),
)

/** 收窄 DynamicScroller 槽位类型，无效块渲染为空数组。 */
function isComicChunk(value: unknown): value is BookVirtualChunk<ComicBook> {
  return (
    typeof value === "object" &&
    value !== null &&
    "id" in value &&
    "items" in value &&
    "sizeKey" in value &&
    Array.isArray((value as BookVirtualChunk<ComicBook>).items)
  )
}

/** 取出当前块；槽位异常时返回空块以免模板崩溃。 */
function getChunk(value: unknown): BookVirtualChunk<ComicBook> {
  return isComicChunk(value)
    ? value
    : {
        id: "invalid-chunk",
        items: [],
        sizeKey: "",
      }
}

</script>

<template>
  <div
    ref="rootEl"
    class="relative h-full min-h-0"
  >
    <DynamicScroller
      v-if="props.comics.length"
      data-comic-grid-scroller
      :items="comicChunks"
      key-field="id"
      :min-item-size="estimatedChunkHeight"
      :buffer="BOOK_VIRTUAL_BUFFER_PX"
      :pool-size="BOOK_VIRTUAL_BUFFER_CHUNKS * 2 + 7"
      class="h-full min-h-0 page-scroll-inset overflow-y-auto"
      ref="scroller"
    >
      <template #default="{ item, index, active }">
        <DynamicScrollerItem
          :item="item"
          :active="active"
          :data-index="index"
          :size-dependencies="[getChunk(item).sizeKey]"
          :min-size="estimatedChunkHeight"
        >
          <div
            data-virtual-comic-grid
            class="grid w-full overflow-x-hidden"
            :ref="(el) => onChunkGridRef(el)"
            :style="gridChunkStyle"
          >
            <div
              v-for="comic in getChunk(item).items"
              :key="comic.id"
              data-comic-card-shell
              class="flex min-w-0 justify-center"
            >
              <div
                data-comic-card-frame
                class="w-full min-w-0"
                :style="cardFrameStyle"
              >
                <BookCardContextMenu kind="comic" :book-id="comic.id" :title="comic.title" :disabled="props.batchMode" :can-organize="props.canOrganize" @organize="emit('organize', comic)" @open-details="emit('openDetails', comic.id)">
                  <ComicCard
                    :comic="comic"
                    :selected="comic.id === props.selectedComicId"
                    :batch-mode="props.batchMode"
                    :batch-checked="batchSelectedSet.has(comic.id)"
                    :poster-loading="posterLoadPolicyForChunk(index).loading"
                    :poster-fetch-priority="posterLoadPolicyForChunk(index).fetchPriority"
                    @open-details="emit('openDetails', $event)"
                    @open-reader="(comicId, pageIndex) => emit('openReader', comicId, pageIndex)"
                    @toggle-favorite="emit('toggleFavorite', $event)"
                    @toggle-batch-select="emit('toggleBatchSelect', $event)"
                  />
                </BookCardContextMenu>
              </div>
            </div>
          </div>
        </DynamicScrollerItem>
      </template>
    </DynamicScroller>

    <div
      v-else
      data-comic-grid-scroller
      class="h-full min-h-0 page-scroll-inset overflow-y-auto"
    >
      <div
        data-virtual-comic-grid
        class="grid w-full overflow-x-hidden"
        :style="gridChunkStyle"
      />
    </div>
  </div>
</template>
