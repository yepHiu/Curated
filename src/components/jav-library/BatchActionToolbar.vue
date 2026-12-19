<script setup lang="ts">
import { Button } from "@/components/ui/button"

defineProps<{
  label: string
  selection: string
  clearLabel: string
  disabled: boolean
  error?: string
}>()

const emit = defineEmits<{ clearSelection: [] }>()
</script>

<template>
  <div
    role="toolbar"
    :aria-label="label"
    class="glass-panel pointer-events-auto flex w-fit max-w-full flex-wrap items-center justify-center gap-x-2 rounded-3xl p-1.5 text-sm"
  >
    <div class="flex max-w-full flex-wrap items-center justify-center gap-1 pl-3">
      <span role="status" class="font-medium whitespace-nowrap tabular-nums">{{ selection }}</span>
      <Button
        data-batch-clear
        variant="ghost"
        size="sm"
        class="min-h-11 text-muted-foreground lg:min-h-9"
        :disabled="disabled"
        @click="emit('clearSelection')"
      >
        {{ clearLabel }}
      </Button>
    </div>
    <div data-batch-actions class="flex min-w-0 flex-wrap items-center justify-center gap-1">
      <slot />
    </div>
    <p v-if="error" role="alert" class="basis-full px-3 py-1 text-center wrap-anywhere text-destructive">
      {{ error }}
    </p>
  </div>
</template>

<style scoped>
[data-batch-actions] :deep(button) {
  height: auto;
  min-height: 44px;
  white-space: normal;
  max-width: 100%;
  @media (width >= 64rem) { min-height: 2.25rem; }
}

/* Stack icons above their labels when the content column is narrow. */
@container (width < 40rem) {
  [data-batch-actions]:has(> :nth-child(4):last-child) {
    --action-columns: 2;
  }

  [data-batch-actions]:has(> :nth-child(3)) {
    width: 100%;
    align-items: stretch;
  }

  [data-batch-actions]:has(> :nth-child(3)) :deep(button) {
    flex: 0 0 calc((100% + 0.25rem) / var(--action-columns, 3) - 0.25rem);
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.25rem;
    font-size: 0.75rem;
    line-height: 1rem;
    text-wrap: balance;
  }
}
</style>
