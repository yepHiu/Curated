<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { ChevronDown, ChevronRight, History, LoaderCircle, RefreshCw, Undo2 } from "lucide-vue-next"
import type {
  MetadataScrapeBatchDTO,
  MetadataScrapeBatchDetailDTO,
  MetadataScrapeChangeDTO,
  RevertMetadataScrapeResultDTO,
} from "@/api/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{
  supported: boolean
}>()

const { t, locale } = useI18n()
const libraryService = useLibraryService()

const batches = ref<MetadataScrapeBatchDTO[]>([])
const loading = ref(false)
const error = ref("")
const expandedBatchId = ref("")
const batchDetail = ref<MetadataScrapeBatchDetailDTO | null>(null)
const detailLoading = ref(false)
const selectedIds = ref<string[]>([])
const reverting = ref(false)
const lastResult = ref<RevertMetadataScrapeResultDTO | null>(null)

const revertableChanges = computed<MetadataScrapeChangeDTO[]>(() => (
  (batchDetail.value?.changes ?? []).filter((ch) => ch.action === "applied" && !ch.revertedAt)
))

function formatDate(value?: string): string {
  if (!value) return ""
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale.value, { dateStyle: "medium", timeStyle: "short" }).format(date)
}

function fieldLabel(field: string): string {
  return t(`metadataProtection.field_${field}`, field)
}

function formatDiffValue(val: string): string {
  const trimmed = val.trim()
  if (!trimmed || trimmed === "[]") return t("metadataProtection.emptyValue")
  return trimmed.length > 80 ? `${trimmed.slice(0, 77)}…` : trimmed
}

async function loadBatches() {
  if (!props.supported || loading.value) return
  loading.value = true
  error.value = ""
  try {
    const res = await libraryService.listMetadataScrapeBatches({ limit: 20, offset: 0 })
    batches.value = res.items
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("metadataProtection.loadFailed")
  } finally {
    loading.value = false
  }
}

async function toggleBatch(batchId: string) {
  if (expandedBatchId.value === batchId) {
    expandedBatchId.value = ""
    batchDetail.value = null
    selectedIds.value = []
    return
  }
  expandedBatchId.value = batchId
  batchDetail.value = null
  selectedIds.value = []
  lastResult.value = null
  detailLoading.value = true
  error.value = ""
  try {
    batchDetail.value = await libraryService.getMetadataScrapeBatch(batchId)
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("metadataProtection.loadFailed")
  } finally {
    detailLoading.value = false
  }
}

function toggleSelect(id: string) {
  const idx = selectedIds.value.indexOf(id)
  if (idx >= 0) {
    selectedIds.value.splice(idx, 1)
  } else {
    selectedIds.value.push(id)
  }
}

async function revert(batchId: string, onlySelected: boolean) {
  if (!props.supported || reverting.value) return
  const ids = onlySelected ? [...selectedIds.value] : undefined
  if (onlySelected && (!ids || ids.length === 0)) return
  reverting.value = true
  error.value = ""
  try {
    lastResult.value = await libraryService.revertMetadataScrapeBatch(batchId, ids)
    selectedIds.value = []
    await loadBatches()
    if (expandedBatchId.value === batchId) {
      batchDetail.value = await libraryService.getMetadataScrapeBatch(batchId)
    }
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("metadataProtection.revertFailed")
  } finally {
    reverting.value = false
  }
}

onMounted(() => {
  if (props.supported) {
    void loadBatches()
  }
})
</script>

