<script setup lang="ts">
import { computed } from "vue"
import { BOARD_SPECIMENS } from "./registry"
import type { ControlSectionId, CoverageEntry, CoverageSummaryRow, ControlSpecimen } from "./types"

const props = defineProps<{
  manifest: readonly CoverageEntry[]
  failed: ReadonlySet<string>
  rows: readonly CoverageSummaryRow[]
}>()

const emit = defineEmits<{
  locate: [item: ControlSpecimen]
  jumpSection: [section: ControlSectionId]
}>()

const specimens = new Map(BOARD_SPECIMENS.map(item => [item.id, item]))
const issues = computed(() => props.manifest.flatMap(entry => {
  if (entry.classification === "deduped" || entry.classification === "excluded") return []
  const item = specimens.get(entry.name)
  const reason = entry.classification === "pending" ? "待盘点" : !item ? "缺失"
    : props.failed.has(item.id) ? "加载失败" : item.verificationStatus === "pending-env" ? "待实测" : ""
  return reason ? [{ entry, item, reason }] : []
}).sort((a, b) => Number(Boolean(b.item)) - Number(Boolean(a.item))))
</script>

<template>
  <div
    data-board-coverage-summary
    class="max-h-[32vh] overflow-y-auto border-b border-border bg-surface/90 px-3 py-2 text-xs"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-muted-foreground">当前页</span>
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
        <span v-if="row.loading" class="text-muted-foreground tabular-nums">加载中 {{ row.loading }}</span>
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
          待盘点 {{ row.pendingInventory }} 个文件
        </span>
      </button>
    </div>
    <details v-if="issues.length" class="mt-2">
      <summary class="cursor-pointer text-muted-foreground">查看 {{ issues.length }} 项待处理记录 · 样例按标识计，待盘点按文件计</summary>
      <ul class="mt-2 space-y-1 text-xs">
        <li v-for="issue in issues" :key="issue.entry.path + issue.entry.name" class="break-all">
          {{ issue.reason }} ·
          <button v-if="issue.item" class="text-primary underline" @click="emit('locate', issue.item)">{{ issue.item.title }}</button>
          <span v-else-if="issue.reason === '缺失'">{{ issue.entry.name }}</span>
          {{ issue.entry.path }}
        </li>
      </ul>
    </details>
  </div>
</template>
