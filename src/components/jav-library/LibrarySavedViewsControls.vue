<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue"
import { createReusableTemplate, useMediaQuery } from "@vueuse/core"
import { useI18n } from "vue-i18n"
import { useRoute, useRouter } from "vue-router"
import {
  ArrowLeft,
  ArrowUpDown,
  Bookmark,
  Building2,
  Check,
  ChevronRight,
  Filter,
  Layers,
  ListChecks,
  LoaderCircle,
  Pencil,
  RefreshCw,
  Save,
  Tags,
  Trash2,
  User,
  X,
} from "lucide-vue-next"
import type { SavedViewDTO, SavedViewFiltersV1 } from "@/api/types"
import LibraryFilterChips, { type FilterChip } from "@/components/jav-library/LibraryFilterChips.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Separator } from "@/components/ui/separator"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import LibraryFacetPickerPanel from "@/components/jav-library/LibraryFacetPickerPanel.vue"
import LibraryTagFilterControl from "@/components/jav-library/LibraryTagFilterControl.vue"
import SavedViewCreateForm from "@/components/jav-library/SavedViewCreateForm.vue"
import { pushAppToast } from "@/composables/use-app-toast"
import {
  aggregateMetadataTagCounts,
  aggregateNamedCounts,
  aggregateUserTagCounts,
} from "@/lib/library-stats"
import type { LibraryFilterResult } from "@/lib/library-saved-view-filter"
import { summarizeMovieQuery, summarizeSavedViewFilters } from "@/lib/saved-view-summary"
import {
  buildSavedViewFiltersV1,
  buildSavedViewRouteTarget,
  getDefaultLibrarySort,
  getLibraryActorExactFilters,
  getLibraryAddedWithinDaysQuery,
  getLibraryCatalogQuery,
  getLibraryPlayStateQuery,
  getLibraryResolutionQuery,
  getLibraryRuntimeQuery,
  getLibrarySearchQuery,
  getLibrarySortQuery,
  getLibraryStudioExactFilters,
  getLibraryTagExactFilters,
  getLibraryUnratedQuery,
  getLibraryUserRatingQuery,
  getLibraryYearQuery,
  isSeriesOnlyLibraryQuery,
  mergeLibraryQuery,
  normalizeLibrarySortFilter,
  parseLibraryTagFilterText,
  resolveLibraryMode,
  serializeLibraryTagFilters,
} from "@/lib/library-query"
import { movieCodeSeries, seriesFromSearch } from "@/lib/movie-search"
import { librarySortKeys, libraryTabFromSortKey } from "@/lib/movie-sort"
import { useLibraryService } from "@/services/library-service"
import { useMobileHeaderOverflow, useMobileHeaderOverflowItems } from "@/composables/use-mobile-header-overflow"

const props = defineProps<{
  filterResult: LibraryFilterResult
  onEnterBatchMode?: () => void
}>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const libraryService = useLibraryService()
const { isMobileHeader } = useMobileHeaderOverflow()

const busy = ref(false)
const savedViewsMenuOpen = ref(false)
const createPanelOpen = ref(false)
const createNameDraft = ref("")
const createFormRef = ref<InstanceType<typeof SavedViewCreateForm> | null>(null)
const savedViewsTriggerRef = ref<{ $el?: HTMLElement } | null>(null)
const wideEnough = useMediaQuery("(min-width: 640px)")
/** 横屏手机仍使用独立命名窗，避免并排弹层超出安全区。 */
const canShowCreateSubmenu = computed(() => wideEnough.value && !isMobileHeader.value)
const mobileBookmark = ref<SavedViewDTO | null>(null)
const [DefineBookmarkActions, BookmarkActions] = createReusableTemplate<{ item: SavedViewDTO }>()

// 重新打开或切换到平板布局时回到书签列表。
watch([savedViewsMenuOpen, isMobileHeader], () => {
  mobileBookmark.value = null
})
const createDialogOpen = ref(false)
const renameDialogOpen = ref(false)
const deleteDialogOpen = ref(false)
const renameTarget = ref<SavedViewDTO | null>(null)
const deleteTarget = ref<SavedViewDTO | null>(null)
const nameDraft = ref("")

