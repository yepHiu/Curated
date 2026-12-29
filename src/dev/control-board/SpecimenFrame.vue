<script setup lang="ts">
import { inject, onBeforeUnmount, onMounted, ref, watch } from "vue"
import { previewQueueKey, type PreviewTicket } from "./preview-queue"
import type { ControlSpecimen } from "./types"

const props = defineProps<{
  specimen: ControlSpecimen
  selected: boolean
  highlighted: boolean
  failed: boolean
}>()
const isIcon = props.specimen.id.startsWith("icon.")
const isSwatch = props.specimen.id.startsWith("token.color.") && props.specimen.title.startsWith("--")
const centered = isIcon || isSwatch || props.specimen.section === "primitives"
const emit = defineEmits<{ select: [specimen: ControlSpecimen]; mountedPreview: [] }>()
const queue = inject(previewQueueKey)
const frame = ref<HTMLElement>()
const mounted = ref(!queue || props.specimen.isOverlay || !props.specimen.stageMinHeight)
if (queue && !mounted.value) {
  let ticket: PreviewTicket | undefined
  onMounted(() => {
    ticket = queue.enqueue({
      element: frame.value!, iframe: false,
      start() {
        mounted.value = true
        emit("mountedPreview")
      },
    })
    if (props.selected || props.highlighted) ticket.prioritize()
  })
  watch(() => props.selected || props.highlighted, priority => { if (priority) ticket?.prioritize() })
  onBeforeUnmount(() => ticket?.finish())
}
</script>

<template>
  <article
    ref="frame"
    :data-specimen-frame="specimen.id"
    :data-selected="selected ? 'true' : undefined"
    :data-highlighted="highlighted || undefined"
    class="group relative flex w-max gap-1 p-2"
    :class="isIcon ? 'flex-col-reverse' : 'flex-col'"
  >
    <button
      type="button"
      :class="{
        'asset-label': isIcon || isSwatch,
        'justify-center text-center': centered,
        'text-left': !centered,
        'px-4': !centered && !specimen.isOverlay,
        'text-muted-foreground': !selected && !highlighted,
        'asset-target': (isIcon || isSwatch) && !failed,
        'text-primary': selected || highlighted,
      }"
      :title="specimen.subtitle + ' · ' + specimen.id"
      class="flex cursor-pointer items-center gap-2 text-[13px] font-medium group-hover:text-primary focus-visible:ring-2 focus-visible:ring-ring"
      @click="emit('select', specimen)"
    >
      {{ specimen.title }}
      <span v-if="failed" class="text-xs text-destructive">加载失败</span>
      <span v-else-if="specimen.verificationStatus === 'pending-env'" class="text-xs text-muted-foreground">待实测</span>
    </button>
    <slot v-if="mounted" />
    <div
      v-else
      data-preview-pending
      aria-busy="true"
      :style="{ width: specimen.stageMinWidth + 'px', height: specimen.stageMinHeight + 'px' }"
    />
  </article>
</template>

<style scoped>
/* A selection never changes the specimen's geometry, colors or hit area. */
article:is([data-selected], [data-highlighted]) :deep([data-board-content]) {
  outline: 1.5px solid var(--primary);
  outline-offset: 6px;
}
.asset-target::after {
  content: "";
  position: absolute;
  inset: 0;
  z-index: 1;
}
.asset-label {
  align-self: center;
  width: 140px;
  min-height: 32px;
  font: 12px/16px var(--font-mono);
  text-wrap: pretty;
  overflow-wrap: anywhere;
}
</style>
