<script setup lang="ts">
import { computed } from "vue"
import { ListChecks } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import type { CuratedFrameGridItem } from "./CuratedFrameGrid.vue"

const props = defineProps<{
  items: readonly CuratedFrameGridItem[]
  selectedIds: readonly string[]
  max: number
  label: string
}>()
const emit = defineEmits<{ toggle: [selected: boolean] }>()

const selected = computed(() => {
  const target = new Set<string>()
  for (const item of props.items) {
    target.add(item.row.id)
    if (target.size >= props.max) break
  }
  return target.size > 0 && target.size === props.selectedIds.length && props.selectedIds.every(id => target.has(id))
})
</script>

<template>
  <Button
    type="button"
    size="icon"
    :variant="selected ? 'default' : 'outline'"
    class="size-11 lg:size-9"
    :disabled="!items.length"
    :aria-label="label"
    :title="label"
    :aria-pressed="selected"
    @click="emit('toggle', !selected)"
  >
    <ListChecks aria-hidden="true" />
  </Button>
</template>