const mode = computed(() => resolveLibraryMode(route))
const savedViews = computed(() => libraryService.savedViews.value)
const currentFilters = computed(() => buildSavedViewFiltersV1(mode.value, route.query))
const sort = computed(() => getLibrarySortQuery(route.query))
const playState = computed(() => getLibraryPlayStateQuery(route.query))
const userRating = computed(() => getLibraryUserRatingQuery(route.query))
const unrated = computed(() => getLibraryUnratedQuery(route.query))
const ltxCount = computed(/* 按当前筛选范围内的影片计数，每部只计一次。 */ () =>
  props.filterResult.movies.filter(/* 旧版服务缺少字段时不计入。 */ movie => movie.hasLtx).length,
)
const ltxOnly = computed(/* 路由是筛选状态的唯一来源。 */ () => route.query.ltxOnly === "1")
const resolution = computed(() => getLibraryResolutionQuery(route.query))
const addedWithinDays = computed(() => getLibraryAddedWithinDaysQuery(route.query))
const year = computed(() => getLibraryYearQuery(route.query))
const runtime = computed(() => getLibraryRuntimeQuery(route.query))
const catalog = computed(() => getLibraryCatalogQuery(route.query))
const tagFilters = computed(() => getLibraryTagExactFilters(route.query))
const tagCount = computed(/* 系统标签和普通标签共用一个入口。 */ () => tagFilters.value.length + Number(ltxOnly.value))
const actorFilters = computed(() => getLibraryActorExactFilters(route.query))
const studioFilters = computed(() => getLibraryStudioExactFilters(route.query))
const seriesFilters = computed(() => parseLibraryTagFilterText(currentFilters.value.series))
const seriesFromSpotlight = computed(() =>
  !currentFilters.value.q && Boolean(seriesFromSearch(getLibrarySearchQuery(route.query))),
)
const filterOpen = ref(false)
type LibraryFacetKind = "tag" | "actor" | "studio" | "series"
const activeFacet = ref<LibraryFacetKind | null>(null)
watch(filterOpen, (open) => {
  if (!open) activeFacet.value = null
})
const ratingSelectValue = computed(() => {
  if (unrated.value) return "unrated"
  return userRating.value === undefined ? "any" : String(userRating.value)
})
const advancedFilterCount = computed(
  () =>
    Number(playState.value !== "all") +
    Number(userRating.value !== undefined && !unrated.value) +
    Number(unrated.value) +
    Number(resolution.value !== "") +
    Number(addedWithinDays.value !== undefined) +
    Number(year.value !== "") +
    Number(runtime.value !== "") +
    Number(catalog.value !== "") +
    Number(tagCount.value > 0) +
    Number(actorFilters.value.length > 0) +
    Number(studioFilters.value.length > 0) +
    Number(seriesFilters.value.length > 0),
)
const defaultSort = computed(() => getDefaultLibrarySort(route.query))
const sortActive = computed(() => sort.value !== defaultSort.value)
const sortButtonLabel = computed(() =>
  sortActive.value
    ? t(`library.savedViewSortValue.${sort.value}`)
    : t("library.savedViewSort"),
)
const options = computed(() => props.filterResult.selectOptions())
const userTagSuggestions = computed(() =>
  aggregateUserTagCounts(props.filterResult.movies, locale.value),
)
const metadataTagSuggestions = computed(() =>
  aggregateMetadataTagCounts(props.filterResult.movies, locale.value),
)
const actorSuggestions = computed(() =>
  aggregateNamedCounts(props.filterResult.movies.flatMap((movie) => movie.actors), locale.value),
)
const studioSuggestions = computed(() =>
  aggregateNamedCounts(props.filterResult.studioMovies().map((movie) => movie.studio), locale.value),
)
const actorPickerGroups = computed(() => [
  {
    id: "actors",
    ariaKey: "detailPanel.ariaFilterActor",
    rows: actorSuggestions.value,
  },
])
const studioPickerGroups = computed(() => [
  {
    id: "studios",
    ariaKey: "detailPanel.ariaFilterStudio",
    rows: studioSuggestions.value,
  },
])

const seriesPickerGroups = computed(() => [
  {
    id: "series",
    ariaKey: "library.savedViewSeriesOption",
    rows: aggregateNamedCounts(props.filterResult.seriesMovies().map(movie => movieCodeSeries(movie.code)), locale.value),
  },
])

function facetTriggerLabel(count: number, selectedKey: string): string {
  if (count === 0) {
    return t("library.savedViewAny")
  }
  return t(selectedKey, { count })
}

function toggleFacet(kind: LibraryFacetKind) {
  activeFacet.value = activeFacet.value === kind ? null : kind
}

const canonicalFilterKey = (filters: SavedViewFiltersV1) => JSON.stringify(filters)

const activeSavedViewId = computed(() => {
  const current = canonicalFilterKey(currentFilters.value)
  return savedViews.value.find((item) => canonicalFilterKey(item.filters) === current)?.id ?? ""
})

function errorMessage(error: unknown): string {
  return error instanceof Error && error.message.trim()
    ? error.message
    : t("library.savedViewOperationFailed")
}

async function refreshSavedViews() {
  try {
    await libraryService.refreshSavedViews()
  } catch (error) {
    pushAppToast(errorMessage(error), { variant: "destructive" })
  }
}

onMounted(() => {
  void refreshSavedViews()
})

async function updateAdvancedFilters(
  patch: Partial<
    Record<
      | "playState"
      | "userRating"
      | "ltxOnly"
      | "unrated"
      | "resolution"
      | "addedWithinDays"
      | "year"
      | "runtime"
      | "catalog"
      | "tag"
      | "actor"
      | "studio"
      | "series"
      | "sort"
      | "q"
      | "tab",
      string | undefined
    >
  >,
) {
  await router.replace({
    name: mode.value,
    query: mergeLibraryQuery(route.query, {
      ...("series" in patch && seriesFromSpotlight.value ? { q: undefined } : {}),
      ...patch,
      selected: undefined,
    }),
  })
}

function selectString(value: unknown): string | undefined {
  return typeof value === "string" || typeof value === "number" ? String(value) : undefined
}

function onPlayStateChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ playState: next })
}

function onRatingChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  if (next === "any") {
    void updateAdvancedFilters({ userRating: undefined, unrated: undefined })
    return
  }
  if (next === "unrated") {
    void updateAdvancedFilters({ userRating: undefined, unrated: "1" })
    return
  }
  void updateAdvancedFilters({ userRating: next, unrated: undefined })
}

function onResolutionChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ resolution: next === "any" ? undefined : next })
}

function onAddedWindowChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ addedWithinDays: next === "any" ? undefined : next })
}

function onYearChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ year: next === "any" ? undefined : next })
}

function onRuntimeChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ runtime: next === "any" ? undefined : next })
}

function onCatalogChange(value: unknown) {
  const next = selectString(value)
  if (!next) return
  void updateAdvancedFilters({ catalog: next === "any" ? undefined : next })
}

function toggleTagFilter(tag: string) {
  const normalized = tag.trim()
  if (!normalized) {
    return
  }
  const key = normalized.toLocaleLowerCase()
  const next = tagFilters.value.filter((item) => item.toLocaleLowerCase() !== key)
  if (next.length === tagFilters.value.length) {
    next.push(normalized)
  }
  void updateAdvancedFilters({ tag: serializeLibraryTagFilters(next) })
}

function clearTagFilters() {
  void updateAdvancedFilters({ tag: undefined, ltxOnly: undefined })
}

function toggleDelimitedFilter(
  key: "actor" | "studio" | "series",
  current: readonly string[],
  value: string,
) {
  const normalized = value.trim()
  if (!normalized) {
    return
  }
  const needle = normalized.toLocaleLowerCase()
  const next = current.filter((item) => item.toLocaleLowerCase() !== needle)
  if (next.length === current.length) {
    next.push(normalized)
  }
  void updateAdvancedFilters({ [key]: serializeLibraryTagFilters(next) })
}

function toggleActorFilter(actor: string) {
  toggleDelimitedFilter("actor", actorFilters.value, actor)
}

function clearActorFilters() {
  void updateAdvancedFilters({ actor: undefined })
}

function toggleStudioFilter(studio: string) {
  toggleDelimitedFilter("studio", studioFilters.value, studio)
}

function toggleSeriesFilter(series: string) {
  toggleDelimitedFilter("series", seriesFilters.value, series)
}

function clearStudioFilters() {
  void updateAdvancedFilters({ studio: undefined })
}

function onSortChange(value: unknown) {
  const next = normalizeLibrarySortFilter(selectString(value) ?? "")
  if (!next) return
  const tab = libraryTabFromSortKey(next)
  if (tab === "none" || (tab === "all" && isSeriesOnlyLibraryQuery(route.query))) {
    void updateAdvancedFilters({ sort: next, tab: undefined })
    return
  }
  void updateAdvancedFilters({
    sort: undefined,
    tab: tab === "all" ? undefined : tab,
  })
}

function clearAdvancedFilters() {
  void updateAdvancedFilters({
    playState: undefined,
    userRating: undefined,
    unrated: undefined,
    ltxOnly: undefined,
    resolution: undefined,
    addedWithinDays: undefined,
    year: undefined,
    runtime: undefined,
    catalog: undefined,
    tag: undefined,
    actor: undefined,
    studio: undefined,
    series: undefined,
  })
}

