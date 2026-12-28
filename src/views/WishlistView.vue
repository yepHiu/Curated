<script setup lang="ts">
import { useReferenceSelection } from "@/composables/use-reference-selection"
import { pushAppToast } from "@/composables/use-app-toast"
import LibraryBatchToggle from "@/components/jav-library/LibraryBatchToggle.vue"
import LibraryBatchActions from "@/components/jav-library/LibraryBatchActions.vue"
import BatchActionLayout from "@/components/jav-library/BatchActionLayout.vue"
import ReferenceBatchActionBar from "@/components/jav-library/ReferenceBatchActionBar.vue"
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import { usePageToolbar } from "@/composables/use-page-toolbar"
import { useI18n } from "vue-i18n"
import { Filter } from "lucide-vue-next"
import { useLibraryService } from "@/services/library-service"
import type { WishlistPage } from "@/domain/wishlist/types"
import WishlistGrid from "@/components/jav-library/wishlist/WishlistGrid.vue"
import WishlistPluginStatus from "@/components/jav-library/wishlist/WishlistPluginStatus.vue"
import { buildMovieGridChunkStyle } from "@/lib/movie-grid-template"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
const toolbarStyle = usePageToolbar("toolbar")
const { t } = useI18n()
const route = useRoute(), router = useRouter(), service = useLibraryService().wishlist
const page = ref<WishlistPage>({ items: [], total: 0, pendingCount: 0 })
const loading = ref(true), error = ref(false)
const visibleIds = computed(() => page.value.items.map(item => item.id))
const { batch, selected, toggle, selectVisible, clear, exit, copy } = useReferenceSelection("wishlist", visibleIds, () => {
  pushAppToast(t("references.max", { max: 100 }), { variant: "warning" })
})
// Match the server cursor (created_at DESC, id DESC) without keeping other pages in memory.
const positions = new Map<string, string>()
watch(selected, ids => {
  for (const id of positions.keys()) if (!ids.has(id)) positions.delete(id)
  for (const item of page.value.items) if (ids.has(item.id)) positions.set(item.id, item.createdAt)
}, { flush: "sync" })
function copyWishlist() {
  copy([...positions.keys()].sort((a, b) => {
    const left = positions.get(a)!, right = positions.get(b)!
    if (left === right) return a === b ? 0 : a < b ? 1 : -1
    return left < right ? 1 : -1
  }))
}
const gridStyle = buildMovieGridChunkStyle({ minTrackWidth: "var(--movie-grid-min-track)", gap: "var(--movie-grid-gap)" })
const status = computed(() => { /* 从 URL 保留用户筛选。 */ return String(route.query.status ?? "pending") })
const hasOtherItems = ref(false)
const hasConstraints = computed(() => Boolean(String(route.query.q ?? "").trim() || route.query.cursor ||
  (status.value !== "all" && (status.value !== "pending" || hasOtherItems.value))))
