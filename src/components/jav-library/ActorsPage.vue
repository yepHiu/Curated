<script setup lang="ts">
import { useReferenceSelection } from "@/composables/use-reference-selection"
import { pushAppToast } from "@/composables/use-app-toast"
import LibraryBatchToggle from "@/components/jav-library/LibraryBatchToggle.vue"
import LibraryBatchActions from "@/components/jav-library/LibraryBatchActions.vue"
import BatchActionLayout from "@/components/jav-library/BatchActionLayout.vue"
import ReferenceBatchActionBar from "@/components/jav-library/ReferenceBatchActionBar.vue"
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Tags, ArrowUpDown, Check, LayoutGrid, List, ListChecks, X, CheckSquare } from "lucide-vue-next"
import { useRoute, useRouter } from "vue-router"
import type { ActorListItemDTO } from "@/api/types"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Separator } from "@/components/ui/separator"
import LibraryFilterChips from "./LibraryFilterChips.vue"
import LibraryFacetPickerPanel from "./LibraryFacetPickerPanel.vue"
import { Popover, PopoverTrigger, PopoverContent } from "@/components/ui/popover"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import ActorLibraryCard from "@/components/jav-library/ActorLibraryCard.vue"
import { useLibraryScrollPreserve } from "@/composables/use-library-scroll-preserve"
import { useMobileHeaderOverflow, useMobileHeaderOverflowItems } from "@/composables/use-mobile-header-overflow"
import { getActorsSearchQuery } from "@/lib/actors-route-query"
import { useLibraryService } from "@/services/library-service"

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const libraryService = useLibraryService()
const { isMobileHeader } = useMobileHeaderOverflow()

const PAGE_SIZE = 48

const actors = shallowRef<ActorListItemDTO[]>([])
const visibleIds = computed(() => actors.value.flatMap(a => a.actorId ? [a.actorId] : []))
const { batch, selected, toggle, selectVisible, clear, exit, copy } = useReferenceSelection("actor", visibleIds, () => {
  pushAppToast(t("references.max", { max: 100 }), { variant: "warning" })
})
const total = ref(0)
const loading = ref(false)
const loadingMore = ref(false)
const loadError = ref("")
const scrollRoot = ref<HTMLElement | null>(null)
const loadMoreSentinel = ref<HTMLElement | null>(null)
let loadMoreObserver: IntersectionObserver | null = null

const layouts = [
  { value: "wall", icon: LayoutGrid, label: "actors.portraitWall" },
  { value: "compact", icon: List, label: "actors.compactDirectory" },
] as const
const layout = computed(() => route.query.actorView === "compact" ? "compact" : "wall")
const sort = computed(() => route.query.actorSort === "name" ? "name" : "movieCount")
const sortLabel = computed(() => t(sort.value === "name" ? "actors.sortName" : "actors.sortMovieCount"))
const search = computed(() => getActorsSearchQuery(route.query).trim())

const tags = computed(() => {
  const raw = route.query.actorTag
  return [...new Set((Array.isArray(raw) ? raw : [raw]).flatMap(tag => tag?.trim() ? [tag.trim()] : []))]
})
const tagKey = computed(() => JSON.stringify(tags.value))
const tagOptions = ref<{ name: string; count: number }[]>([])
const tagStatus = ref("")
const chips = computed(() => tags.value.map(tag => ({ key: tag, label: tag, clear: () => toggleTag(tag) })))
function applyTags(values: string[]) {
  void router.replace({ query: { ...route.query, actorTag: values.length ? values : undefined } })
}
function applyCardTag(tag: string) {
  if (!tags.value.includes(tag)) applyTags([...tags.value, tag])
}
function toggleTag(tag: string) {
  applyTags(tags.value.includes(tag) ? tags.value.filter(v => v !== tag) : [...tags.value, tag])
}
async function loadOptions(open: boolean) {
  if (!open) return
  tagStatus.value = t("common.loading")
  try {
    tagOptions.value = await libraryService.actorTagOptions()
    tagStatus.value = ""
  } catch {
    tagStatus.value = t("actors.loadError")
  }
}

function updateOptions(patch: { actorView?: "compact" | undefined; actorSort?: "name" | undefined }) {
  void router.replace({ query: { ...route.query, ...patch } })
}

useMobileHeaderOverflowItems("actors", () => {
  if (!isMobileHeader.value) return []
  const actions = batch.value ? [
    { id: "actors-all", label: t("library.batchSelectVisible"), icon: CheckSquare, onSelect: selectVisible },
    { id: "actors-exit", label: t("library.batchExitToolbar"), icon: X, onSelect: exit },
  ] : visibleIds.value.length ? [
    { id: "actors-batch", label: t("library.batchManage"), icon: ListChecks, onSelect: () => { batch.value = true } },
  ] : []
  return [...actions, ...layouts.map((option) => ({
    id: `actors-layout-${option.value}`,
    label: t(option.label),
    icon: option.icon,
    active: layout.value === option.value,
    onSelect: () => updateOptions({ actorView: option.value === "compact" ? "compact" : undefined }),
  }))]
})

