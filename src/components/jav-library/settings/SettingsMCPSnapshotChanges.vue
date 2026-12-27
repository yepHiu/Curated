<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import {
  Bookmark, BookOpen, ChevronLeft, ChevronRight, Clapperboard, Film, Image, MessageSquare,
  NotebookPen, PanelsTopLeft, Search, Tags, Undo2, UserRound, type LucideIcon,
} from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import type { MCPSnapshotBatchDetail, MCPSnapshotEntry } from "@/services/contracts/mcp-service"
import { useSnapshotChanges } from "./mcp-snapshot-changes"

const props = defineProps<{ detail: MCPSnapshotBatchDetail; canManage: boolean; busy: boolean }>()
const emit = defineEmits<{ back: []; revert: [entry: MCPSnapshotEntry]; navigate: [] }>()
const { t } = useI18n()
const { describe } = useSnapshotChanges()
const prefix = "aiSettings.mcp.snapshots."
const pageSize = 6
const typeIcons = new Map<string, LucideIcon>([
  ["saved_view", PanelsTopLeft], ["topic", Tags], ["movie_user_prefs", Film], ["actor_profile_data", UserRound],
  ["comic_book", BookOpen], ["photo_book", Image], ["curated_frame", Clapperboard], ["wishlist_item", Bookmark],
  ["recommendation_feedback", MessageSquare],
])
const query = ref("")
const type = ref("all")
const page = ref(0)
const unfilteredPage = ref(0)
const selectedId = ref<number | null>(null)
const list = ref<HTMLElement>()
const backButton = ref<HTMLButtonElement>()
let scrollTop = 0

/** 批次或语言变化时重建索引，输入搜索词时复用。 */
const items = computed(() => (props.detail.entries ?? []).map(describe))
/** 按本批次首次出现的顺序汇总类型，计数不随筛选变化。 */
const types = computed(() => {
  const counts = new Map<string, { label: string; count: number }>()
  for (const item of items.value) {
    const key = item.entry.entityType
    const group = counts.get(key)
    if (group) group.count++
    else counts.set(key, { label: item.type, count: 1 })
  }
  return counts
})
/** 汇总行保留完整批次的数量，避免把筛选结果当成操作范围。 */
const breakdown = computed(() => {
  const labels: string[] = []
  for (const group of types.value.values()) labels.push(group.label + " " + group.count)
  return labels.join(" · ")
})
/** 全批匹配后再分页，保留原始操作顺序。 */
const matches = computed(() => {
  const text = query.value.trim().toLowerCase()
  return items.value.filter((item) => {
    // 精确匹配类型，关键词同时覆盖名称、摘要和字段值。
    return (type.value === "all" || type.value === item.entry.entityType) && item.search.includes(text)
  })
})
/** 按条目 ID 定位，刷新状态后仍查看同一条修改。 */
const index = computed(() => {
  if (selectedId.value === null) return -1
  return matches.value.findIndex(item => {
    // 对象名称可能重复，不能用名称作为选中条件。
    return item.entry.id === selectedId.value
  })
})
/** 未选中时展示摘要列表。 */
const selected = computed(() => matches.value[index.value])
/** 当前页起始位置。 */
const start = computed(() => page.value * pageSize)
/** 只挂载当前页的摘要。 */
const visible = computed(() => matches.value.slice(start.value, start.value + pageSize))

watch([query, type], () => {
  // 清空最后一个条件时回到搜索前浏览的页码。
  page.value = query.value.trim() || type.value !== "all" ? 0 : unfilteredPage.value
  if (list.value) list.value.scrollTop = 0
})

watch(matches, (results) => {
  // 刷新或回滚后修正已失效的选择与页码。
  if (index.value >= 0) page.value = Math.floor(index.value / pageSize)
  else {
    selectedId.value = null
    page.value = Math.min(page.value, Math.max(0, Math.ceil(results.length / pageSize) - 1))
  }
})