/** 将生效的影片条件转换为顶栏中可独立清除的按钮。 */
const activeFilterChips = computed(() => {
  const chips: FilterChip[] = []
  const query = currentFilters.value.q
  if (query) {
    chips.push({
      key: "q",
      label: summarizeMovieQuery(query, t),
      clear: () => void updateAdvancedFilters({ q: undefined }),
    })
  }
  if (playState.value !== "all") {
    chips.push({
      key: "playState",
      label: t(`library.savedViewPlay.${playState.value}`),
      clear: () => void updateAdvancedFilters({ playState: undefined }),
    })
  }
  if (unrated.value) {
    chips.push({
      key: "unrated",
      label: t("library.savedViewUnrated"),
      clear: () => void updateAdvancedFilters({ unrated: undefined }),
    })
  } else if (userRating.value !== undefined) {
    chips.push({
      key: "userRating",
      label: t("library.savedViewRatingAtLeast", { value: userRating.value }),
      clear: () => void updateAdvancedFilters({ userRating: undefined }),
    })
  }
  if (ltxOnly.value) {
    chips.push({ key: "ltxOnly", label: t("ltx.systemTag"),
      clear: /* 保留其他筛选。 */ () => void updateAdvancedFilters({ ltxOnly: undefined }) })
  }
  if (resolution.value) {
    chips.push({
      key: "resolution",
      label: resolution.value.toUpperCase(),
      clear: () => void updateAdvancedFilters({ resolution: undefined }),
    })
  }
  if (addedWithinDays.value !== undefined) {
    chips.push({
      key: "addedWithinDays",
      label: t("library.savedViewAddedDays", { days: addedWithinDays.value }),
      clear: () => void updateAdvancedFilters({ addedWithinDays: undefined }),
    })
  }
  if (year.value === "unknown") {
    chips.push({
      key: "year",
      label: t("library.savedViewYearUnknown"),
      clear: () => void updateAdvancedFilters({ year: undefined }),
    })
  } else if (year.value) {
    chips.push({
      key: "year",
      label: year.value,
      clear: () => void updateAdvancedFilters({ year: undefined }),
    })
  }
  if (runtime.value) {
    chips.push({
      key: "runtime",
      label: t(`library.savedViewRuntimeValue.${runtime.value}`),
      clear: () => void updateAdvancedFilters({ runtime: undefined }),
    })
  }
  if (catalog.value) {
    chips.push({
      key: "catalog",
      label: t(`library.savedViewCatalogValue.${catalog.value}`),
      clear: () => void updateAdvancedFilters({ catalog: undefined }),
    })
  }
  if (tagFilters.value.length > 0) {
    for (const tag of tagFilters.value) {
      chips.push({
        key: `tag:${tag.toLocaleLowerCase()}`,
        label: t("library.savedViewSummaryTag", { value: tag }),
        clear: () => toggleTagFilter(tag),
      })
    }
  }
  for (const actor of actorFilters.value) {
    chips.push({
      key: `actor:${actor.toLocaleLowerCase()}`,
      label: t("library.savedViewSummaryActor", { value: actor }),
      clear: () => toggleActorFilter(actor),
    })
  }
  for (const studio of studioFilters.value) {
    chips.push({
      key: `studio:${studio.toLocaleLowerCase()}`,
      label: t("library.savedViewSummaryStudio", { value: studio }),
      clear: () => toggleStudioFilter(studio),
    })
  }
  for (const series of seriesFilters.value) {
    chips.push({
      key: seriesFromSpotlight.value ? "q" : `series:${series.toLocaleLowerCase()}`,
      label: t("library.savedViewSummarySeries", { value: series }),
      clear: () => toggleSeriesFilter(series),
    })
  }
  return chips
})

function focusCreateNameInput() {
  createFormRef.value?.focus()
}

function onCreatePanelOpenAutoFocus(event: Event) {
  event.preventDefault()
  void nextTick(() => {
    focusCreateNameInput()
  })
}

watch(createPanelOpen, (open) => {
  if (!open) return
  createNameDraft.value = ""
  void nextTick(() => {
    focusCreateNameInput()
  })
})

function openCreateDialog() {
  createNameDraft.value = ""
  savedViewsMenuOpen.value = false
  createDialogOpen.value = true
}

function closeCreate() {
  createPanelOpen.value = false
  createDialogOpen.value = false
  savedViewsMenuOpen.value = false
}

/** 让正在打开的表单自己接管焦点，关闭菜单时跳过隐藏的定位锚点。 */
function onBookmarkMenuClose(event: Event) {
  if (createDialogOpen.value || renameDialogOpen.value || deleteDialogOpen.value) event.preventDefault()
  else if (isMobileHeader.value) restoreSavedViewsFocus(event)
}

/** 手机端从更多菜单进入，返回真实可见的按钮。 */
function restoreSavedViewsFocus(event: Event) {
  event.preventDefault()
  if (isMobileHeader.value) document.querySelector<HTMLElement>("[data-shell-mobile-more-trigger]")?.focus()
  else savedViewsTriggerRef.value?.$el?.focus()
}

// Preserve a draft if the viewport changes while the user is naming a bookmark.
watch(canShowCreateSubmenu, (wide) => {
  if (!wide && createPanelOpen.value) {
    createPanelOpen.value = false
    savedViewsMenuOpen.value = false
    createDialogOpen.value = true
  }
})

function openRenameDialog(item: SavedViewDTO) {
  renameTarget.value = item
  nameDraft.value = item.name
  renameDialogOpen.value = true
}

async function submitCreate() {
  if (!createNameDraft.value.trim() || busy.value) {
    return
  }
  busy.value = true
  try {
    await libraryService.createSavedView(createNameDraft.value, currentFilters.value)
    pushAppToast(t("library.savedViewCreated"), { variant: "success" })
    closeCreate()
  } catch (error) {
    pushAppToast(errorMessage(error), { variant: "destructive" })
  } finally {
    busy.value = false
  }
}

async function submitRename() {
  if (!renameTarget.value || !nameDraft.value.trim() || busy.value) {
    return
  }
  busy.value = true
  try {
    await libraryService.updateSavedView(renameTarget.value.id, { name: nameDraft.value })
    pushAppToast(t("library.savedViewRenamed"), { variant: "success" })
    renameDialogOpen.value = false
  } catch (error) {
    pushAppToast(errorMessage(error), { variant: "destructive" })
  } finally {
    busy.value = false
  }
}

async function applySavedView(item: SavedViewDTO) {
  savedViewsMenuOpen.value = false
  await router.push(buildSavedViewRouteTarget(item.filters))
}

function onSavedViewDoubleClick(item: SavedViewDTO) {
  void applySavedView(item)
}

