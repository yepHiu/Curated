<script setup lang="ts">
import type { BookBatchToggle } from "@/composables/use-book-batch-selection"
import { useI18n } from "vue-i18n"
import type { PhotoBook } from "@/domain/photo/types"
import type { TagCountEntry } from "@/lib/library-stats"
import type { BookLibrarySortValue } from "@/lib/book-library-query"
import BookLibraryToolbar from "@/components/jav-library/books/BookLibraryToolbar.vue"
import { Skeleton } from "@/components/ui/skeleton"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import VirtualPhotoGrid from "@/components/jav-library/photos/VirtualPhotoGrid.vue"

const props = withDefaults(
  defineProps<{
    scrollPreserveKey?: string
    photos: readonly PhotoBook[]
    activeSort: BookLibrarySortValue
    searchQuery?: string
    tag?: string
    tagOptions?: readonly TagCountEntry[]
    hasConstraints?: boolean
    loading?: boolean
    loadError?: string
    canOrganize?: boolean
    batchMode?: boolean
    batchSelectedIds?: readonly string[]
  }>(),
  {
    searchQuery: "",
    tag: "",
    hasConstraints: false,
    loadError: "",
    loading: false,
    batchMode: false,
    batchSelectedIds: () => [],
  },
)

const emit = defineEmits<{
  organize: [book: PhotoBook]
  retry: []
  updateSearch: [value: string]
  updateTag: [value: string]
  clearFilters: []
  "update:sort": [value: BookLibrarySortValue]
  openDetails: [photoId: string]
  openViewer: [photoId: string, pageIndex: number]
  enterBatchMode: []
  exitBatchMode: []
  selectAllVisibleInBatch: []
  toggleBatchSelect: [payload: BookBatchToggle]
}>()

const { t } = useI18n()

/** 把网格的查看入口转发给写真库页。 */
function openViewer(photoId: string, pageIndex: number) {
  emit("openViewer", photoId, pageIndex)
}
</script>

<template>
  <div class="@container flex h-full min-h-0 min-w-0 w-full flex-1 flex-col gap-3">
    <BookLibraryToolbar
      kind="photos"
      :count="props.photos.length"
      :sort="activeSort"
      :search-query="searchQuery"
      :tag="tag"
      :tag-options="tagOptions"
      :batch-mode="props.batchMode"
      @sort="emit('update:sort', $event)"
      @clear-search="emit('updateSearch', '')"
      @update-tag="emit('updateTag', $event)"
      @enter-batch-mode="emit('enterBatchMode')"
      @select-visible="emit('selectAllVisibleInBatch')"
      @exit-batch-mode="emit('exitBatchMode')"
    />

    <Alert v-if="props.loadError" data-photo-load-error variant="destructive"><AlertDescription>{{ props.loadError }}<Button variant="outline" class="mt-3 min-h-11 w-fit rounded-full sm:min-h-8" @click="emit('retry')">{{ t('common.retry') }}</Button></AlertDescription></Alert>
    <div v-if="props.loading && !props.loadError && !props.photos.length" data-book-library-loading class="grid w-full overflow-x-hidden @max-[504px]:[--movie-grid-min-track:160px] @max-[504px]:[--movie-grid-gap:12px]" :style="{ gridTemplateColumns: 'repeat(auto-fill, minmax(min(100%, var(--movie-grid-min-track)), 1fr))', columnGap: 'var(--movie-grid-gap)', rowGap: 'var(--movie-grid-gap)' }" role="status" :aria-label="t('photos.detailLoading')"><Skeleton v-for="index in 8" :key="index" class="aspect-[358/537] rounded-[1.2rem]" /></div>

    <div
      v-else-if="props.photos.length"
      data-photo-grid-scroll
      data-page-results
      class="min-h-0 flex-1"
    >
      <VirtualPhotoGrid
        :scroll-preserve-key="scrollPreserveKey"
        :photos="props.photos"
        :can-organize="props.canOrganize"
        @organize="emit('organize', $event)"
        :batch-mode="props.batchMode"
        :batch-selected-ids="props.batchSelectedIds"
        @open-details="emit('openDetails', $event)"
        @open-viewer="openViewer"
        @toggle-batch-select="emit('toggleBatchSelect', $event)"
      />
    </div>

    <MediaEmptyState v-else-if="!props.loadError" :filtered="hasConstraints" :description="t('photos.emptyDesc')">
      <template v-if="hasConstraints" #default>
        <Button variant="outline" class="min-h-11 rounded-full sm:min-h-8" @click="emit('clearFilters')">{{ t('bookBrowser.clearFilters') }}</Button>
      </template>
    </MediaEmptyState>
  </div>
</template>