/** Return to the entire wishlist so items in other states are visible too. */
function clearFilters() {
  void router.replace({ query: { ...route.query, q: undefined, cursor: undefined, status: "all" } })
}
let alive = true
let generation = 0, timer: ReturnType<typeof setTimeout> | undefined
/** 加载当前页，丢弃旧筛选的迟到响应。 */
async function load(quiet = false) {
  const current = ++generation
  if (!quiet) loading.value = true
  try {
    const result = await service.list({ status: status.value, q: String(route.query.q ?? ""), cursor: String(route.query.cursor ?? ""), limit: 60 })
    if (current !== generation) return
    // An empty default tab may still have completed wishes. Check before calling the collection empty.
    let otherItems = false
    if (!result.items.length && status.value === "pending" && !String(route.query.q ?? "").trim() && !route.query.cursor) {
      const all = await service.list({ status: "all", limit: 1 })
      otherItems = all.total > 0
    }
    if (current !== generation) return
    hasOtherItems.value = otherItems
    page.value = result; error.value = false
  } catch { if (current === generation) error.value = true }
  finally { if (current === generation) loading.value = false }
}
/** 页面在前台且仍有工作时轮询，避免后台页面持续请求。 */
async function poll() { if (!document.hidden && page.value.items.some((item) => { /* 仅处理中的条目需要轮询。 */ return ["queued", "running"].includes(item.enrichmentState) })) await load(true); if (alive) timer = setTimeout(poll, 6000) }
/** 筛选或搜索改变后从第一页重新查询。 */
function setFilter(value: unknown) { if (typeof value === "string" && value) void router.replace({ query: { ...route.query, status: value, cursor: undefined } }) }
/** 打开详情并记住返回目标与当前行。 */
function open(id: string) { void router.push({ name: "wishlist-detail", params: { id }, query: { back: route.fullPath } }) }
/** 切换游标分页，不累积整个库的图像。 */
function nextPage() { void router.push({ query: { ...route.query, cursor: page.value.nextCursor } }) }
/** 页面恢复前台时重新同步入库状态。 */
function visible() { if (!document.hidden) void load(true) }
watch([status, () => route.query.q], clear)
watch(() => route.fullPath, () => { /* 路由筛选控制唯一加载入口。 */ void load() }, { immediate: true })
onMounted(() => { /* 注册前台刷新和轮询。 */ timer = setTimeout(poll, 6000); document.addEventListener("visibilitychange", visible) })
onBeforeUnmount(() => { /* 卸载后禁止迟到写入或重新排队。 */ alive = false; generation++; clearTimeout(timer); document.removeEventListener("visibilitychange", visible) })
</script>
<template>
  <BatchActionLayout>
  <section data-page-overlay="wishlist" class="flex h-full min-h-0 min-w-0 flex-1 flex-col gap-3">
    <h1 class="sr-only">{{ t('wishlist.title') }}</h1>
    <div ref="toolbar" data-page-toolbar class="flex min-w-0 flex-wrap items-center justify-between gap-3">
      <WishlistPluginStatus />
      <div class="flex min-w-0 flex-1 flex-wrap items-center justify-end gap-1.5">
        <LibraryBatchActions v-if="batch" :select-visible-disabled="loading || error" @select-visible="selectVisible" @exit="exit" />
        <LibraryBatchToggle v-else-if="page.items.length" @click="batch = true" />
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="outline" class="min-h-11 shrink-0 rounded-full px-3 lg:min-h-8" :aria-label="t('wishlist.filter')">
              <Filter data-icon="inline-start" aria-hidden="true" />
              {{ t(`wishlist.filters.${status}`) }}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="rounded-2xl border-border/70">
            <DropdownMenuRadioGroup :model-value="status" @update:model-value="setFilter">
              <DropdownMenuRadioItem v-for="filter in ['pending', 'in_library', 'completed', 'all']" :key="filter" :value="filter" class="min-h-11 lg:min-h-8">
                {{ t(`wishlist.filters.${filter}`) }}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
    <div v-if="loading" class="grid min-h-0 overflow-hidden pr-2" :style="gridStyle" :aria-label="t('common.loading')">
      <Skeleton v-for="n in 12" :key="n" class="aspect-[2/3] w-full max-w-[var(--movie-card-max-width)] justify-self-center rounded-[1.2rem]" />
    </div>
    <div v-else-if="error" role="alert" class="flex flex-wrap items-center gap-3">
      <p>{{ t('wishlist.loadFailed') }}</p>
      <Button variant="outline" class="min-h-11 rounded-full lg:min-h-8" @click="load()">{{ t('wishlist.reload') }}</Button>
    </div>
    <MediaEmptyState v-else-if="!page.items.length" :filtered="hasConstraints" :description="t('wishlist.emptyHint')">
      <template v-if="hasConstraints" #default>
        <Button variant="outline" class="min-h-11 rounded-full sm:min-h-8" @click="clearFilters">{{ t('bookBrowser.clearFilters') }}</Button>
      </template>
    </MediaEmptyState>
    <div v-else data-page-results class="min-h-0 flex-1" :style="toolbarStyle">
      <WishlistGrid :key="route.fullPath" :items="page.items" :scroll-preserve-key="route.fullPath" :batch="batch" :selected="selected" @toggle="toggle" @open="open" />
    </div>
    <div class="mt-auto mb-[var(--batch-inset,0px)] flex flex-wrap items-center justify-end gap-2">
      <span class="text-xs text-muted-foreground">{{ t('wishlist.total', { count: page.total }) }}</span>
      <Button v-if="route.query.cursor" variant="outline" class="min-h-11 rounded-full lg:min-h-8" @click="router.replace({ query: { ...route.query, cursor: undefined } })">{{ t('wishlist.firstPage') }}</Button>
      <Button v-if="page.nextCursor" variant="outline" class="min-h-11 rounded-full lg:min-h-8" @click="nextPage">{{ t('wishlist.next') }}</Button>
    </div>
  </section>
    <template v-if="batch" #toolbar>
      <ReferenceBatchActionBar :count="selected.size" :busy="loading || error" @clear="clear" @copy="copyWishlist" />
    </template>
  </BatchActionLayout>
</template>
