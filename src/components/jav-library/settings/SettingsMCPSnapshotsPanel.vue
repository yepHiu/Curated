<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { AlertTriangle, ChevronRight, History, RefreshCw, RotateCcw, Undo2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { useMCPService } from "@/services/mcp-service"
import type {
  MCPSnapshotBatch,
  MCPSnapshotConflict,
  MCPSnapshotEntry,
  MCPSnapshotRevertResult,
} from "@/services/contracts/mcp-service"

const props = defineProps<{
  canManage: boolean
}>()

const { t, locale } = useI18n()
const service = useMCPService()

const loading = ref(false)
const reverting = ref(false)
const error = ref("")
const batches = ref<MCPSnapshotBatch[]>([])
const total = ref(0)
const expandedBatchId = ref<string | null>(null)
const detailEntries = ref<Record<string, MCPSnapshotEntry[]>>({})
const detailLoading = ref<Record<string, boolean>>({})
const lastResult = ref<MCPSnapshotRevertResult | null>(null)

type RevertTarget =
  | { kind: "batch" | "to_before"; batch: MCPSnapshotBatch }
  | { kind: "entry"; entry: MCPSnapshotEntry }

const pendingForceAction = ref<{ target: RevertTarget; conflicts: MCPSnapshotConflict[] } | null>(null)
const pendingRevert = ref<{ target: RevertTarget; force: boolean } | null>(null)

const hasAnyBatches = computed(() => batches.value.length > 0)

function formatTimestamp(value?: string) {
  if (!value) return ""
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return value
  return parsed.toLocaleString(locale.value)
}

function statusLabel(status: MCPSnapshotBatch["status"]) {
  switch (status) {
    case "open":
      return t("aiSettings.mcp.snapshots.statusOpen")
    case "closed":
      return t("aiSettings.mcp.snapshots.statusClosed")
    case "partially_reverted":
      return t("aiSettings.mcp.snapshots.statusPartial")
    case "reverted":
      return t("aiSettings.mcp.snapshots.statusReverted")
  }
}

function statusVariant(status: MCPSnapshotBatch["status"]): "default" | "secondary" | "outline" {
  if (status === "reverted") return "outline"
  if (status === "partially_reverted") return "secondary"
  return "default"
}

interface DiffRow {
  field: string
  before: string
  after: string
}

function formatDiffValue(val: unknown): string {
  if (val === null || val === undefined || val === "") return "—"
  if (typeof val === "string") return val
  if (typeof val === "boolean" || typeof val === "number") return String(val)
  try {
    return JSON.stringify(val)
  } catch {
    return String(val)
  }
}

function computeEntryDiffs(entry: MCPSnapshotEntry): DiffRow[] {
  const beforeObj = entry.before && typeof entry.before === "object" && !Array.isArray(entry.before)
    ? (entry.before as Record<string, unknown>)
    : null
  const afterObj = entry.after && typeof entry.after === "object" && !Array.isArray(entry.after)
    ? (entry.after as Record<string, unknown>)
    : null

  if (!beforeObj && !afterObj) {
    return [{ field: "value", before: formatDiffValue(entry.before), after: formatDiffValue(entry.after) }]
  }
  const keys = new Set<string>([...Object.keys(beforeObj ?? {}), ...Object.keys(afterObj ?? {})])
  const rows: DiffRow[] = []
  for (const key of keys) {
    const bVal = beforeObj ? beforeObj[key] : undefined
    const aVal = afterObj ? afterObj[key] : undefined
    if (JSON.stringify(bVal) === JSON.stringify(aVal)) continue
    rows.push({
      field: key,
      before: formatDiffValue(bVal),
      after: formatDiffValue(aVal),
    })
  }
  return rows.length > 0
    ? rows
    : [{ field: "snapshot", before: formatDiffValue(entry.before), after: formatDiffValue(entry.after) }]
}

async function loadBatches() {
  loading.value = true
  error.value = ""
  try {
    const res = await service.listSnapshots(20, 0)
    batches.value = res.items ?? []
    total.value = res.total ?? batches.value.length
    if (expandedBatchId.value) {
      await loadBatchDetail(expandedBatchId.value)
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

async function loadBatchDetail(batchId: string) {
  detailLoading.value = { ...detailLoading.value, [batchId]: true }
  try {
    const detail = await service.getSnapshotDetail(batchId)
    detailEntries.value = { ...detailEntries.value, [batchId]: detail.entries ?? [] }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    detailLoading.value = { ...detailLoading.value, [batchId]: false }
  }
}

async function toggleBatch(batchId: string) {
  if (expandedBatchId.value === batchId) {
    expandedBatchId.value = null
    return
  }
  expandedBatchId.value = batchId
  await loadBatchDetail(batchId)
}

/** 在确认框中标明目标和影响范围，同名批次用创建时间区分。 */
const revertDescription = computed(() => {
  const target = pendingRevert.value?.target
  if (!target) return ""
  if (target.kind === "entry") {
    return t("aiSettings.mcp.snapshots.revertEntryHint", { name: target.entry.entityLabel || target.entry.entityId })
  }
  const params = { title: target.batch.title, time: formatTimestamp(target.batch.createdAt) }
  return target.kind === "batch"
    ? t("aiSettings.mcp.snapshots.revertBatchHint", params)
    : t("aiSettings.mcp.snapshots.revertToBeforeHint", params)
})

/** 首次点击只记录目标，强制覆盖也要单独确认。 */
function requestRevert(target: RevertTarget, force = false) {
  if (!props.canManage || reverting.value || pendingRevert.value) return
  pendingRevert.value = { target, force }
}

/** 确认时重新检查权限，同步清除待确认操作，避免重复提交。 */
async function confirmRevert() {
  const pending = pendingRevert.value
  pendingRevert.value = null
  if (!pending || !props.canManage || reverting.value) return
  const { target, force } = pending
  reverting.value = true
  error.value = ""
  lastResult.value = null
  try {
    const res = target.kind === "entry"
      ? await service.revertSnapshotEntry(target.entry.id, force)
      : await service.revertSnapshotBatch(target.batch.id, { mode: target.kind, force })
    lastResult.value = res
    pendingForceAction.value = res.conflicts.length > 0 && !force ? { target, conflicts: res.conflicts } : null
    await loadBatches()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    reverting.value = false
  }
}

onMounted(() => {
  void loadBatches()
})
</script>

<template>
  <Dialog>
    <DialogTrigger as-child>
      <button
        type="button"
        class="flex min-h-12 w-full items-center justify-between rounded-lg border border-border/50 bg-muted/5 px-4 py-2 text-left text-sm font-medium text-foreground hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        data-ai-mcp-snapshots-toggle
        data-settings-comfortable-control
      >
        <span class="flex items-center gap-2">
          <History class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span>{{ t('aiSettings.mcp.snapshots.title', { count: total }) }}</span>
        </span>
        <ChevronRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      </button>
    </DialogTrigger>

    <DialogContent class="flex max-h-[85dvh] flex-col sm:max-w-3xl" data-ai-mcp-snapshots>
      <DialogHeader class="shrink-0 pr-6">
        <div class="flex items-center gap-2">
          <DialogTitle>{{ t('aiSettings.mcp.snapshots.title', { count: total }) }}</DialogTitle>
          <Button
            variant="ghost"
            size="icon-sm"
            :disabled="loading"
            :aria-label="t('aiSettings.mcp.snapshots.refresh')"
            data-ai-mcp-snapshots-refresh
            @click="loadBatches"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
          </Button>
        </div>
        <DialogDescription>{{ t('aiSettings.mcp.snapshots.hint') }}</DialogDescription>
      </DialogHeader>
      <div class="min-h-0 space-y-2.5 overflow-y-auto overscroll-contain">
        <p
          v-if="error"
          role="alert"
          class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive"
        >
          {{ error }}
        </p>

        <div
          v-if="pendingForceAction"
          class="flex flex-col gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-foreground"
          data-ai-mcp-snapshot-conflicts
        >
          <div class="flex items-start gap-2">
            <AlertTriangle class="mt-0.5 size-4 shrink-0 text-amber-500" aria-hidden="true" />
            <div class="flex min-w-0 flex-1 flex-col gap-1">
              <p class="font-medium">{{ t('aiSettings.mcp.snapshots.conflictTitle', { count: pendingForceAction.conflicts.length }) }}</p>
              <p class="text-muted-foreground">{{ t('aiSettings.mcp.snapshots.conflictHint') }}</p>
              <ul class="list-disc space-y-0.5 pl-4 text-muted-foreground">
                <li v-for="c in pendingForceAction.conflicts" :key="c.entryId">
                  <span class="font-medium text-foreground">{{ c.entityLabel || c.entityId }}</span>
                  <span> ({{ c.entityType }})</span>
                </li>
              </ul>
            </div>
          </div>
          <div class="flex justify-end gap-2">
            <Button variant="ghost" size="sm" class="min-h-8 rounded-full" @click="pendingForceAction = null">
              {{ t('common.cancel') }}
            </Button>
            <Button
              variant="destructive"
              size="sm"
              class="min-h-8 rounded-full"
              :disabled="!canManage || reverting"
              data-ai-mcp-snapshot-force-revert
              @click="requestRevert(pendingForceAction.target, true)"
            >
              {{ t('aiSettings.mcp.snapshots.forceRevert') }}
            </Button>
          </div>
        </div>

        <p
          v-else-if="lastResult && lastResult.revertedCount > 0"
          class="rounded-lg border border-primary/30 bg-primary/5 px-3 py-2 text-xs text-foreground"
          data-ai-mcp-snapshot-reverted-banner
        >
          {{ t('aiSettings.mcp.snapshots.revertedSummary', { count: lastResult.revertedCount }) }}
        </p>

        <p v-if="loading && !hasAnyBatches" role="status" class="py-4 text-center text-xs text-muted-foreground">
          {{ t('common.loading') }}
        </p>
        <p v-else-if="!error && !hasAnyBatches" class="rounded-lg border border-border/40 bg-muted/10 px-3 py-4 text-center text-xs text-muted-foreground">
          {{ t('aiSettings.mcp.snapshots.empty') }}
        </p>

        <ul v-else class="flex flex-col gap-2">
          <li
            v-for="(batch, idx) in batches"
            :key="batch.id"
            class="flex flex-col rounded-lg border border-border/50 bg-muted/5"
            :data-ai-mcp-snapshot-batch="batch.id"
          >
            <div class="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5">
              <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-2 text-left"
                :data-ai-mcp-snapshot-expand="batch.id"
                @click="toggleBatch(batch.id)"
              >
                <ChevronRight
                  class="size-4 shrink-0 text-muted-foreground transition-transform"
                  :class="{ 'rotate-90': expandedBatchId === batch.id }"
                  aria-hidden="true"
                />
                <div class="flex min-w-0 flex-col gap-0.5">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="truncate text-sm font-medium text-foreground">{{ batch.title }}</span>
                    <Badge :variant="statusVariant(batch.status)" class="text-[11px]">{{ statusLabel(batch.status) }}</Badge>
                  </div>
                  <span class="text-xs text-muted-foreground">
                    {{ formatTimestamp(batch.createdAt) }} ·
                    {{ t('aiSettings.mcp.snapshots.counts', { total: batch.changeCount, reverted: batch.revertedCount }) }}
                  </span>
                </div>
              </button>

              <div v-if="canManage && batch.changeCount > batch.revertedCount" class="flex flex-wrap items-center gap-1.5">
                <Button
                  variant="outline"
                  size="sm"
                  class="min-h-8 rounded-full text-xs"
                  :disabled="reverting"
                  :data-ai-mcp-revert-batch="batch.id"
                  @click="requestRevert({ kind: 'batch', batch })"
                >
                  <Undo2 class="size-3.5" data-icon="inline-start" aria-hidden="true" />
                  {{ t('aiSettings.mcp.snapshots.revertBatch') }}
                </Button>
                <Button
                  v-if="idx > 0"
                  variant="outline"
                  size="sm"
                  class="min-h-8 rounded-full text-xs"
                  :disabled="reverting"
                  :data-ai-mcp-revert-before="batch.id"
                  @click="requestRevert({ kind: 'to_before', batch })"
                >
                  <RotateCcw class="size-3.5" data-icon="inline-start" aria-hidden="true" />
                  {{ t('aiSettings.mcp.snapshots.revertToBefore') }}
                </Button>
              </div>
            </div>

            <div
              v-if="expandedBatchId === batch.id"
              class="flex flex-col gap-2 border-t border-border/40 bg-background/60 p-3"
            >
              <p v-if="detailLoading[batch.id]" class="text-xs text-muted-foreground">
                {{ t('common.loading') }}
              </p>
              <p v-else-if="!(detailEntries[batch.id]?.length)" class="text-xs text-muted-foreground">
                {{ t('aiSettings.mcp.snapshots.noEntries') }}
              </p>
              <ul v-else class="flex flex-col gap-2">
                <li
                  v-for="entry in detailEntries[batch.id]"
                  :key="entry.id"
                  class="flex flex-col gap-2 rounded-lg border border-border/50 bg-card p-2.5"
                  :data-ai-mcp-snapshot-entry="entry.id"
                >
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                      <span class="truncate text-xs font-medium text-foreground">{{ entry.entityLabel || entry.entityId }}</span>
                      <Badge variant="outline" class="font-mono text-[10px]">{{ entry.entityType }}</Badge>
                      <Badge v-if="entry.status === 'reverted'" variant="secondary" class="text-[10px]">
                        {{ t('aiSettings.mcp.snapshots.statusReverted') }}
                      </Badge>
                    </div>
                    <Button
                      v-if="canManage && entry.status === 'applied'"
                      variant="ghost"
                      size="sm"
                      class="h-7 rounded-full px-2.5 text-xs"
                      :disabled="reverting"
                      :data-ai-mcp-revert-entry="entry.id"
                      @click="requestRevert({ kind: 'entry', entry })"
                    >
                      <Undo2 class="size-3" data-icon="inline-start" aria-hidden="true" />
                      {{ t('aiSettings.mcp.snapshots.revertEntry') }}
                    </Button>
                  </div>

                  <p v-if="entry.summary" class="text-[11px] text-muted-foreground">{{ entry.summary }}</p>

                  <div class="grid grid-cols-1 gap-1.5">
                    <div
                      v-for="row in computeEntryDiffs(entry)"
                      :key="row.field"
                      class="grid grid-cols-1 gap-1 rounded border border-border/40 bg-muted/20 p-2 font-mono text-[11px] sm:grid-cols-[7rem_minmax(0,1fr)_minmax(0,1fr)] sm:gap-2"
                    >
                      <span class="truncate font-semibold text-muted-foreground">{{ row.field }}</span>
                      <div class="min-w-0 break-all text-destructive/90">
                        <span class="mr-1 select-none opacity-70">-</span>{{ row.before }}
                      </div>
                      <div class="min-w-0 break-all text-emerald-600 dark:text-emerald-400">
                        <span class="mr-1 select-none opacity-70">+</span>{{ row.after }}
                      </div>
                    </div>
                  </div>
                </li>
              </ul>
            </div>
          </li>
        </ul>
      </div>

      <Dialog :open="Boolean(pendingRevert)" @update:open="!$event && (pendingRevert = null)">
        <DialogContent class="sm:max-w-md" data-ai-mcp-revert-dialog>
          <DialogHeader>
            <DialogTitle>{{ t('aiSettings.mcp.snapshots.confirmTitle') }}</DialogTitle>
            <DialogDescription class="max-h-[45dvh] overflow-y-auto wrap-anywhere">
              {{ revertDescription }}
              <span v-if="pendingRevert?.force" class="mt-2 block font-medium text-destructive">
                {{ t('aiSettings.mcp.snapshots.forceRevertHint') }}
              </span>
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              class="min-h-11 rounded-full sm:min-h-9"
              data-ai-mcp-revert-cancel
              @click="pendingRevert = null"
            >
              {{ t('common.cancel') }}
            </Button>
            <Button
              variant="destructive"
              class="min-h-11 rounded-full sm:min-h-9"
              :disabled="!canManage || reverting || !pendingRevert"
              data-ai-mcp-revert-confirm
              @click="confirmRevert"
            >
              {{ pendingRevert?.force ? t('aiSettings.mcp.snapshots.forceRevert') : t('aiSettings.mcp.snapshots.confirmRevert') }}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </DialogContent>
  </Dialog>
</template>