/** 切换详情时只显示一条，跨页浏览后返回对应摘要页。 */
async function showEntry(position: number) {
  const item = matches.value[position]
  if (!item) return
  if (!selected.value) scrollTop = list.value?.scrollTop ?? 0
  const nextPage = Math.floor(position / pageSize)
  if (page.value !== nextPage) scrollTop = 0
  page.value = nextPage
  selectedId.value = item.entry.id
  emit("navigate")
  await nextTick()
  if (list.value) list.value.scrollTop = 0
  backButton.value?.focus({ preventScroll: true })
}

/** 在当前结果中切换详情或翻页，清空搜索时恢复原列表位置。 */
function step(direction: number) {
  if (selected.value) void showEntry(index.value + direction)
  else {
    page.value += direction
    if (list.value) list.value.scrollTop = 0
  }
  if (!query.value.trim() && type.value === "all") unfilteredPage.value = page.value
}

/** 从详情返回原摘要行，或从摘要返回外层批次页。 */
async function back() {
  if (!selected.value) return emit("back")
  const id = selected.value.entry.id
  selectedId.value = null
  emit("navigate")
  await nextTick()
  if (!list.value) return
  list.value.scrollTop = scrollTop
  const row = list.value.querySelector<HTMLButtonElement>('[data-ai-mcp-snapshot-entry="' + id + '"]')
  row?.focus({ preventScroll: true })
  row?.scrollIntoView?.({ block: "nearest" })
}
</script>