useLibraryScrollPreserve({
  scrollElRef: scrollRoot,
  preserveKey: computed(() => `actors:${tagKey.value}:${layout.value}:${sort.value}:${search.value}`),
})

// Discard any in-flight page from a previous search or sort, including its loading state.
let revision = 0
async function fetchPage(offset: number) {
  const request = revision
  const busy = offset === 0 ? loading : loadingMore
  busy.value = true
  loadError.value = ""
  try {
    const res = await libraryService.listActors({
      ...(tags.value.length ? { actorTags: tags.value } : {}),
      q: search.value || undefined,
      sort: sort.value,
      limit: PAGE_SIZE,
      offset,
    })
    if (request !== revision) return
    total.value = res.total
    actors.value = offset ? [...actors.value, ...res.actors] : res.actors
  } catch (e) {
    if (request !== revision) return
    loadError.value = e instanceof Error ? e.message : t("actors.loadError")
  } finally {
    if (request === revision) {
      busy.value = false
      await nextTick()
      maybeAutoLoadMore()
    }
  }
}

watch([search, sort, tagKey], () => {
  revision++
  clear()
  actors.value = []
  total.value = 0
  loadingMore.value = false
  void fetchPage(0)
}, { immediate: true })

watch(layout, () => maybeAutoLoadMore(), { flush: "post" })

const hasMore = computed(() => actors.value.length < total.value)

function isLoadMoreSentinelNearViewport() {
  const target = loadMoreSentinel.value
  if (!target) {
    return false
  }
  const margin = 480
  const targetRect = target.getBoundingClientRect()
  const root = scrollRoot.value
  if (!root) {
    return targetRect.top <= window.innerHeight + margin && targetRect.bottom >= -margin
  }
  const rootRect = root.getBoundingClientRect()
  return targetRect.top <= rootRect.bottom + margin && targetRect.bottom >= rootRect.top - margin
}

function maybeAutoLoadMore() {
  if (!hasMore.value || loading.value || loadingMore.value || loadError.value) {
    return
  }
  if (isLoadMoreSentinelNearViewport()) {
    void fetchPage(actors.value.length)
  }
}

function observeLoadMoreSentinel() {
  loadMoreObserver?.disconnect()
  loadMoreObserver = null

  const target = loadMoreSentinel.value
  if (!target || typeof IntersectionObserver === "undefined") {
    return
  }

  loadMoreObserver = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        maybeAutoLoadMore()
      }
    },
    {
      root: scrollRoot.value,
      rootMargin: "480px 0px",
      threshold: 0,
    },
  )
  loadMoreObserver.observe(target)
}

watch([scrollRoot, loadMoreSentinel], observeLoadMoreSentinel, { flush: "post" })

onBeforeUnmount(() => {
  revision++
  loadMoreObserver?.disconnect()
  loadMoreObserver = null
})
</script>

