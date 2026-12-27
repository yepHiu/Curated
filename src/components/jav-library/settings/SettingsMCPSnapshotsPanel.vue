<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { AlertTriangle, ChevronRight, Ellipsis, History, Layers, RefreshCw, RotateCcw, Undo2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import SettingsMCPSnapshotChanges from "./SettingsMCPSnapshotChanges.vue"
import { useMCPService } from "@/services/mcp-service"
import type {
  MCPSnapshotBatch,
  MCPSnapshotBatchDetail,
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
const batchSize = 6
const offset = ref(0)
const active = ref<MCPSnapshotBatchDetail | null>(null)
const batchList = ref<HTMLElement>()
const changesPanel = ref<HTMLElement>()
let batchScroll = 0
let session = 0
const lastResult = ref<MCPSnapshotRevertResult | null>(null)

type RevertTarget =
  | { kind: "batch" | "to_before"; batch: MCPSnapshotBatch }
  | { kind: "entry"; entry: MCPSnapshotEntry }

const pendingForceAction = ref<{ target: RevertTarget; conflicts: MCPSnapshotConflict[] } | null>(null)
const pendingRevert = ref<{ target: RevertTarget; force: boolean } | null>(null)

/** 加载和写入互斥，避免迟到的响应切换当前批次。 */
const busy = computed(() => loading.value || reverting.value)

/** 批次与确认框使用同一时区。 */
function formatTimestamp(value?: string) {
  if (!value) return ""
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return value
  return parsed.toLocaleString(locale.value)
}

/** 翻译批次状态。 */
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

/** 离开操作上下文时，清除上一条的冲突和强制覆盖入口。 */
function clearResult() {
  error.value = ""
  pendingForceAction.value = null
  lastResult.value = null
}

/** 只读取当前批次页；刷新或回滚时按原 ID 同步详情。 */
async function loadBatches(nextOffset = offset.value) {
  if (loading.value) return
  loading.value = true
  error.value = ""
  try {
    const page = await service.listSnapshots(batchSize, nextOffset)
    if (offset.value !== nextOffset) {
      clearResult()
      if (batchList.value) batchList.value.scrollTop = 0
    }
    offset.value = nextOffset
    batches.value = page.items ?? []
    total.value = page.total ?? batches.value.length
    if (active.value) {
      const id = active.value.batch.id
      const detail = await service.getSnapshotDetail(id)
      if (active.value?.batch.id === id) active.value = detail
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

/** 详情成功后再切换层级，读取失败时保留原列表供重试。 */
async function openBatch(batchId: string) {
  if (busy.value) return
  const currentSession = session
  clearResult()
  loading.value = true
  try {
    const detail = await service.getSnapshotDetail(batchId)
    if (session !== currentSession) return
    batchScroll = batchList.value?.scrollTop ?? 0
    active.value = detail
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
  await nextTick()
  changesPanel.value?.querySelector<HTMLButtonElement>("[data-ai-mcp-back]")?.focus()
}

/** 恢复批次页码、滚动位置及键盘焦点。 */
async function backToBatches() {
  const id = active.value?.batch.id
  active.value = null
  clearResult()
  await nextTick()
  if (!batchList.value) return
  batchList.value.scrollTop = batchScroll
  for (const button of batchList.value.querySelectorAll<HTMLButtonElement>("[data-ai-mcp-snapshot-expand]")) {
    if (button.dataset.aiMcpSnapshotExpand === id) button.focus({ preventScroll: true })
  }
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
  if (!props.canManage || busy.value || pendingRevert.value) return
  pendingRevert.value = { target, force }
}

/** 确认时重新检查权限，同步清除待确认操作，避免重复提交。 */
async function confirmRevert() {
  const pending = pendingRevert.value
  pendingRevert.value = null
  if (!pending || !props.canManage || busy.value) return
  const { target, force } = pending
  reverting.value = true
  clearResult()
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

/** 每次打开都从批次列表开始，忽略上次关闭前发起的详情读取。 */
function onHistoryOpen(open: boolean) {
  if (!open) {
    session++
    pendingRevert.value = null
    return
  }
  active.value = null
  if (!busy.value) {
    clearResult()
    void loadBatches(0)
  }
}

onMounted(() => {
  // 入口显示批次总数，不预取批次详情。
  void loadBatches()
})
</script>

<template>
  <Dialog @update:open="onHistoryOpen">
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

    <DialogContent class="flex max-h-[92dvh] flex-col gap-2 p-4 sm:max-h-[85dvh] sm:max-w-2xl sm:gap-3 sm:p-6" data-ai-mcp-snapshots>
      <DialogHeader class="shrink-0 pr-6">
        <div class="flex items-center gap-2">
          <DialogTitle>{{ t('aiSettings.mcp.snapshots.title', { count: total }) }}</DialogTitle>
          <Button
            variant="ghost"
            size="icon-sm"
            :disabled="busy"
            :aria-label="t('aiSettings.mcp.snapshots.refresh')"
            data-ai-mcp-snapshots-refresh
            @click="loadBatches()"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
          </Button>
        </div>
        <DialogDescription class="sr-only">{{ t('aiSettings.mcp.snapshots.hint') }}</DialogDescription>
      </DialogHeader>
      <div v-if="error || pendingForceAction || lastResult?.revertedCount" class="max-h-[28dvh] shrink-0 space-y-2 overflow-y-auto overscroll-contain">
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
              :disabled="!canManage || busy"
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
      </div>

      <div v-if="active" ref="changesPanel" class="flex min-h-0 flex-col">
        <SettingsMCPSnapshotChanges
          :detail="active"
          :can-manage="canManage"
          :busy="busy"
          @back="backToBatches"
          @navigate="clearResult"
          @revert="requestRevert({ kind: 'entry', entry: $event })"
        />
      </div>
      <template v-else>
        <div ref="batchList" class="min-h-0 overflow-y-auto overscroll-contain">
          <p v-if="loading && !batches.length" role="status" class="py-4 text-center text-sm text-muted-foreground">
            {{ t('common.loading') }}
          </p>
          <p v-else-if="!error && !batches.length" class="py-4 text-center text-sm text-muted-foreground">
            {{ t('aiSettings.mcp.snapshots.empty') }}
          </p>
          <ul v-else class="divide-y">
            <li v-for="(batch, idx) in batches" :key="batch.id" class="flex items-center gap-1" :data-ai-mcp-snapshot-batch="batch.id">
              <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-3 rounded-xl px-2 py-3 text-left hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-inset"
                :data-ai-mcp-snapshot-expand="batch.id"
                :disabled="busy"
                @click="openBatch(batch.id)"
              >
                <span class="hidden size-9 shrink-0 items-center justify-center rounded-xl bg-muted sm:flex">
                  <Layers class="size-4" aria-hidden="true" />
                </span>
                <span class="min-w-0 flex-1 space-y-1">
                  <span class="block truncate text-sm font-medium">{{ batch.title }}</span>
                  <span class="block text-xs text-muted-foreground">{{ formatTimestamp(batch.createdAt) }} · {{ statusLabel(batch.status) }}</span>
                </span>
                <Badge variant="secondary" class="max-w-1/3 whitespace-normal">
                  {{ t('aiSettings.mcp.snapshots.changes', { count: batch.changeCount }) }}
                </Badge>
                <ChevronRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              </button>
              <DropdownMenu v-if="canManage && batch.changeCount > batch.revertedCount" :modal="false">
                <DropdownMenuTrigger as-child>
                  <Button variant="ghost" size="icon" class="max-sm:size-11" :disabled="busy" :aria-label="t('aiSettings.mcp.snapshots.actions', { title: batch.title })" :data-ai-mcp-batch-menu="batch.id">
                    <Ellipsis aria-hidden="true" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" @close-auto-focus="pendingRevert && $event.preventDefault()">
                  <DropdownMenuItem :data-ai-mcp-revert-batch="batch.id" @select="requestRevert({ kind: 'batch', batch })">
                    <Undo2 aria-hidden="true" />{{ t('aiSettings.mcp.snapshots.revertBatch') }}
                  </DropdownMenuItem>
                  <DropdownMenuItem v-if="offset + idx > 0" variant="destructive" :data-ai-mcp-revert-before="batch.id" @select="requestRevert({ kind: 'to_before', batch })">
                    <RotateCcw aria-hidden="true" />{{ t('aiSettings.mcp.snapshots.revertToBefore') }}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </li>
          </ul>
        </div>
        <div v-if="total > batchSize || offset" class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t pt-3">
          <span class="text-xs text-muted-foreground tabular-nums" aria-live="polite">{{ offset + 1 }}–{{ offset + batches.length }} / {{ total }}</span>
          <div class="flex gap-2">
            <Button size="sm" variant="outline" class="max-sm:min-h-11" :disabled="busy || !offset" data-ai-mcp-batches-prev @click="loadBatches(offset - batchSize)">{{ t('aiSettings.previous') }}</Button>
            <Button size="sm" variant="outline" class="max-sm:min-h-11" :disabled="busy || offset + batchSize >= total" data-ai-mcp-batches-next @click="loadBatches(offset + batchSize)">{{ t('aiSettings.next') }}</Button>
          </div>
        </div>
      </template>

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
