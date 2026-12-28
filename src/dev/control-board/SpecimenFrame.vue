<script setup lang="ts">
import type { ControlSpecimen } from "./types"

defineProps<{
  specimen: ControlSpecimen
  selected: boolean
  highlighted: boolean
  failed: boolean
}>()
const emit = defineEmits<{ select: [specimen: ControlSpecimen] }>()
</script>

<template>
  <article
    :data-specimen-frame="specimen.id"
    :data-selected="selected ? 'true' : undefined"
    class="group flex w-max flex-col gap-2 rounded-2xl p-2 transition-shadow hover:ring-1 hover:ring-border-strong"
    :class="{ 'ring-2 ring-primary bg-primary/5': selected || highlighted }"
  >
    <button
      type="button"
      :class="{ 'asset-label': specimen.id.startsWith('icon.') || specimen.id.startsWith('token.color.') && specimen.title.startsWith('--') }"
      :title="specimen.subtitle + ' · ' + specimen.id"
      class="flex items-center gap-2 rounded-md text-left text-sm font-medium text-foreground group-hover:text-primary focus-visible:ring-2 focus-visible:ring-ring"
      @click="emit('select', specimen)"
    >
      {{ specimen.title }}
      <span v-if="failed" class="text-xs text-destructive">加载失败</span>
      <span v-else-if="specimen.verificationStatus === 'pending-env'" class="text-xs text-muted-foreground">待实测</span>
    </button>
    <slot />
  </article>
</template>

<style scoped>
.asset-label {
  width: 140px;
  min-height: 32px;
  font: 12px/16px var(--font-mono);
  overflow-wrap: anywhere;
}
</style>