<template>
  <div class="flex min-h-0 flex-col gap-2 sm:gap-3">
    <button ref="backButton" type="button" class="flex min-h-9 w-fit items-center gap-1 rounded-full text-sm text-muted-foreground hover:text-foreground max-sm:min-h-11" data-ai-mcp-back :disabled="busy" @click="back">
      <ChevronLeft class="size-4" aria-hidden="true" />
      {{ selected ? t(prefix + 'backSummary') : t(prefix + 'backBatches') }}
    </button>
    <div ref="list" class="min-h-0 overflow-y-auto overscroll-contain">
      <div class="mb-2 space-y-1 sm:mb-3">
        <h3 class="font-semibold wrap-anywhere">{{ detail.batch.title }}</h3>
        <p class="text-xs text-muted-foreground">
          <template v-if="selected">{{ t(prefix + 'sequence', { seq: selected.entry.seq }) }} · {{ selected.type }}</template>
          <template v-else>
            {{ t(prefix + 'counts', { total: items.length, reverted: detail.batch.revertedCount }) }}
            <span v-if="breakdown" class="mt-1 block wrap-anywhere">{{ breakdown }}</span>
          </template>
        </p>
      </div>
      <div v-if="selected" :key="selected.entry.id" data-ai-mcp-change-detail>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h4 class="text-sm font-medium wrap-anywhere">{{ selected.title }}</h4>
          <Badge v-if="selected.entry.status === 'reverted'" variant="secondary">{{ t(prefix + 'statusReverted') }}</Badge>
          <Button v-else-if="canManage" variant="outline" size="sm" class="max-sm:min-h-11" :disabled="busy" :data-ai-mcp-revert-entry="selected.entry.id" @click="emit('revert', selected.entry)">
            <Undo2 aria-hidden="true" />{{ t(prefix + 'revertEntry') }}
          </Button>
        </div>
        <p v-if="selected.entry.summary && selected.entry.summary !== selected.title" class="mt-1 text-xs wrap-anywhere text-muted-foreground">{{ selected.entry.summary }}</p>
        <div v-for="row in selected.rows" :key="row.key" class="mt-3 space-y-2 border-t pt-3 text-sm wrap-anywhere">
          <p class="font-medium">{{ row.label }}</p>
          <div class="grid gap-2 sm:grid-cols-2">
            <div class="min-w-0 rounded-xl bg-muted/50 p-3">
              <p class="mb-1 text-xs text-muted-foreground">{{ t(prefix + 'before') }}</p>
              <p class="whitespace-pre-wrap text-destructive">{{ row.before }}</p>
            </div>
            <div class="min-w-0 rounded-xl bg-muted/50 p-3">
              <p class="mb-1 text-xs text-muted-foreground">{{ t(prefix + 'after') }}</p>
              <p class="whitespace-pre-wrap text-emerald-700 dark:text-emerald-400">{{ row.after }}</p>
            </div>
          </div>
        </div>
      </div>
      <p v-else-if="!items.length" class="text-sm text-muted-foreground">{{ t(prefix + 'noEntries') }}</p>
      <template v-else>
        <div class="mb-2 flex flex-wrap items-center gap-2">
          <div class="relative min-w-0 flex-1 basis-44">
            <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
            <Input v-model="query" type="search" class="pl-9 max-sm:min-h-11" :placeholder="t(prefix + 'search')" :aria-label="t(prefix + 'search')" data-ai-mcp-change-search />
          </div>
          <Select v-model="type">
            <SelectTrigger class="max-w-full max-sm:min-h-11" :aria-label="t(prefix + 'allTypes')" data-ai-mcp-change-type><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{{ t(prefix + 'allTypes') }}</SelectItem>
              <SelectItem v-for="[key, group] in types" :key="key" :value="key">{{ group.label }} ({{ group.count }})</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <ul v-if="matches.length" class="divide-y">
          <li v-for="(item, i) in visible" :key="item.entry.id">
            <button type="button" class="flex w-full items-center gap-3 rounded-lg px-1 py-1.5 text-left sm:py-2.5 hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-inset" :disabled="busy" :data-ai-mcp-snapshot-entry="item.entry.id" @click="showEntry(start + i)">
              <span class="min-w-5 text-xs text-muted-foreground tabular-nums">{{ item.entry.seq }}</span>
              <span class="hidden size-9 shrink-0 items-center justify-center rounded-xl bg-muted sm:flex">
                <component :is="typeIcons.get(item.entry.entityType) ?? NotebookPen" class="size-4" aria-hidden="true" />
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-sm font-medium">{{ item.title }}</span>
                <span class="block truncate text-xs text-muted-foreground">{{ item.summary }}</span>
              </span>
              <span class="flex max-w-1/3 flex-col items-end gap-1">
                <Badge variant="outline" class="max-w-full"><span class="truncate">{{ item.type }}</span></Badge>
                <span v-if="item.entry.status === 'reverted'" class="text-xs text-muted-foreground">{{ t(prefix + 'statusReverted') }}</span>
              </span>
              <ChevronRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            </button>
          </li>
        </ul>
        <div v-else class="space-y-2 py-4 text-center text-sm text-muted-foreground">
          <p role="status">{{ t(prefix + 'noMatches') }}</p>
          <Button variant="outline" size="sm" @click="query = ''; type = 'all'">{{ t(prefix + 'clear') }}</Button>
        </div>
      </template>
    </div>
    <div v-if="matches.length" class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t pt-3">
      <span class="text-xs text-muted-foreground tabular-nums" aria-live="polite">
        {{ selected ? index + 1 : (start + 1) + '–' + (start + visible.length) }} / {{ matches.length }}
      </span>
      <div v-if="selected ? matches.length > 1 : matches.length > pageSize" class="flex gap-2">
        <Button size="sm" variant="outline" class="max-sm:min-h-11" :disabled="busy || (selected ? index === 0 : !page)" data-ai-mcp-change-prev @click="step(-1)">
          {{ selected ? t(prefix + 'previousEntry') : t('aiSettings.previous') }}
        </Button>
        <Button size="sm" variant="outline" class="max-sm:min-h-11" :disabled="busy || (selected ? index + 1 >= matches.length : start + pageSize >= matches.length)" data-ai-mcp-change-next @click="step(1)">
          {{ selected ? t(prefix + 'nextEntry') : t('aiSettings.next') }}
        </Button>
      </div>
    </div>
  </div>
</template>
