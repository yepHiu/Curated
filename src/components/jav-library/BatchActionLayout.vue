<script setup lang="ts">
import { useElementSize } from "@vueuse/core"
import { useTemplateRef } from "vue"

// Leave the development-only debug button accessible below the actions.
const isDev = import.meta.env.DEV
const dock = useTemplateRef<HTMLElement>("dock")
const { height } = useElementSize(dock, { width: 0, height: 0 }, { box: "border-box" })
</script>

<template>
  <div
    class="relative flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
    :data-batch-active="$slots.toolbar ? '' : undefined"
    :style="$slots.toolbar ? { '--batch-inset': `${height}px` } : undefined"
  >
    <slot />
    <div
      v-if="$slots.toolbar"
      ref="dock"
      class="pointer-events-none absolute inset-x-0 bottom-0 z-20 flex justify-center px-3 pt-3 [container-type:inline-size]"
      :class="isDev ? 'pb-11 lg:pb-9' : 'pb-[max(1rem,env(safe-area-inset-bottom))] lg:pb-[max(0.5rem,env(safe-area-inset-bottom))]'"
    >
      <slot name="toolbar" />
    </div>
  </div>
</template>

<style scoped>
/* Keep the last row and keyboard focus clear of wrapped actions and error messages. */
[data-batch-active] :deep(:is(.page-scroll, .page-scroll-inset)) {
  padding-bottom: var(--batch-inset);
  scroll-padding-bottom: var(--batch-inset);
}
</style>
