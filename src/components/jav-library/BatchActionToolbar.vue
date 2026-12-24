<script setup lang="ts">
import { ref } from "vue"
import { Ellipsis } from "lucide-vue-next"
import { useMobileHeaderOverflow } from "@/composables/use-mobile-header-overflow"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Button } from "@/components/ui/button"

defineProps<{
  label: string
  selection: string
  clearLabel: string
  disabled: boolean
  error?: string
  compactActions?: boolean
}>()

const { isMobileHeader } = useMobileHeaderOverflow()
const open = ref(false)

/** 只有实际触发操作才收起抽屉，保留禁用按钮和空白区域的点击。 */
function closeAfterAction(event: MouseEvent) {
  if (event.target instanceof Element && event.target.closest("button:enabled")) open.value = false
}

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
    <Popover v-if="compactActions && isMobileHeader" v-model:open="open" modal>
      <PopoverTrigger as-child>
        <Button data-batch-more variant="ghost" size="icon" class="size-11 rounded-full" :disabled="disabled" :aria-label="label">
          <Ellipsis aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent data-mobile-sheet :aria-label="label" @close-auto-focus.prevent>
        <p class="px-3 py-2 text-sm font-medium text-muted-foreground">{{ selection }}</p>
        <div data-batch-sheet class="flex flex-col gap-1" @click="closeAfterAction">
          <slot />
        </div>
      </PopoverContent>
    </Popover>
    <div v-else data-batch-actions class="flex min-w-0 flex-wrap items-center justify-center gap-1">
      <slot />
    </div>
    <p v-if="error" role="alert" class="basis-full px-3 py-1 text-center wrap-anywhere text-destructive">
      {{ error }}
    </p>
  </div>
</template>

<style scoped>
[data-batch-sheet] :deep(button) {
  height: auto;
  justify-content: flex-start;
  white-space: normal;
}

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