<template>
  <section class="rounded-2xl border border-border/60 bg-card/60 p-5" data-scrape-review-card>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <History class="size-4 text-muted-foreground" aria-hidden="true" />
          <h3 class="text-sm font-semibold text-foreground">{{ t("metadataProtection.reviewTitle") }}</h3>
        </div>
        <p class="text-xs leading-relaxed text-muted-foreground">
          {{ t("metadataProtection.reviewDescription") }}
        </p>
      </div>
      <Button
        type="button"
        variant="outline"
        size="sm"
        class="min-h-9 rounded-full"
        :disabled="!supported || loading"
        @click="loadBatches"
      >
        <LoaderCircle v-if="loading" data-icon="inline-start" class="animate-spin" />
        <RefreshCw v-else data-icon="inline-start" />
        {{ t("metadataProtection.refresh") }}
      </Button>
    </div>

    <p
      v-if="error"
      class="mt-3 rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
    >
      {{ error }}
    </p>

    <div
      v-if="lastResult"
      class="mt-3 rounded-lg border border-border/60 bg-muted/20 px-3 py-2 text-xs text-foreground"
    >
      {{ t("metadataProtection.revertSummary", {
        reverted: lastResult.revertedCount,
        conflicts: lastResult.conflictSkippedCount,
        already: lastResult.alreadyRevertedCount,
      }) }}
    </div>

    <p v-if="!loading && batches.length === 0" class="mt-4 text-xs text-muted-foreground">
      {{ t("metadataProtection.reviewEmpty") }}
    </p>

    <ul v-else class="mt-4 space-y-2">
      <li
        v-for="batch in batches"
        :key="batch.id"
        class="overflow-hidden rounded-xl border border-border/60 bg-background/50"
      >
        <button
          type="button"
          class="flex w-full flex-wrap items-center justify-between gap-2 px-4 py-3 text-left transition-colors hover:bg-muted/30"
          @click="toggleBatch(batch.id)"
        >
          <div class="flex min-w-0 items-center gap-2">
            <ChevronDown v-if="expandedBatchId === batch.id" class="size-4 shrink-0 text-muted-foreground" />
            <ChevronRight v-else class="size-4 shrink-0 text-muted-foreground" />
            <span class="truncate text-sm font-medium text-foreground">{{ batch.id }}</span>
            <Badge variant="outline">{{ batch.triggerKind }}</Badge>
            <span v-if="batch.provider" class="text-xs text-muted-foreground">{{ batch.provider }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
            <span>{{ t("metadataProtection.batchStats", { applied: batch.appliedCount, skipped: batch.skippedCount, reverted: batch.revertedCount }) }}</span>
            <span>{{ formatDate(batch.createdAt) }}</span>
          </div>
        </button>

        <div v-if="expandedBatchId === batch.id" class="border-t border-border/50 px-4 py-3">
          <p v-if="detailLoading" class="text-xs text-muted-foreground">{{ t("common.loading") }}</p>
          <template v-else-if="batchDetail">
            <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs text-muted-foreground">
                {{ t("metadataProtection.scopeNotice") }}
              </span>
              <div class="flex flex-wrap items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  class="min-h-8 rounded-full text-xs"
                  :disabled="reverting || selectedIds.length === 0"
                  @click="revert(batch.id, true)"
                >
                  <Undo2 data-icon="inline-start" class="size-3.5" />
                  {{ t("metadataProtection.revertSelected", { count: selectedIds.length }) }}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  class="min-h-8 rounded-full text-xs"
                  :disabled="reverting || revertableChanges.length === 0"
                  @click="revert(batch.id, false)"
                >
                  <Undo2 data-icon="inline-start" class="size-3.5" />
                  {{ t("metadataProtection.revertBatch") }}
                </Button>
              </div>
            </div>

            <div class="overflow-x-auto">
              <table class="w-full min-w-[36rem] text-left text-xs">
                <thead class="border-b border-border/50 text-muted-foreground">
                  <tr>
                    <th class="w-8 py-2" />
                    <th class="py-2 pr-3 font-medium">{{ t("metadataProtection.colMovie") }}</th>
                    <th class="py-2 pr-3 font-medium">{{ t("metadataProtection.colField") }}</th>
                    <th class="py-2 pr-3 font-medium">{{ t("metadataProtection.colAction") }}</th>
                    <th class="py-2 pr-3 font-medium">{{ t("metadataProtection.colDiff") }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-border/40">
                  <tr v-for="ch in batchDetail.changes" :key="ch.id">
                    <td class="py-2 pr-2">
                      <input
                        v-if="ch.action === 'applied' && !ch.revertedAt"
                        type="checkbox"
                        :checked="selectedIds.includes(ch.id)"
                        class="size-4 accent-primary"
                        @change="toggleSelect(ch.id)"
                      />
                    </td>
                    <td class="py-2 pr-3 font-medium text-foreground">
                      {{ ch.movieCode || ch.movieId }}
                    </td>
                    <td class="py-2 pr-3 text-foreground">{{ fieldLabel(ch.fieldName) }}</td>
                    <td class="py-2 pr-3">
                      <Badge v-if="ch.revertedAt" variant="outline">{{ t("metadataProtection.statusReverted") }}</Badge>
                      <Badge v-else-if="ch.action === 'skipped_protected'" variant="warning">
                        {{ t("metadataProtection.statusSkipped") }}
                      </Badge>
                      <Badge v-else variant="success">{{ t("metadataProtection.statusApplied") }}</Badge>
                      <span v-if="ch.skipReason" class="ml-1 text-muted-foreground">({{ ch.skipReason }})</span>
                    </td>
                    <td class="py-2 pr-3 text-muted-foreground">
                      <span class="line-through">{{ formatDiffValue(ch.beforeValue) }}</span>
                      <span class="mx-1">→</span>
                      <span class="text-foreground">{{ formatDiffValue(ch.afterValue) }}</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>
        </div>
      </li>
    </ul>
  </section>
</template>