async function updateSavedViewFilters(item: SavedViewDTO) {
  if (busy.value) return
  busy.value = true
  try {
    await libraryService.updateSavedView(item.id, { filters: currentFilters.value })
    pushAppToast(t("library.savedViewUpdated"), { variant: "success" })
  } catch (error) {
    pushAppToast(errorMessage(error), { variant: "destructive" })
  } finally {
    busy.value = false
  }
}

function openDeleteDialog(item: SavedViewDTO) {
  deleteTarget.value = item
  deleteDialogOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value || busy.value) return
  busy.value = true
  try {
    await libraryService.deleteSavedView(deleteTarget.value.id)
    deleteDialogOpen.value = false
    pushAppToast(t("library.savedViewDeleted"), { variant: "success" })
  } catch (error) {
    pushAppToast(errorMessage(error), { variant: "destructive" })
  } finally {
    busy.value = false
  }
}

function filterSummary(filters: SavedViewFiltersV1): string {
  return summarizeSavedViewFilters(filters, (key, values) => String(t(key, values as never)))
}

useMobileHeaderOverflowItems("movie-library", () => {
  if (!isMobileHeader.value) return []
  const items = []
  if (props.onEnterBatchMode) {
    items.push({
      id: "library-batch-manage",
      label: t("library.batchManage"),
      icon: ListChecks,
      onSelect: () => props.onEnterBatchMode?.(),
    })
  }
  items.push({
    id: "library-saved-views",
    label: t("library.savedViews"),
    icon: Bookmark,
    onSelect: () => {
      setTimeout(() => {
        savedViewsMenuOpen.value = true
      }, 0)
    },
  })
  return items
})
</script>

