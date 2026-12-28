<script setup lang="ts">
import type { ControlSectionId, CoverageSummaryRow } from "./types"

defineProps<{
  rows: readonly CoverageSummaryRow[]
  open: boolean
}>()

const emit = defineEmits<{
  jumpSection: [section: ControlSectionId]
}>()
</script>

<template>
  <div
    v-if="open"
    data-board-coverage-summary
    class="border-b border-border bg-surface/90 px-3 py-2 text-[11px]"
  >
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-for="row in rows"
        :key="row.section"
        type="button"
        class="flex items-center gap-1.5 rounded-lg border border-border bg-background/80 px-2 py-1 text-left transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        @click="emit('jumpSection', row.section)"
      >
        <span class="font-semibold text-foreground">{{ row.title }}</span>
        <span class="tabular-nums text-muted-foreground">
          {{ row.covered }}/{{ row.expected }}
        </span>
        <span
          v-if="row.missing > 0"
          class="rounded bg-destructive/15 px-1 text-destructive tabular-nums"
        >
          缺失 {{ row.missing }}
        </span>
        <span
          v-if="row.renderFailed > 0"
          class="rounded bg-amber-500/20 px-1 text-amber-800 dark:text-amber-200 tabular-nums"
        >
          失败 {{ row.renderFailed }}
        </span>
        <span
          v-if="row.pendingEnv > 0"
          class="rounded bg-info/15 px-1 text-info tabular-nums"
        >
          待实测 {{ row.pendingEnv }}
        </span>
        <span
          v-if="row.pendingInventory > 0"
          class="rounded bg-muted px-1 text-muted-foreground tabular-nums"
        >
          待盘点 {{ row.pendingInventory }}
        </span>
      </button>
    </div>
  </div>
</template>
