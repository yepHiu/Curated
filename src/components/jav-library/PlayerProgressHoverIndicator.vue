<script setup lang="ts">
defineProps<{ ratio: number | null }>()
</script>

<template>
  <div
    v-if="ratio != null"
    data-slot="player-progress-hover-indicator"
    class="pointer-events-none absolute top-1/2 z-[13] h-0 -translate-x-1/2"
    :style="{ left: `${ratio * 100}%` }"
    aria-hidden="true"
  >
    <span
      class="absolute bottom-[4px] left-1/2 -translate-x-1/2 border-x-[5px] border-t-[6px] border-x-transparent border-t-primary"
    />
    <span
      class="absolute top-[4px] left-1/2 -translate-x-1/2 border-x-[5px] border-b-[6px] border-x-transparent border-b-primary"
    />
  </div>
</template>
