<script setup lang="ts">
import type { CuratedFrameSelectionToggle } from "@/lib/curated-frames/selection"
import CuratedFrameGrid, {
  type CuratedFrameGridItem,
} from "@/components/jav-library/CuratedFrameGrid.vue"

defineProps<{
  items: readonly CuratedFrameGridItem[]
  batchMode: boolean
  selectedIds: readonly string[]
  nearDuplicateIds: readonly string[]
}>()

const emit = defineEmits<{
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
  <CuratedFrameGrid show-card-actions
    :items="items"
    :batch-mode="batchMode"
    :selected-ids="selectedIds"
    :near-duplicate-ids="nearDuplicateIds"
    @toggle-selection="emit('toggleSelection', $event)"
    @contextmenu="forwardContextMenu"
    @open="forwardOpen"
  />
</template>