<template>
  <BatchActionLayout>
  <div
    ref="scrollRoot"
    data-actors-page
    class="shell-scroll page-scroll h-full min-h-0 overflow-y-auto px-5 py-[var(--app-page-py)] sm:px-8 lg:px-10 lg:py-[var(--app-page-py-lg)] xl:px-12"
    @scroll.passive="maybeAutoLoadMore"
  >
    <h1 class="sr-only">{{ t("actors.title") }}</h1>
    <Teleport defer to="[data-shell-actor-actions]">
      <div data-actor-actions class="flex shrink-0 items-center gap-[inherit]">
        <template v-if="!isMobileHeader">
          <LibraryBatchActions v-if="batch" @select-visible="selectVisible" @exit="exit" />
          <LibraryBatchToggle v-else-if="visibleIds.length" @click="batch = true" />
        </template>
        <Popover @update:open="loadOptions">
          <PopoverTrigger as-child>
            <Button data-actor-tag-filter size="icon" variant="ghost" class="size-11 rounded-2xl text-muted-foreground aria-pressed:text-primary lg:size-9"
              :title="t('actors.actorTagLabel')" :aria-label="t('actors.actorTagLabel')" :aria-pressed="tags.length > 0">
              <Tags class="size-5" aria-hidden="true" />
            </Button>
          </PopoverTrigger>
          <PopoverContent align="end" class="w-auto p-0" data-mobile-sheet>
            <LibraryFacetPickerPanel test-id="actor-tags" case-sensitive :selected="tags" :title="t('actors.curation.filter')"
              :groups="[{ id: 'actor', rows: tagOptions }]" :search-label="t('actors.actorTagPlaceholder')"
              :empty-label="tagStatus || t('actors.curation.empty')" @clear="applyTags([])" @toggle="toggleTag" />
          </PopoverContent>
        </Popover>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              data-actor-sort-toggle
              class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground aria-pressed:text-primary lg:size-9"
              :aria-label="t('actors.sortLabel')"
              :title="sortLabel"
              :aria-pressed="sort !== 'movieCount'"
            >
              <ArrowUpDown class="size-5" aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent data-mobile-sheet align="end" class="w-48 rounded-2xl border-border/70">
            <DropdownMenuLabel class="font-normal text-muted-foreground">
              {{ t("actors.sortLabel") }}
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuRadioGroup
              :model-value="sort"
              @update:model-value="updateOptions({ actorSort: $event === 'name' ? 'name' : undefined })"
            >
              <DropdownMenuRadioItem
                v-for="key in ['movieCount', 'name']"
                :key="key"
                :value="key"
                class="min-h-11 lg:min-h-8"
              >
                <template #indicator-icon><Check class="size-4" aria-hidden="true" /></template>
                {{ t(key === "name" ? "actors.sortName" : "actors.sortMovieCount") }}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
        <fieldset v-if="!isMobileHeader" class="flex rounded-full bg-muted/60">
          <legend class="sr-only">{{ t("actors.layout") }}</legend>
          <label
            v-for="option in layouts"
            :key="option.value"
            :title="t(option.label)"
            class="cursor-pointer"
          >
            <input
              type="radio"
              name="actor-view"
              class="peer sr-only"
              :value="option.value"
              :checked="layout === option.value"
              @change="updateOptions({ actorView: option.value === 'compact' ? 'compact' : undefined })"
            >
            <span class="flex size-11 items-center justify-center rounded-full text-muted-foreground transition-colors hover:text-foreground peer-checked:bg-accent peer-checked:text-foreground peer-focus-visible:ring-2 peer-focus-visible:ring-ring lg:size-9">
              <component :is="option.icon" class="size-5" aria-hidden="true" />
              <span class="sr-only">{{ t(option.label) }}</span>
            </span>
          </label>
        </fieldset>
      </div>
      <Separator v-if="!isMobileHeader" orientation="vertical" class="bg-foreground/20 data-[orientation=vertical]:h-5" />
    </Teleport>

    <div v-if="chips.length" class="mx-auto mb-3 flex max-w-[88rem] items-center gap-2">
      <LibraryFilterChips :chips="chips" />
      <Button variant="ghost" size="sm" @click="applyTags([])">{{ t('actors.clearTagFilter') }}</Button>
    </div>
    <div v-if="loadError || (!loading && actors.length === 0)" class="mx-auto w-full max-w-[88rem]">
      <div v-if="loadError" class="rounded-xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive">
        {{ loadError }}
      </div>
      <MediaEmptyState
        v-else
        :filtered="Boolean(search || tags.length)"
        :description="t('actors.emptyDescription')"
      />
    </div>

    <div v-else class="@container mx-auto w-full max-w-[88rem]">
      <div
        v-if="loading && actors.length === 0"
        class="flex items-center justify-center py-20 text-sm text-muted-foreground"
      >
        {{ t("actors.loading") }}
      </div>
      <template v-else>
        <span class="sr-only">{{ t("actors.total", { n: total }) }}</span>
        <div
          data-actor-grid
          :data-actor-layout="layout"
          class="grid min-w-0 pb-4"
          :class="layout === 'compact'
            ? 'grid-cols-[repeat(auto-fill,minmax(min(100%,13.25rem),1fr))] gap-x-4 gap-y-2'
            : 'grid-cols-[repeat(auto-fill,minmax(min(100%,6.25rem),1fr))] gap-x-2 gap-y-3.5 @min-[27rem]:grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))] @min-[27rem]:gap-x-3'"
        >
          <ActorLibraryCard
            v-for="a in actors"
            :key="a.name"
            :actor="a"
            :batch="batch"
            :selected="!!a.actorId && selected.has(a.actorId)"
            @toggle="toggle"
            @filter-tag="applyCardTag"
            :compact="layout === 'compact'"
          />
        </div>
        <div
          v-if="hasMore"
          ref="loadMoreSentinel"
          class="flex min-h-16 items-center justify-center py-4 text-sm text-muted-foreground"
          aria-live="polite"
        >
          <span v-if="loadingMore">{{ t("actors.loading") }}</span>
        </div>
      </template>
    </div>
  </div>
    <template v-if="batch" #toolbar>
      <ReferenceBatchActionBar :count="selected.size" @clear="clear" @copy="copy()" />
    </template>
  </BatchActionLayout>
</template>