<template>
  <DefineBookmarkActions v-slot="{ item }">
    <DropdownMenuLabel class="flex flex-col gap-1">
      <span class="truncate text-foreground">{{ item.name }}</span>
      <span class="line-clamp-2 font-normal text-muted-foreground">
        {{ filterSummary(item.filters) }}
      </span>
    </DropdownMenuLabel>
    <DropdownMenuSeparator />
    <DropdownMenuGroup>
      <DropdownMenuItem @click="applySavedView(item)">
        <Check aria-hidden="true" />
        {{ t("library.savedViewApply") }}
      </DropdownMenuItem>
      <DropdownMenuItem :disabled="busy" @click="updateSavedViewFilters(item)">
        <RefreshCw aria-hidden="true" />
        {{ t("library.savedViewUpdateFilters") }}
      </DropdownMenuItem>
      <DropdownMenuItem @click="openRenameDialog(item)">
        <Pencil aria-hidden="true" />
        {{ t("library.savedViewRename") }}
      </DropdownMenuItem>
    </DropdownMenuGroup>
    <DropdownMenuSeparator />
    <DropdownMenuGroup>
      <DropdownMenuItem variant="destructive" @click="openDeleteDialog(item)">
        <Trash2 aria-hidden="true" />
        {{ t("library.savedViewDelete") }}
      </DropdownMenuItem>
    </DropdownMenuGroup>
  </DefineBookmarkActions>
  <Teleport v-if="isMobileHeader && mode !== 'trash' && activeFilterChips.length" defer to="[data-shell-mobile-chips]">
    <LibraryFilterChips :chips="activeFilterChips" />
  </Teleport>
  <LibraryFilterChips v-else-if="!isMobileHeader && mode !== 'trash' && activeFilterChips.length" :chips="activeFilterChips" />

  <Teleport defer to="[data-shell-movie-actions]">
    <div data-library-saved-view-actions class="flex shrink-0 items-center gap-[inherit]">
    <Popover v-if="mode !== 'trash'" v-model:open="filterOpen" :modal="isMobileHeader">
      <PopoverTrigger as-child>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          class="relative size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:size-9"
          :aria-label="t('library.savedViewFilters')"
          :title="t('library.savedViewFilters')"
        >
          <Filter class="size-5" aria-hidden="true" />
          <Badge v-if="advancedFilterCount > 0" class="absolute top-0 right-0 h-4 min-w-4 px-1 py-0 text-[10px] tabular-nums">
            {{ advancedFilterCount }}
          </Badge>
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        class="max-h-[calc(100dvh-2rem)] w-auto max-w-[calc(100vw-2rem)] overflow-y-auto rounded-2xl border-border/70 p-3"
        data-mobile-sheet
        :aria-label="t('library.savedViewFiltersTitle')"
        data-library-filter-menu
      >
        <div v-if="isMobileHeader" class="sticky top-0 z-10 mb-2 flex items-center justify-between gap-2 bg-popover">
          <Button v-if="activeFacet" variant="ghost" data-filter-back @click="activeFacet = null">
            <ArrowLeft aria-hidden="true" />{{ t('library.savedViewFiltersTitle') }}
          </Button>
          <span v-else class="pl-2 text-sm font-semibold">{{ t('library.savedViewFiltersTitle') }}</span>
          <Button variant="ghost" size="icon" class="size-11 rounded-full" :aria-label="t('common.close')" @click="filterOpen = false">
            <X aria-hidden="true" />
          </Button>
        </div>
        <div class="flex flex-wrap items-start gap-3" data-library-filter-popover>
          <LibraryTagFilterControl
            v-if="activeFacet === 'tag'"
            :metadata-tags="metadataTagSuggestions"
            :user-tags="userTagSuggestions"
            :selected-tags="tagFilters"
            :ltx-count="ltxCount"
            :ltx-selected="ltxOnly"
            @toggle-ltx="updateAdvancedFilters({ ltxOnly: ltxOnly ? undefined : '1' })"
            @clear="clearTagFilters"
            @toggle-tag="toggleTagFilter"
          />
          <LibraryFacetPickerPanel
            v-else-if="activeFacet === 'actor'"
            test-id="library-actor-filter"
            :title="t('library.savedViewActor')"
            :search-label="t('library.savedViewActorSearch')"
            :empty-label="t('library.savedViewActorEmpty')"
            :selected="actorFilters"
            :groups="actorPickerGroups"
            @clear="clearActorFilters"
            @toggle="toggleActorFilter"
          />
          <LibraryFacetPickerPanel
            v-else-if="activeFacet === 'studio'"
            test-id="library-studio-filter"
            :title="t('library.savedViewStudio')"
            :search-label="t('library.savedViewStudioSearch')"
            :empty-label="t('library.savedViewStudioEmpty')"
            :selected="studioFilters"
            :groups="studioPickerGroups"
            @clear="clearStudioFilters"
            @toggle="toggleStudioFilter"
          />
          <LibraryFacetPickerPanel
            v-else-if="activeFacet === 'series'"
            test-id="library-series-filter"
            :title="t('library.savedViewSeries')"
            :search-label="t('library.savedViewSeriesSearch')"
            :empty-label="t('library.savedViewSeriesEmpty')"
            :selected="seriesFilters"
            :groups="seriesPickerGroups"
            @clear="updateAdvancedFilters({ series: undefined })"
            @toggle="toggleSeriesFilter"
          />
          <div v-show="!isMobileHeader || !activeFacet" class="flex w-[min(28rem,calc(100vw-2rem))] shrink-0 flex-col gap-4">
            <div class="flex max-h-[min(32rem,70vh)] flex-col gap-4 overflow-y-auto">
          <p v-if="!isMobileHeader" class="text-sm font-semibold text-foreground">
            {{ t("library.savedViewFiltersTitle") }}
          </p>

          <div class="grid gap-3 min-[360px]:grid-cols-2">
            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewPlayState") }}
                <Select :model-value="playState" @update:model-value="onPlayStateChange">
                  <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="all">{{ t("library.savedViewPlay.all") }}</SelectItem>
                    <SelectItem v-for="value in options.playStates" :key="value" :value="value">
                      {{ t(`library.savedViewPlay.${value}`) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewUserRating") }}
              <Select
                :model-value="ratingSelectValue"
                @update:model-value="onRatingChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-if="options.unrated" value="unrated">{{ t("library.savedViewUnrated") }}</SelectItem>
                    <SelectItem v-for="value in options.ratings" :key="value" :value="String(value)">
                      {{ t("library.savedViewRatingAtLeast", { value }) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewResolution") }}
              <Select
                :model-value="resolution || 'any'"
                @update:model-value="onResolutionChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-for="value in options.resolutions" :key="value" :value="value">
                      {{ value === "4k" ? "4K" : value }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewAddedWindow") }}
              <Select
                :model-value="addedWithinDays === undefined ? 'any' : String(addedWithinDays)"
                @update:model-value="onAddedWindowChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-for="days in options.addedWindows" :key="days" :value="String(days)">
                      {{ t("library.savedViewAddedDays", { days }) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewYear") }}
              <Select
                :model-value="year || 'any'"
                @update:model-value="onYearChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-if="options.unknownYear" value="unknown">{{ t("library.savedViewYearUnknown") }}</SelectItem>
                    <SelectItem v-for="option in options.years" :key="option" :value="String(option)">
                      {{ option }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewRuntime") }}
              <Select
                :model-value="runtime || 'any'"
                @update:model-value="onRuntimeChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-for="value in options.runtimes" :key="value" :value="value">
                      {{ t(`library.savedViewRuntimeValue.${value}`) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground min-[360px]:col-span-2">
              {{ t("library.savedViewCatalog") }}
              <Select
                :model-value="catalog || 'any'"
                @update:model-value="onCatalogChange"
              >
                <SelectTrigger class="w-full rounded-xl">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="any">{{ t("library.savedViewAny") }}</SelectItem>
                    <SelectItem v-for="value in options.catalogs" :key="value" :value="value">
                      {{ t(`library.savedViewCatalogValue.${value}`) }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground" :class="{ 'min-[360px]:col-span-2': mode === 'fc2' }">
              {{ t("library.savedViewTag") }}
              <Button
                type="button"
                size="sm"
                data-library-tag-filter-toggle
                class="h-9 w-full justify-start gap-1.5 rounded-xl"
                :variant="tagCount > 0 || activeFacet === 'tag' ? 'secondary' : 'outline'"
                :aria-label="t('library.savedViewTag')"
                :aria-pressed="tagCount > 0"
                :aria-expanded="activeFacet === 'tag'"
                @click="toggleFacet('tag')"
              >
                <Tags class="size-4 shrink-0 opacity-80" aria-hidden="true" />
                <span class="min-w-0 truncate">
                  {{ facetTriggerLabel(tagCount, "library.savedViewTagSelectedCount") }}
                </span>
              </Button>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewActor") }}
              <Button
                type="button"
                size="sm"
                data-library-actor-filter-toggle
                class="h-9 w-full justify-start gap-1.5 rounded-xl"
                :variant="actorFilters.length > 0 || activeFacet === 'actor' ? 'secondary' : 'outline'"
                :aria-label="t('library.savedViewActor')"
                :aria-pressed="actorFilters.length > 0"
                :aria-expanded="activeFacet === 'actor'"
                @click="toggleFacet('actor')"
              >
                <User class="size-4 shrink-0 opacity-80" aria-hidden="true" />
                <span class="min-w-0 truncate">
                  {{ facetTriggerLabel(actorFilters.length, "library.savedViewActorSelectedCount") }}
                </span>
              </Button>
            </label>

            <label class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewStudio") }}
              <Button
                type="button"
                size="sm"
                data-library-studio-filter-toggle
                class="h-9 w-full justify-start gap-1.5 rounded-xl"
                :variant="studioFilters.length > 0 || activeFacet === 'studio' ? 'secondary' : 'outline'"
                :aria-label="t('library.savedViewStudio')"
                :aria-pressed="studioFilters.length > 0"
                :aria-expanded="activeFacet === 'studio'"
                @click="toggleFacet('studio')"
              >
                <Building2 class="size-4 shrink-0 opacity-80" aria-hidden="true" />
                <span class="min-w-0 truncate">
                  {{ facetTriggerLabel(studioFilters.length, "library.savedViewStudioSelectedCount") }}
                </span>
              </Button>
            </label>

            <label v-if="mode !== 'fc2'" class="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
              {{ t("library.savedViewSeries") }}
              <Button
                type="button"
                size="sm"
                data-library-series-filter-toggle
                class="h-9 w-full justify-start gap-1.5 rounded-xl"
                :variant="seriesFilters.length > 0 || activeFacet === 'series' ? 'secondary' : 'outline'"
                :aria-label="t('library.savedViewSeries')"
                :aria-pressed="seriesFilters.length > 0"
                :aria-expanded="activeFacet === 'series'"
                @click="toggleFacet('series')"
              >
                <Layers class="size-4 shrink-0 opacity-80" aria-hidden="true" />
                <span class="min-w-0 truncate">
                  {{ facetTriggerLabel(seriesFilters.length, "library.savedViewSeriesSelectedCount") }}
                </span>
              </Button>
            </label>
          </div>

          <Button
            type="button"
            variant="ghost"
            size="sm"
            class="self-end"
            :disabled="advancedFilterCount === 0"
            @click="clearAdvancedFilters"
          >
            {{ t("library.savedViewClearFilters") }}
          </Button>
            </div>
          </div>
        </div>
      </PopoverContent>
    </Popover>

    <DropdownMenu v-if="mode !== 'trash'">
      <DropdownMenuTrigger as-child>
        <Button
          type="button"
          data-library-sort-toggle
          size="icon"
          variant="ghost"
          class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground aria-pressed:text-primary lg:size-9"
          :aria-label="t('library.savedViewSort')"
          :title="sortButtonLabel"
          :aria-pressed="sortActive"
        >
          <ArrowUpDown class="size-5" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        class="w-56 rounded-2xl border-border/70"
        data-mobile-sheet
        data-library-sort-menu
      >
        <DropdownMenuLabel class="font-normal text-muted-foreground">
          {{ t("library.savedViewSort") }}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem
            v-for="option in librarySortKeys"
            :key="option"
            :data-library-sort-option="option"
            @click="onSortChange(option)"
          >
            <Check v-if="sort === option" aria-hidden="true" />
            <ArrowUpDown v-else aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate">
              {{ t(`library.savedViewSortValue.${option}`) }}
            </span>
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>

    <slot v-if="!isMobileHeader" />

    <DropdownMenu v-model:open="savedViewsMenuOpen">
      <DropdownMenuTrigger as-child>
        <button
          v-if="isMobileHeader"
          type="button"
          class="sr-only"
          tabindex="-1"
          aria-hidden="true"
        />
        <Button
          v-else
          type="button"
          variant="ghost"
          data-library-saved-views-toggle
          ref="savedViewsTriggerRef"
          size="icon"
          class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:size-9"
          :aria-label="t('library.savedViews')"
          :title="t('library.savedViews')"
        >
          <Bookmark class="size-5" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        class="w-64 rounded-2xl border-border/70"
        data-mobile-sheet
        data-library-saved-views-menu
        @close-auto-focus="onBookmarkMenuClose"
      >
        <template v-if="mobileBookmark">
          <DropdownMenuItem data-bookmark-back @select.prevent="mobileBookmark = null">
            <ArrowLeft aria-hidden="true" />{{ t('library.savedViews') }}
          </DropdownMenuItem>
          <BookmarkActions :item="mobileBookmark" />
        </template>
        <DropdownMenuGroup v-if="!mobileBookmark">
          <DropdownMenuSub v-if="canShowCreateSubmenu" v-model:open="createPanelOpen">
            <DropdownMenuSubTrigger
              :disabled="savedViews.length >= 50 || busy"
              data-library-saved-view-create-trigger
            >
              <Save aria-hidden="true" />
              <span class="min-w-0 flex-1 whitespace-normal text-left leading-snug">
                {{ t("library.savedViewSaveCurrent") }}
              </span>
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent
              class="w-64 overflow-visible rounded-2xl border-border/70 p-4"
              data-library-saved-view-create-panel
              :side-offset="13"
              :align-offset="-5"
              :align-flip="false"
              @openAutoFocus="onCreatePanelOpenAutoFocus"
            >
              <SavedViewCreateForm
                ref="createFormRef"
                v-model="createNameDraft"
                :busy="busy"
                @submit="submitCreate"
                @cancel="closeCreate"
              />
            </DropdownMenuSubContent>
          </DropdownMenuSub>
          <DropdownMenuItem
            v-else
            class="min-h-11"
            :disabled="savedViews.length >= 50 || busy"
            data-library-saved-view-create-trigger
            @select="openCreateDialog"
          >
            <Save aria-hidden="true" />
            {{ t("library.savedViewSaveCurrent") }}
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator v-if="!mobileBookmark" />
        <DropdownMenuLabel v-if="!mobileBookmark && savedViews.length === 0" class="font-normal text-muted-foreground">
          {{ t("library.savedViewEmpty") }}
        </DropdownMenuLabel>
        <DropdownMenuGroup v-else-if="isMobileHeader && !mobileBookmark">
          <DropdownMenuItem v-for="item in savedViews" :key="item.id" :data-library-saved-view-item="item.id" @select.prevent="mobileBookmark = item">
            <Check v-if="activeSavedViewId === item.id" aria-hidden="true" />
            <Bookmark v-else aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate">{{ item.name }}</span>
            <ChevronRight aria-hidden="true" />
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuGroup v-else-if="!isMobileHeader">
          <DropdownMenuSub v-for="item in savedViews" :key="item.id">
            <DropdownMenuSubTrigger
              :data-library-saved-view-item="item.id"
              @dblclick.prevent.stop="onSavedViewDoubleClick(item)"
            >
              <Check v-if="activeSavedViewId === item.id" aria-hidden="true" />
              <Bookmark v-else aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ item.name }}</span>
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent class="w-60 rounded-2xl border-border/70" data-library-saved-view-item-menu>
              <BookmarkActions :item="item" />
            </DropdownMenuSubContent>
          </DropdownMenuSub>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
    </div>
    <Separator v-if="!isMobileHeader" orientation="vertical" class="bg-foreground/20 data-[orientation=vertical]:h-5" />
  </Teleport>

  <Dialog v-model:open="createDialogOpen">
    <DialogContent
      class="max-h-[calc(100dvh-2rem)] overflow-y-auto rounded-2xl p-4 sm:max-w-sm"
      data-library-saved-view-create-dialog
      :aria-describedby="undefined"
      :show-close-button="false"
      @close-auto-focus="restoreSavedViewsFocus"
    >
      <DialogHeader class="flex-row items-center justify-between gap-2 text-left">
        <DialogTitle>{{ t("library.savedViewSaveCurrent") }}</DialogTitle>
        <DialogClose as-child>
          <Button type="button" variant="ghost" size="icon" class="size-11 shrink-0 rounded-full" :aria-label="t('common.cancel')">
            <X aria-hidden="true" />
          </Button>
        </DialogClose>
      </DialogHeader>
      <SavedViewCreateForm
        v-if="createDialogOpen"
        v-model="createNameDraft"
        :busy="busy"
        @submit="submitCreate"
        @cancel="closeCreate"
      />
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="renameDialogOpen">
    <DialogContent class="sm:max-w-md">
      <DialogHeader>
        <DialogTitle>
          {{ t("library.savedViewRenameTitle") }}
        </DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.savedViewRenameDescription") }}
        </DialogDescription>
      </DialogHeader>
      <label class="flex flex-col gap-2 text-sm font-medium text-foreground">
        {{ t("library.savedViewName") }}
        <Input
          v-model="nameDraft"
          maxlength="40"
          autocomplete="off"
          :placeholder="t('library.savedViewNamePlaceholder')"
          @keydown.enter.prevent="submitRename"
        />
      </label>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" :disabled="busy">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button type="button" :disabled="busy || !nameDraft.trim()" @click="submitRename">
          <LoaderCircle v-if="busy" data-icon="inline-start" class="animate-spin" aria-hidden="true" />
          {{ t("library.savedViewRename") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="deleteDialogOpen">
    <DialogContent class="sm:max-w-md">
      <DialogHeader>
        <DialogTitle>{{ t("library.savedViewDeleteTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.savedViewDeleteDescription", { name: deleteTarget?.name ?? "" }) }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" :disabled="busy">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button type="button" variant="destructive" :disabled="busy" @click="confirmDelete">
          <LoaderCircle v-if="busy" data-icon="inline-start" class="animate-spin" aria-hidden="true" />
          {{ t("library.savedViewDelete") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
