<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue"
import { RouterLink, useRoute, useRouter } from "vue-router"
import { useI18n } from "vue-i18n"
import { ChevronRight, RefreshCw } from "lucide-vue-next"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import TaskDetailDialog from "@/components/jav-library/TaskDetailDialog.vue"
import { Progress } from "@/components/ui/progress"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import "@/components/jav-library/task-center.css"
import TaskKindIcon from "@/components/jav-library/TaskKindIcon.vue"
import TaskStatusBadge from "@/components/jav-library/TaskStatusBadge.vue"
import MovieTransferDialog from "@/components/jav-library/settings/MovieTransferDialog.vue"
import { useLibraryPathAccess } from "@/composables/use-library-path-access"

import { useTaskCenterService } from "@/services/task-center-service"
import { useTaskCenter } from "@/composables/use-task-center"
import type { CenterTask, TaskKind, TaskFilter } from "@/services/contracts/task-center-service"
import { taskActive, taskAttention, taskPercent } from "@/lib/task-center"
import { taskDate, taskStage, taskSubject, taskTitle } from "@/lib/task-center-text"

const { canManagePaths } = useLibraryPathAccess()
const webTransfers = import.meta.env.VITE_USE_WEB_API === 'true'

const { t } = useI18n(), route = useRoute(), router = useRouter(), service = useTaskCenterService()
const center = useTaskCenter()
const items = ref<CenterTask[]>([]), cursor = ref("")
const scrollEl = ref<HTMLElement | null>(null)
const selectedTaskKey = ref("")
const detailOpen = ref(false)
let detailTrigger: HTMLElement | null = null
function openDetails(key: string, event: MouseEvent) {
  selectedTaskKey.value = key
  detailTrigger = event.currentTarget as HTMLElement
  detailOpen.value = true
}
function restoreDetailFocus(event: Event) {
  event.preventDefault()
  if (detailTrigger?.isConnected) detailTrigger.focus({ preventScroll: true })
}
const pageSizes = [20, 50, 100] as const
const pageSize = computed(() => pageSizes.includes(Number(route.query.pageSize) as typeof pageSizes[number]) ? Number(route.query.pageSize) : 20)
const pageNumber = ref(1)
let pageCursors = [""]
const loading = ref(true), failed = ref(false)
const state = computed<TaskFilter>(() => ["active", "attention", "history"].includes(String(route.query.state)) ? route.query.state as TaskFilter : "all")
const kind = computed<TaskKind | "all">(() => ["subtitle", "organize"].includes(String(route.query.kind)) ? route.query.kind as TaskKind : "all")
const groups = computed(() => [
  { key: "active", items: items.value.filter(taskActive) },
  { key: "attention", items: items.value.filter(taskAttention) },
  { key: "finished", items: items.value.filter(item => !taskActive(item) && !taskAttention(item)) },
].filter(group => group.items.length))
let generation = 0
async function load(quiet = false) {
  const seq = ++generation
  const requestedPage = pageNumber.value
  if (!quiet) { loading.value = true; items.value = [] }
  try {
    const page = await service.list({ kind: kind.value, state: state.value, cursor: pageCursors[requestedPage - 1] || undefined, limit: pageSize.value })
    if (seq !== generation) return
    items.value = page.items
    cursor.value = page.nextCursor; failed.value = false
    // A refreshed boundary invalidates forward cursors, while previous pages stay reachable.
    if (pageCursors[requestedPage] !== page.nextCursor) pageCursors = pageCursors.slice(0, requestedPage)
    if (page.nextCursor) pageCursors[requestedPage] = page.nextCursor
    if (!quiet) { loading.value = false; await nextTick(); if (seq === generation && scrollEl.value) scrollEl.value.scrollTop = 0 }
  } catch { if (seq === generation) failed.value = true }
  finally { if (seq === generation) loading.value = false }
}
function filter(field: "state" | "kind", value: unknown) { void router.replace({ query: { ...route.query, [field]: String(value) === "all" ? undefined : String(value), pages: undefined, scroll: undefined } }) }
function changePageSize(value: unknown) {
  if (!pageSizes.includes(Number(value) as typeof pageSizes[number])) return
  void router.replace({ query: { ...route.query, pageSize: String(value), pages: undefined, scroll: undefined } })
}
function changePage(next: number) {
  if (loading.value || next < 1 || !pageCursors[next - 1] && next !== 1) return
  pageNumber.value = next
  void load()
}
watch([state, kind, pageSize], () => { pageNumber.value = 1; pageCursors = [""]; cursor.value = ""; void load() }, { immediate: true })
// Refresh only the visible page, preserving its cursor and scroll position.
watch(center.revision, () => { if (!loading.value) void load(true) })
onBeforeUnmount(() => generation++)
</script>
<template>
  <div ref="scrollEl" class="h-full min-h-0 shell-scroll page-scroll-inset overflow-y-auto" data-task-center>
    <div class="mx-auto flex max-w-6xl flex-col gap-6 px-1 py-3 sm:px-4 sm:py-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('tasks.title') }}</h1>
        <MovieTransferDialog v-if="webTransfers && canManagePaths" />
      </div>
      <Alert v-if="failed || !center.connected.value"><AlertDescription class="flex flex-wrap items-center justify-between gap-3"><span>{{ items.length ? t('tasks.stale', { time: taskDate(center.updatedAt.value) }) : t('tasks.loadFailed') }}</span><Button variant="outline" size="sm" @click="load()"><RefreshCw data-icon="inline-start" />{{ t('tasks.reload') }}</Button></AlertDescription></Alert>
      <div class="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-4">
        <Tabs class="min-w-0 max-w-full" :model-value="state" @update:model-value="filter('state', $event)">
          <TabsList class="h-auto max-w-full flex-wrap border bg-(--glass-control) shadow-control" :aria-label="t('tasks.statusFilter')">
            <TabsTrigger
              v-for="tab in ['all', 'active', 'attention', 'history']"
              :key="tab"
              :value="tab"
              class="h-11 min-w-11 px-2 sm:h-8 sm:px-4 data-[state=active]:border-primary/20 data-[state=active]:bg-(--glass-selection) data-[state=active]:text-(color:--glass-selected-ink) data-[state=active]:shadow-control forced-colors:data-[state=active]:underline"
            >
              {{ t(`tasks.filters.${tab}`) }}
            </TabsTrigger>
          </TabsList>
        </Tabs>
        <Select :model-value="kind" @update:model-value="filter('kind', $event)"><SelectTrigger class="min-h-11 w-40 rounded-full sm:min-h-9" :aria-label="t('tasks.typeFilter')"><SelectValue /></SelectTrigger><SelectContent><SelectGroup><SelectItem v-for="type in ['all','subtitle','organize']" :key="type" :value="type">{{ t(`tasks.kinds.${type}`) }}</SelectItem></SelectGroup></SelectContent></Select>
      </div>
      <div v-if="loading" class="flex flex-col gap-3" role="status" :aria-label="t('tasks.loading')"><Skeleton v-for="i in 3" :key="i" class="h-24 w-full rounded-3xl bg-(--glass-reading) shadow-card" /></div>
      <MediaEmptyState v-else-if="!items.length && !failed" :title="t('tasks.empty')" :description="t(state === 'all' && kind === 'all' ? 'tasks.emptyDescription' : 'tasks.noMatch')"><Button v-if="state !== 'all' || kind !== 'all'" variant="outline" @click="router.replace({ query: {} })">{{ t('tasks.clearFilters') }}</Button><Button v-else as-child variant="outline"><RouterLink to="/library">{{ t('tasks.library') }}</RouterLink></Button></MediaEmptyState>
      <section v-for="group in groups" v-else :key="group.key" class="flex flex-col gap-3">
        <h2 class="text-xs font-medium text-muted-foreground">{{ t(`tasks.groups.${group.key}`) }} · {{ group.items.length }}</h2>
        <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border glass-card">
          <button v-for="task in group.items" :key="task.key" type="button" aria-haspopup="dialog" @click="openDetails(task.key, $event)" class="grid w-full min-w-0 text-left grid-cols-[2.5rem_minmax(0,1fr)_1rem] items-center gap-3 px-4 py-5 transition-colors hover:bg-(--glass-selection) focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring lg:grid-cols-[2.5rem_minmax(0,1fr)_minmax(12rem,30%)_1rem]" :aria-label="`${taskTitle(task)} · ${taskSubject(task)}`">
            <TaskKindIcon :kind="task.kind" class="size-10" />
            <div class="min-w-0"><div class="flex flex-wrap items-center gap-2"><h3 class="text-sm font-medium">{{ taskTitle(task) }}</h3><TaskStatusBadge :state="task.state" /></div><p class="mt-1.5 break-words text-xs text-muted-foreground">{{ taskSubject(task) }}</p></div>
            <div class="col-start-2 min-w-0 text-xs lg:col-auto"><div class="flex flex-wrap justify-between gap-2"><span>{{ taskStage(task) }}</span><span v-if="taskActive(task) && task.total > 0" class="tabular-nums">{{ task.completed }} / {{ task.total }} {{ t(`tasks.units.${task.unit}`) }}</span></div><Progress v-if="taskActive(task) && task.total > 0" :model-value="taskPercent(task)" class="task-progress my-2 h-1.5" :aria-label="taskStage(task)" /><p class="mt-1 text-xs text-muted-foreground">{{ taskDate(task.updatedAt) }}</p></div>
            <ChevronRight class="col-start-3 row-start-1 size-4 text-muted-foreground lg:col-auto lg:row-auto" aria-hidden="true" />
          </button>
        </div>
      </section>
      <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4" data-task-pagination>
        <div class="flex items-center gap-2">
          <span id="task-page-size-label" class="text-sm text-muted-foreground">{{ t('tasks.pageSize') }}</span>
          <Select :model-value="String(pageSize)" @update:model-value="changePageSize"><SelectTrigger class="min-h-11 w-24 sm:min-h-9" aria-labelledby="task-page-size-label" data-task-page-size><SelectValue /></SelectTrigger><SelectContent><SelectGroup><SelectItem v-for="size in pageSizes" :key="size" :value="String(size)">{{ size }}</SelectItem></SelectGroup></SelectContent></Select>
        </div>
        <nav class="flex items-center gap-3" :aria-label="t('tasks.pagination')">
          <Button variant="outline" size="sm" class="min-h-11 sm:min-h-9" data-task-previous :disabled="loading || pageNumber === 1" @click="changePage(pageNumber - 1)">{{ t('tasks.previousPage') }}</Button>
          <span class="text-sm tabular-nums text-muted-foreground" aria-live="polite">{{ t('tasks.currentPage', { page: pageNumber }) }}</span>
          <Button variant="outline" size="sm" class="min-h-11 sm:min-h-9" data-task-next :disabled="loading || failed || !cursor" @click="changePage(pageNumber + 1)">{{ t('tasks.nextPage') }}</Button>
        </nav>
      </div>
    </div>
    <TaskDetailDialog v-model:open="detailOpen" :task-key="selectedTaskKey" @close-auto-focus="restoreDetailFocus" />
  </div>
</template>
