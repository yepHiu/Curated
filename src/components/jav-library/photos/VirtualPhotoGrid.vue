<script setup lang="ts">
import type { BookBatchToggle } from "@/composables/use-book-batch-selection"
import BookCardContextMenu from "@/components/jav-library/books/BookCardContextMenu.vue"
import { computed } from "vue"
import { DynamicScroller, DynamicScrollerItem } from "vue-virtual-scroller"
import { BOOK_VIRTUAL_BUFFER_CHUNKS, BOOK_VIRTUAL_BUFFER_PX, buildBookVirtualChunks, type BookVirtualChunk } from "@/lib/book-virtual-scroll"
import { useBookGrid } from "@/composables/use-book-grid"
import type { PhotoBook } from "@/domain/photo/types"
import PhotoCard from "@/components/jav-library/photos/PhotoCard.vue"

const props = defineProps<{
  scrollPreserveKey?: string
  photos: readonly PhotoBook[]
  canOrganize?: boolean
  batchMode?: boolean
  batchSelectedIds?: readonly string[]
}>()

const emit = defineEmits<{
  organize: [book: PhotoBook]
  openDetails: [photoId: string]
  openViewer: [photoId: string, pageIndex: number]
  toggleBatchSelect: [payload: BookBatchToggle]
}>()

const batchSelectedSet = computed(() => new Set(props.batchSelectedIds ?? []))

const {
  gridChunkStyle, cardFrameStyle, onChunkGridRef,
  chunkCapacity, estimatedChunkHeight, posterLoadPolicyForChunk,
} = useBookGrid(computed(() => props.scrollPreserveKey ?? ""))

/** 用 id / 收藏 / 标签数组成测量缓存键。 */
function photoChunkSizeKey(photo: PhotoBook): string {
  return `${photo.id}:${photo.isFavorite ? 1 : 0}:${photo.tags.length}`
}

const photoChunks = computed(() =>
  buildBookVirtualChunks(props.photos, chunkCapacity.value, photoChunkSizeKey),
)

/** 收窄 DynamicScroller 槽位类型，无效块渲染为空数组。 */
function isPhotoChunk(value: unknown): value is BookVirtualChunk<PhotoBook> {
  return (
    typeof value === "object" &&
    value !== null &&
    "id" in value &&
    "items" in value &&
    "sizeKey" in value &&
    Array.isArray((value as BookVirtualChunk<PhotoBook>).items)
  )
}

/** 取出当前块；槽位异常时返回空块以免模板崩溃。 */
function getChunk(value: unknown): BookVirtualChunk<PhotoBook> {
  return isPhotoChunk(value)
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
      v-if="props.photos.length"
      data-photo-grid-scroller
      :items="photoChunks"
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
            data-virtual-photo-grid
            class="grid w-full overflow-x-hidden"
            :ref="(el) => onChunkGridRef(el)"
            :style="gridChunkStyle"
          >
            <div
              v-for="photo in getChunk(item).items"
              :key="photo.id"
              data-photo-card-shell
              class="flex min-w-0 justify-center"
            >
              <div
                data-photo-card-frame
                class="w-full min-w-0"
                :style="cardFrameStyle"
              >
                <BookCardContextMenu kind="photo" :book-id="photo.id" :title="photo.title" :disabled="props.batchMode" :can-organize="props.canOrganize" @organize="emit('organize', photo)" @open-details="emit('openDetails', photo.id)">
                  <PhotoCard
                    :photo="photo"
                    :batch-mode="props.batchMode"
                    :batch-checked="batchSelectedSet.has(photo.id)"
                    :poster-loading="posterLoadPolicyForChunk(index).loading"
                    :poster-fetch-priority="posterLoadPolicyForChunk(index).fetchPriority"
                    @open-details="emit('openDetails', $event)"
                    @open-viewer="(photoId, pageIndex) => emit('openViewer', photoId, pageIndex)"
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
      data-photo-grid-scroller
      class="h-full min-h-0 page-scroll-inset overflow-y-auto"
    >
      <div
        data-virtual-photo-grid
        class="grid w-full overflow-x-hidden"
        :style="gridChunkStyle"
      />
    </div>
  </div>
</template>
