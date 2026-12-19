<script setup lang="ts">
defineProps<{ elapsed: string; duration: string }>()
</script>

<template>
  <div data-player-controls class="player-glass glass-media flex flex-col gap-1.5 rounded-3xl border border-white/15 px-3 py-2.5 text-white sm:px-4">
    <div class="flex items-center gap-2 text-xs font-medium tabular-nums sm:gap-3">
      <span class="min-w-[7ch] text-center">{{ elapsed }}</span>
      <slot name="timeline" />
      <span class="min-w-[7ch] text-center text-white/80">{{ duration }}</span>
    </div>
    <slot />
  </div>
</template>

<style scoped>
[data-player-controls] :deep([data-slot="slider-track"]) { background-color: var(--border-strong); }
[data-player-controls] :deep(button[data-variant="ghost"]:hover) {
  background-color: var(--border-strong);
  color: var(--foreground);
}
[data-player-controls] :deep(.player-actions button[aria-pressed="true"]),
[data-player-controls] :deep(.player-actions button[data-state="open"]) {
  background-color: var(--glass-selection);
  color: var(--glass-selected-ink);
}
</style>
