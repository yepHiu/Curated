<script setup lang="ts">
import type { CuratedFrameSelectionToggle } from "@/lib/curated-frames/selection"
import CuratedFrameGroupToggle from "./CuratedFrameGroupToggle.vue"
import CuratedFrameGrid, {
  type CuratedFrameGridItem,
} from "@/components/jav-library/CuratedFrameGrid.vue"

export type CuratedFrameActorGroup = readonly [
  actor: string,
  items: readonly CuratedFrameGridItem[],
]

withDefaults(defineProps<{
  actorGroups: readonly CuratedFrameActorGroup[]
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
    actor: string,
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
    <section v-for="[actor, items] in actorGroups" :key="actor">
      <div class="mb-3 flex items-center gap-2.5">
        <h2 class="min-w-0 text-lg font-semibold leading-snug">{{ actor }}</h2>
        <div class="size-11 shrink-0 lg:size-9">
          <CuratedFrameGroupToggle
            v-if="batchMode"
            :items="items"
            :selected-ids="selectedIds"
            :max="batchExportMax"
            :label="selectGroupAriaLabel"
            @toggle="emit('groupSelectionChange', actor, items, $event)"
          />
        </div>
      </div>
      <CuratedFrameGrid show-card-actions
        :items="items"
        :batch-mode="batchMode"
        :selected-ids="selectedIds"
        :near-duplicate-ids="nearDuplicateIds"
        :section-actor="actor"
        @toggle-selection="emit('toggleSelection', $event)"
        @contextmenu="forwardContextMenu"
        @open="forwardOpen"
      />
    </section>
  </div>
</template>
