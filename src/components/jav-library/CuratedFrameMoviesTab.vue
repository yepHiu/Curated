<script setup lang="ts">
import type { CuratedFrameSelectionToggle } from "@/lib/curated-frames/selection"
import CuratedFrameGroupToggle from "./CuratedFrameGroupToggle.vue"
import CuratedFrameGrid, {
  type CuratedFrameGridItem,
} from "@/components/jav-library/CuratedFrameGrid.vue"

export type CuratedFrameMovieGroup = {
  movieKey: string
  heading: string
  sub: string
  items: readonly CuratedFrameGridItem[]
}

withDefaults(defineProps<{
  movieGroups: readonly CuratedFrameMovieGroup[]
  batchMode: boolean
  selectedIds: readonly string[]
  nearDuplicateIds: readonly string[]
  selectGroupAriaLabel: string
  batchExportMax?: number
}>(), {
  batchExportMax: 20,
})

const emit = defineEmits<{
  groupSelectionChange: [
    movieKey: string,
    items: readonly CuratedFrameGridItem[],
    checked: boolean,
  ]
  toggleSelection: [payload: CuratedFrameSelectionToggle]
  open: [item: CuratedFrameGridItem, sectionActor?: string]
  contextmenu: [event: MouseEvent, item: CuratedFrameGridItem, sectionActor?: string]
}>()

function forwardOpen(item: CuratedFrameGridItem, sectionActor?: string) {
  emit("open", item, sectionActor)
}

function forwardContextMenu(
  event: MouseEvent,
  item: CuratedFrameGridItem,
  sectionActor?: string,
) {
  emit("contextmenu", event, item, sectionActor)
}
</script>

<template>
  <div class="flex flex-col gap-8">
    <section v-for="group in movieGroups" :key="group.movieKey">
      <div class="mb-3 flex items-center gap-2.5">
        <div class="min-w-0">
          <h2 class="text-lg font-semibold leading-snug">{{ group.heading }}</h2>
          <p v-if="group.sub" class="mt-0.5 line-clamp-2 text-sm text-muted-foreground">
            {{ group.sub }}
          </p>
        </div>
        <div class="size-11 shrink-0 lg:size-9">
          <CuratedFrameGroupToggle
            v-if="batchMode"
            :items="group.items"
            :selected-ids="selectedIds"
            :max="batchExportMax"
            :label="selectGroupAriaLabel"
            @toggle="emit('groupSelectionChange', group.movieKey, group.items, $event)"
          />
        </div>
      </div>
      <CuratedFrameGrid show-card-actions
        :items="group.items"
        :batch-mode="batchMode"
        :selected-ids="selectedIds"
        :near-duplicate-ids="nearDuplicateIds"
        @toggle-selection="emit('toggleSelection', $event)"
        @contextmenu="forwardContextMenu"
        @open="forwardOpen"
      />
    </section>
  </div>
</template>
