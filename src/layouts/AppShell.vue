<script setup lang="ts">
import { computed, onMounted, defineAsyncComponent, nextTick, onBeforeUnmount, provide, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { onClickOutside, onKeyStroke, useFullscreen, useMediaQuery, watchDebounced } from "@vueuse/core"
import { MessagesSquare, LayoutDashboard, Menu, Moon, PanelLeftClose, PanelLeftOpen, Search, Sun, X } from "lucide-vue-next"
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router"
import { moviesInBrowseCategory } from "@/lib/movie-category"
import AppSidebar from "@/components/jav-library/AppSidebar.vue"
import ImportMenu from "@/components/jav-library/ImportMenu.vue"
import DevEnvironmentBadge from "@/components/dev/DevEnvironmentBadge.vue"
import DevDebugTools from "@/components/dev/DevDebugTools.vue"
import SubtitleJobDialog from "@/components/jav-library/SubtitleJobDialog.vue"
import { useSubtitleJobs } from "@/composables/use-subtitle-jobs"
import TagOrganizationDialog from "@/components/jav-library/TagOrganizationDialog.vue"
import { useTagOrganization } from "@/composables/use-tag-organization"
import { startTaskCenterTracking, stopTaskCenterTracking } from "@/composables/use-task-center"
import ScanProgressDock from "@/components/jav-library/ScanProgressDock.vue"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Separator } from "@/components/ui/separator"
import {
  buildLibrarySearchSuggestions,
  librarySearchSuggestionsHasAny,
} from "@/lib/library-search-suggestions"
import { resolveNavigationBackLink } from "@/lib/navigation-intent"
import { patchBookLibraryQuery } from "@/lib/book-library-query"
import {
  ACTORS_SEARCH_QUERY_KEY,
  getActorsSearchQuery,
  mergeActorsQuery,
} from "@/lib/actors-route-query"
import {
  getCuratedFrameSearchQuery,
  getLibraryActorExactFilters,
  getLibrarySearchQuery,
  getLibraryStudioExactFilters,
  getLibraryTagExactFilters,
  getSelectedMovieQuery,
  isLibraryBrowseRoute,
  mergeCuratedFramesQuery,
  mergeLibraryQuery,
  resolveLibraryMode,
} from "@/lib/library-query"
import { useLibraryWatchToasts } from "@/composables/use-library-watch-toasts"
import { useLibraryStorageStatusAlerts } from "@/composables/use-library-storage-status-alerts"
import NotificationCenter from "@/components/notification-center/NotificationCenter.vue"
import { useTheme } from "@/composables/use-theme"
import { useLibraryService } from "@/services/library-service"
import { useExperimentalAgent } from "@/lib/experimental-agent"
import { useAgentWindow } from "@/composables/use-agent-window"
import { useAIGovernanceSync } from "@/composables/use-ai-governance-sync"
import { openLibraryFromHomeKey } from "@/lib/home-library-navigation"
import { providePlaybackHost } from "@/composables/use-playback-host"
import { clearLibraryScrollSnapshot } from "@/composables/use-library-scroll-preserve"

/** 实验性 Agent Window：懒加载，不进首屏 bundle（开关默认关闭时零成本） */
const AgentWindowPanel = defineAsyncComponent(
  () => import("@/components/agent-window/AgentWindow.vue"),
)

const { enabled: agentEnabled } = useExperimentalAgent()
const { open: agentWindowOpen, toggleWindow: toggleAgentWindow } = useAgentWindow()

useLibraryWatchToasts()
useLibraryStorageStatusAlerts()

const { resolvedMode, setThemePreference } = useTheme()

function onShellAppearanceSwitch(useDark: boolean) {
  setThemePreference(useDark ? "dark" : "light")
}
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const libraryService = useLibraryService()
const playbackHost = providePlaybackHost(route)
/** 首次播放才加载宿主与播放器，避免增加资料库首屏的媒体依赖。 */
const ActivePlaybackHost = defineAsyncComponent(
  () => { /* 活动影片注册后按需加载壳层播放宿主。 */ return import("@/components/jav-library/ActivePlaybackHost.vue") },
)
useAIGovernanceSync()

const homeLibraryDrawerTransition = ref<"home-library-drawer">()
const prefersReducedMotion = useMediaQuery("(prefers-reduced-motion: reduce)")
provide(openLibraryFromHomeKey, () => {
  if (route.name !== "home" || homeLibraryDrawerTransition.value) return

  homeLibraryDrawerTransition.value = "home-library-drawer"
  clearLibraryScrollSnapshot("library")
  void router.push({ name: "library" }).then((failure) => {
    if (failure) homeLibraryDrawerTransition.value = undefined
  }).catch(() => {
    homeLibraryDrawerTransition.value = undefined
  })
})

const isDev = import.meta.env.DEV
const debugOpen = ref(false)

/** 与 Tailwind lg 对齐：以下视为「窄屏」，侧栏自动收起，用抽屉进入导航 */
const isLgUp = useMediaQuery("(min-width: 1024px)")
/** 桌面宽屏下用户可切换窄条 / 完整侧栏；切到窄屏时会强制展开（见 watch） */
const desktopSidebarCollapsed = ref(false)
const mobileSidebarOpen = ref(false)

watch(isLgUp, (wide) => {
  mobileSidebarOpen.value = false
  if (wide) {
    desktopSidebarCollapsed.value = false
  }
})

watch(
  () => route.fullPath,
  () => {
    if (!isLgUp.value) {
      mobileSidebarOpen.value = false
    }
  },
)

watch(
  [mobileSidebarOpen, isLgUp],
  () => {
    const lock = mobileSidebarOpen.value && !isLgUp.value
    document.body.style.overflow = lock ? "hidden" : ""
  },
  { flush: "sync" },
)

onBeforeUnmount(() => {
  document.body.style.overflow = ""
})

const shellGridClass = computed(() => {
  const base =
    "grid h-full min-h-0 grid-cols-1 lg:transition-[grid-template-columns] lg:duration-200 lg:ease-out motion-reduce:lg:transition-none"
  if (!isLgUp.value) {
    return base
  }
  return `${base} ${
    desktopSidebarCollapsed.value
      ? "lg:grid-cols-[var(--app-sidebar-collapsed-width)_minmax(0,1fr)]"
      : "lg:grid-cols-[var(--app-sidebar-width)_minmax(0,1fr)]"
  }`
})

const routeMovieId = computed(() =>
  typeof route.params.id === "string" ? route.params.id : undefined,
)
const selectedMovieId = computed(() => getSelectedMovieQuery(route.query))

const currentMovie = computed(() => {
  const candidateId = routeMovieId.value ?? selectedMovieId.value

  return candidateId ? libraryService.getMovieById(candidateId) : undefined
})

const currentMovieId = computed(
  () => currentMovie.value?.id ?? routeMovieId.value ?? selectedMovieId.value,
)
const isLibraryRoute = computed(() => isLibraryBrowseRoute(route))
const isHomeRoute = computed(() => route.name === "home")
const isActorsRoute = computed(() => route.name === "actors")
const isComicsRoute = computed(() => route.name === "comics")
const isPhotosRoute = computed(() => route.name === "photos")
const isBookReaderRoute = computed(
  () => route.name === "comic-reader" || route.name === "photo-viewer",
)
/** 回收站不显示资料库顶栏搜索；首页也显示搜索框 */
const showLibraryBrowseSearch = computed(
  () =>
    (isLibraryRoute.value && resolveLibraryMode(route) !== "trash") ||
    isComicsRoute.value ||
    isPhotosRoute.value ||
    isHomeRoute.value,
)
const showLibrarySearchSuggestions = computed(
  () => showLibraryBrowseSearch.value && !isComicsRoute.value && !isPhotosRoute.value,
)
const libraryBrowseSearchPlaceholder = computed(() =>
  isComicsRoute.value
    ? t("comics.searchPlaceholder")
    : isPhotosRoute.value
      ? t("photos.searchPlaceholder")
      : t("shell.searchLibraryPlaceholder"),
)
/** 资料库搜索建议导航目标：首页时跳资料库，否则留在当前路由 */
const librarySearchTargetRoute = computed(() =>
  isHomeRoute.value ? "library" : (route.name ?? "library"),
)
const isPrimaryBrowseRoute = computed(
  () =>
    isHomeRoute.value ||
    isLibraryRoute.value ||
    isActorsRoute.value ||
    isComicsRoute.value ||
    isPhotosRoute.value,
)
const hasDetailBackIntentOnPrimaryRoute = computed(
  () =>
    isPrimaryBrowseRoute.value &&
    route.query.back === "detail" &&
    Boolean(currentMovieId.value),
)
const isCuratedFramesRoute = computed(() => route.name === "curated-frames")
const useFlushWorkspaceFrame = computed(/* 壳层搜索与页面展示沿用当前浏览类别。 */ () =>
  [
    "home",
    "library",
    "fc2",
    "favorites",
    "tags",
    "trash",
    "actor-detail",
    "history",
    "insights",
    "curated-frames",
    "player",
    "comics",
    "photos",
    "comic-reader",
    "photo-viewer",
  ].includes(String(route.name ?? "")),
)

const showHeaderBack = computed(
  () => {
    if (route.name === "wishlist") return false
    return !isPrimaryBrowseRoute.value || hasDetailBackIntentOnPrimaryRoute.value
  },
)
const routerViewFrameClass = computed(() =>
  useFlushWorkspaceFrame.value
    ? "flex h-full min-h-0 min-w-0 flex-col overflow-hidden"
    : route.name === "settings"
      ? "flex h-full min-h-0 min-w-0 flex-col overflow-hidden py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]"
    : "flex h-full min-h-0 min-w-0 flex-col overflow-hidden px-(--app-page-gutter) py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]",
)

const headerBackIntent = computed(() => resolveNavigationBackLink(route, currentMovieId.value))
const headerBackTarget = computed(() => headerBackIntent.value.to)
const headerBackLabel = computed(() => {
  void locale.value
  return t(headerBackIntent.value.labelKey)
})

/** 输入即时更新；同步到 URL 防抖，避免每键一次 router.replace 导致整库重算/重绘 */
const searchDraft = ref("")

const librarySearchRootRef = ref<HTMLElement | null>(null)
const librarySuggestionsOpen = ref(false)
const debouncedSuggestNeedle = ref("")

watchDebounced(
  searchDraft,
  (v) => {
    debouncedSuggestNeedle.value = v
  },
  { debounce: 150 },
)

const librarySuggestGroups = computed(/* 壳层搜索与页面展示沿用当前浏览类别。 */ () =>
  buildLibrarySearchSuggestions(debouncedSuggestNeedle.value, moviesInBrowseCategory(libraryService.movies.value, resolveLibraryMode(route))),
)

/** 下拉列表渲染行：分组标题 + 可选条目（含扁平下标供键盘高亮） */
type LibrarySuggestRow =
  | { rowType: "header"; title: "actors" | "tags" | "codes" }
  | {
      rowType: "item"
      kind: "actor" | "tag" | "code"
      flatIndex: number
      label: string
      canonical?: string
      code?: string
    }

const librarySuggestRows = computed((): LibrarySuggestRow[] => {
  const g = librarySuggestGroups.value
  if (!librarySearchSuggestionsHasAny(g)) {
    return []
  }
  const rows: LibrarySuggestRow[] = []
  let flatIndex = 0
  if (g.actors.length) {
    rows.push({ rowType: "header", title: "actors" })
    for (const s of g.actors) {
      rows.push({
        rowType: "item",
        kind: "actor",
        flatIndex: flatIndex++,
        label: s.canonical,
        canonical: s.canonical,
      })
    }
  }
  if (g.tags.length) {
    rows.push({ rowType: "header", title: "tags" })
    for (const s of g.tags) {
      rows.push({
        rowType: "item",
        kind: "tag",
        flatIndex: flatIndex++,
        label: s.canonical,
        canonical: s.canonical,
      })
    }
  }
  if (g.codes.length) {
    rows.push({ rowType: "header", title: "codes" })
    for (const s of g.codes) {
      rows.push({
        rowType: "item",
        kind: "code",
        flatIndex: flatIndex++,
        label: s.code,
        code: s.code,
      })
    }
  }
  return rows
})

const librarySuggestItemCount = computed(
  () => librarySuggestRows.value.filter((r) => r.rowType === "item").length,
)

const librarySuggestHighlightIndex = ref(-1)

watch(debouncedSuggestNeedle, () => {
  librarySuggestHighlightIndex.value = -1
})

watch(librarySuggestionsOpen, (open) => {
  if (!open) {
    librarySuggestHighlightIndex.value = -1
  }
})

watch(librarySuggestItemCount, (n) => {
  if (n === 0) {
    librarySuggestHighlightIndex.value = -1
    return
  }
  if (librarySuggestHighlightIndex.value >= n) {
    librarySuggestHighlightIndex.value = n - 1
  }
})

watch(librarySuggestHighlightIndex, async (idx) => {
  if (idx < 0 || !librarySearchRootRef.value) {
    return
  }
  await nextTick()
  librarySearchRootRef.value
    .querySelector<HTMLElement>(`[data-suggest-idx="${idx}"]`)
    ?.scrollIntoView({ block: "nearest" })
})

function suggestTitleKey(section: "actors" | "tags" | "codes") {
  if (section === "actors") {
    return "shell.searchSuggestActors"
  }
  if (section === "tags") {
    return "shell.searchSuggestTags"
  }
  return "shell.searchSuggestCodes"
}

watch(searchDraft, (v) => {
  if (!v.trim()) {
    librarySuggestionsOpen.value = false
  }
})

watch(showLibrarySearchSuggestions, (show) => {
  if (!show) {
    librarySuggestionsOpen.value = false
  }
})

onClickOutside(librarySearchRootRef, () => {
  librarySuggestionsOpen.value = false
})

function onLibrarySearchFocus() {
  if (!showLibrarySearchSuggestions.value) {
    return
  }
  debouncedSuggestNeedle.value = searchDraft.value
  if (searchDraft.value.trim()) {
    librarySuggestionsOpen.value = true
  }
}

function onLibrarySearchInput() {
  if (!showLibrarySearchSuggestions.value) {
    return
  }
  if (searchDraft.value.trim()) {
    librarySuggestionsOpen.value = true
  }
}

function applyLibrarySuggestActor(canonical: string) {
  librarySuggestionsOpen.value = false
  void router.replace({
    name: librarySearchTargetRoute.value,
    query: mergeLibraryQuery(route.query, {
      actor: canonical,
      q: undefined,
      tag: undefined,
      studio: undefined,
    }),
  })
}

function applyLibrarySuggestTag(canonical: string) {
  librarySuggestionsOpen.value = false
  void router.replace({
    name: librarySearchTargetRoute.value,
    query: mergeLibraryQuery(route.query, {
      tag: canonical,
      q: undefined,
      actor: undefined,
      studio: undefined,
    }),
  })
}

function applyLibrarySuggestCode(code: string) {
  librarySuggestionsOpen.value = false
  void router.replace({
    name: librarySearchTargetRoute.value,
    query: mergeLibraryQuery(route.query, {
      q: code,
      tag: undefined,
      actor: undefined,
      studio: undefined,
    }),
  })
}

function applyLibrarySuggestRow(row: Extract<LibrarySuggestRow, { rowType: "item" }>) {
  if (row.kind === "actor" && row.canonical) {
    applyLibrarySuggestActor(row.canonical)
  } else if (row.kind === "tag" && row.canonical) {
    applyLibrarySuggestTag(row.canonical)
  } else if (row.kind === "code" && row.code) {
    applyLibrarySuggestCode(row.code)
  }
}

function onLibrarySearchKeydown(e: KeyboardEvent) {
  if (!showLibrarySearchSuggestions.value || !librarySuggestionsOpen.value || !searchDraft.value.trim()) {
    return
  }
  const n = librarySuggestItemCount.value
  if (n === 0) {
    return
  }

  if (e.key === "ArrowDown") {
    e.preventDefault()
    if (librarySuggestHighlightIndex.value < 0) {
      librarySuggestHighlightIndex.value = 0
    } else {
      librarySuggestHighlightIndex.value = Math.min(librarySuggestHighlightIndex.value + 1, n - 1)
    }
    return
  }

  if (e.key === "ArrowUp") {
    e.preventDefault()
    if (librarySuggestHighlightIndex.value <= 0) {
      librarySuggestHighlightIndex.value = -1
    } else {
      librarySuggestHighlightIndex.value -= 1
    }
    return
  }

  if (e.key === "Enter") {
    const idx = librarySuggestHighlightIndex.value
    if (idx < 0) {
      // 首页无高亮建议时，回车跳转资料库全文搜索
      if (isHomeRoute.value && searchDraft.value.trim()) {
        e.preventDefault()
        librarySuggestionsOpen.value = false
        void router.push({
          name: "library",
          query: mergeLibraryQuery(route.query, {
            q: searchDraft.value.trim(),
            tag: undefined,
            actor: undefined,
            studio: undefined,
          }),
        })
      }
      return
    }
    const row = librarySuggestRows.value.find(
      (r): r is Extract<LibrarySuggestRow, { rowType: "item" }> =>
        r.rowType === "item" && r.flatIndex === idx,
    )
    if (row) {
      e.preventDefault()
      applyLibrarySuggestRow(row)
    }
  }
}

onKeyStroke("Escape", (e) => {
  if (librarySuggestionsOpen.value && showLibraryBrowseSearch.value) {
    e.preventDefault()
    librarySuggestionsOpen.value = false
    return
  }
  if (mobileSidebarOpen.value && !isLgUp.value) {
    e.preventDefault()
    mobileSidebarOpen.value = false
  }
})

watch(
  [
    () => route.name,
    () => route.query.q,
    () => route.query.tag,
    () => route.query.actor,
    () => route.query.studio,
  ],
  () => {
    if (isComicsRoute.value || isPhotosRoute.value) {
      const next = getLibrarySearchQuery(route.query)
      if (next !== searchDraft.value) {
        searchDraft.value = next
      }
      return
    }
    if (!isLibraryRoute.value) {
      return
    }
    if (!showLibraryBrowseSearch.value) {
      searchDraft.value = ""
      return
    }
    const qPart = getLibrarySearchQuery(route.query)
    const tagFilters = getLibraryTagExactFilters(route.query)
    const tagPart = tagFilters.length === 1 ? tagFilters[0]! : ""
    const actorFilters = getLibraryActorExactFilters(route.query)
    const actorPart = actorFilters.length === 1 ? actorFilters[0]! : ""
    const studioFilters = getLibraryStudioExactFilters(route.query)
    const studioPart = studioFilters.length === 1 ? studioFilters[0]! : ""
    const next = qPart || tagPart || actorPart || studioPart
    if (next !== searchDraft.value) {
      searchDraft.value = next
    }
  },
  { immediate: true },
)

watchDebounced(
  searchDraft,
  (value) => {
    if (!showLibraryBrowseSearch.value) {
      return
    }
    // 首页不自动同步搜索到 URL，由 Enter 或搜索建议点击主动导航
    if (isHomeRoute.value) {
      return
    }
    const normalized = value.trim()
    const currentQ = getLibrarySearchQuery(route.query).trim()
    if (isComicsRoute.value || isPhotosRoute.value) {
      if (normalized === currentQ) {
        return
      }
      void router.replace({
        name: librarySearchTargetRoute.value,
        query: patchBookLibraryQuery(route.query, { q: normalized }),
      })
      return
    }
    const currentTagFilters = getLibraryTagExactFilters(route.query)
    const currentTag = currentTagFilters.length === 1 ? currentTagFilters[0]! : ""
    const hasTagFilter = currentTagFilters.length > 0
    const currentActorFilters = getLibraryActorExactFilters(route.query)
    const currentActor = currentActorFilters.length === 1 ? currentActorFilters[0]! : ""
    const hasActorFilter = currentActorFilters.length > 0
    const currentStudioFilters = getLibraryStudioExactFilters(route.query)
    const currentStudio = currentStudioFilters.length === 1 ? currentStudioFilters[0]! : ""
    const hasStudioFilter = currentStudioFilters.length > 0
    const syncedToTextSearch =
      normalized === currentQ && (currentQ !== "" || (!hasTagFilter && !hasActorFilter && !hasStudioFilter))
    const syncedToTagFilter =
      currentTagFilters.length === 1 &&
      normalized === currentTag &&
      currentQ === "" &&
      !hasActorFilter &&
      !hasStudioFilter
    const syncedToMultiTagFilter =
      currentTagFilters.length > 1 &&
      normalized === "" &&
      currentQ === "" &&
      !hasActorFilter &&
      !hasStudioFilter
    const syncedToActorFilter =
      currentActorFilters.length === 1 &&
      normalized === currentActor &&
      currentQ === "" &&
      !hasTagFilter &&
      !hasStudioFilter
    const syncedToMultiActorFilter =
      currentActorFilters.length > 1 &&
      normalized === "" &&
      currentQ === "" &&
      !hasTagFilter &&
      !hasStudioFilter
    const syncedToStudioFilter =
      currentStudioFilters.length === 1 &&
      normalized === currentStudio &&
      currentQ === "" &&
      !hasTagFilter &&
      !hasActorFilter
    const syncedToMultiStudioFilter =
      currentStudioFilters.length > 1 &&
      normalized === "" &&
      currentQ === "" &&
      !hasTagFilter &&
      !hasActorFilter
    if (
      syncedToTextSearch ||
      syncedToTagFilter ||
      syncedToMultiTagFilter ||
      syncedToActorFilter ||
      syncedToMultiActorFilter ||
      syncedToStudioFilter ||
      syncedToMultiStudioFilter
    ) {
      return
    }
    void router.replace({
      name: librarySearchTargetRoute.value,
      query: mergeLibraryQuery(route.query, {
        q: normalized || undefined,
        tag: undefined,
        actor: undefined,
        studio: undefined,
      }),
    })
  },
  { debounce: 280 },
)

function clearLibrarySearch() {
  searchDraft.value = ""
  librarySuggestionsOpen.value = false
  if (!showLibraryBrowseSearch.value) {
    return
  }
  // 首页清除搜索仅清空输入框，留在首页
  if (isHomeRoute.value) {
    return
  }
  if (isComicsRoute.value || isPhotosRoute.value) {
    void router.replace({
      name: route.name ?? "comics",
      query: patchBookLibraryQuery(route.query, { q: "" }),
    })
    return
  }
  void router.replace({
    name: route.name ?? "library",
    query: mergeLibraryQuery(route.query, {
      q: undefined,
      tag: undefined,
      actor: undefined,
      studio: undefined,
    }),
  })
}

/** 萃取帧库专用顶栏搜索（`cfq`） */
const searchDraftFrames = ref("")

watch(
  [() => route.name, () => route.query.cfq],
  () => {
    if (!isCuratedFramesRoute.value) {
      return
    }
    const part = getCuratedFrameSearchQuery(route.query)
    if (part !== searchDraftFrames.value) {
      searchDraftFrames.value = part
    }
  },
  { immediate: true },
)

watchDebounced(
  searchDraftFrames,
  (value) => {
    if (!isCuratedFramesRoute.value) {
      return
    }
    const normalized = value.trim()
    const current = getCuratedFrameSearchQuery(route.query).trim()
    if (normalized === current) {
      return
    }
    void router.replace({
      name: "curated-frames",
      query: mergeCuratedFramesQuery(route.query, {
        cfq: normalized || undefined,
      }),
    })
  },
  { debounce: 280 },
)

function clearCuratedFramesSearch() {
  searchDraftFrames.value = ""
  if (!isCuratedFramesRoute.value) {
    return
  }
  void router.replace({
    name: "curated-frames",
    query: mergeCuratedFramesQuery(route.query, { cfq: undefined }),
  })
}

/** 演员库顶栏搜索（`actorsQ`） */
const searchDraftActors = ref("")

watch(
  [() => route.name, () => route.query[ACTORS_SEARCH_QUERY_KEY]],
  () => {
    if (!isActorsRoute.value) {
      return
    }
    const part = getActorsSearchQuery(route.query)
    if (part !== searchDraftActors.value) {
      searchDraftActors.value = part
    }
  },
  { immediate: true },
)

watchDebounced(
  searchDraftActors,
  (value) => {
    if (!isActorsRoute.value) {
      return
    }
    const normalized = value.trim()
    const current = getActorsSearchQuery(route.query).trim()
    if (normalized === current) {
      return
    }
    void router.replace({
      name: "actors",
      query: mergeActorsQuery(route.query, {
        [ACTORS_SEARCH_QUERY_KEY]: normalized || undefined,
      }),
    })
  },
  { debounce: 280 },
)

function clearActorsSearch() {
  searchDraftActors.value = ""
  if (!isActorsRoute.value) {
    return
  }
  void router.replace({
    name: "actors",
    query: mergeActorsQuery(route.query, {
      [ACTORS_SEARCH_QUERY_KEY]: undefined,
    }),
  })
}
const subtitleJobs = useSubtitleJobs()
onMounted(startTaskCenterTracking)
onBeforeUnmount(stopTaskCenterTracking)
const tagOrganization = useTagOrganization()
const { isFullscreen: topicFullscreen } = useFullscreen()
watch([() => route.name, topicFullscreen], ([name, fullscreen]) => { /* 播放和全屏只留结果记录。 */ tagOrganization.quiet.value = name === "player" || fullscreen }, { immediate: true })


</script>

<template>
  <div class="flex h-full min-h-0 flex-col overflow-hidden text-foreground">
    <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <div
        data-shell-layout="split"
        :class="shellGridClass"
      >
        <div
          v-if="isLgUp"
          data-shell-sidebar
          class="min-h-0 min-w-0 overflow-hidden rounded-r-3xl border-r border-sidebar-border/80"
        >
          <AppSidebar
            class="min-h-0"
            :compact="desktopSidebarCollapsed"
          />
        </div>

        <section
          data-shell-workspace
          class="flex min-h-0 min-w-0 flex-col overflow-hidden"
        >
          <!-- 桌面由共享顶栏高度控制并垂直居中，避免控件高度加 padding 和边框撑低分隔线。 -->
          <div
            v-if="!isBookReaderRoute"
            data-shell-header
            class="flex min-h-[var(--app-header-min-height)] flex-wrap items-center justify-between gap-3 border-b border-transparent px-[var(--app-header-px)] py-[var(--app-header-py)] sm:px-[var(--app-header-px-sm)] lg:px-[var(--app-header-px-lg)] lg:py-0"
          >
            <div class="flex flex-wrap items-center gap-2">
              <Button
                v-if="isLgUp"
                type="button"
                variant="ghost"
                size="icon"
                class="hidden shrink-0 rounded-full glass-control text-foreground hover:text-foreground lg:inline-flex"
                data-sidebar-toggle="desktop"
                :title="desktopSidebarCollapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
                :aria-label="desktopSidebarCollapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
                @click="desktopSidebarCollapsed = !desktopSidebarCollapsed"
              >
                <PanelLeftOpen v-if="desktopSidebarCollapsed" class="size-5" />
                <PanelLeftClose v-else class="size-5" />
              </Button>
              <Button
                v-if="!isLgUp"
                type="button"
                variant="ghost"
                size="icon"
                data-mobile-menu-trigger
                class="size-11 shrink-0 rounded-full glass-control text-foreground hover:text-foreground lg:hidden"
                :aria-label="t('shell.openMenu')"
                @click="mobileSidebarOpen = true"
              >
                <Menu class="size-5" />
              </Button>
              <Button v-if="showHeaderBack" as-child variant="secondary" class="rounded-full">
                <RouterLink :to="headerBackTarget">
                  <LayoutDashboard data-icon="inline-start" />
                  {{ headerBackLabel }}
                </RouterLink>
              </Button>
            </div>

            <div class="flex flex-1 justify-center px-0 lg:px-3">
              <div
                v-if="showLibraryBrowseSearch"
                ref="librarySearchRootRef"
                class="relative w-full max-w-xl"
              >
                <Search class="pointer-events-none absolute top-1/2 left-3 z-[1] -translate-y-1/2 text-muted-foreground" />
                <Input
                  v-model="searchDraft"
                  class="glass-control h-11 rounded-full border-border bg-(--glass-control) pl-10 hover:border-primary/60 focus-visible:bg-card lg:h-10"
                  :class="searchDraft.trim() ? 'pr-12' : ''"
                  :placeholder="libraryBrowseSearchPlaceholder"
                  autocomplete="off"
                  role="combobox"
                  :aria-expanded="
                    showLibrarySearchSuggestions && librarySuggestionsOpen && !!searchDraft.trim()
                  "
                  :aria-activedescendant="
                    librarySuggestHighlightIndex >= 0
                      ? `library-search-suggest-${librarySuggestHighlightIndex}`
                      : undefined
                  "
                  aria-autocomplete="list"
                  aria-controls="library-search-suggest-list"
                  @focus="onLibrarySearchFocus"
                  @input="onLibrarySearchInput"
                  @keydown="onLibrarySearchKeydown"
                />
                <Button
                  v-if="searchDraft.trim()"
                  type="button"
                  variant="ghost"
                  size="icon"
                  class="absolute top-1/2 right-0 z-[1] size-11 -translate-y-1/2 rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground lg:right-1.5 lg:size-8"
                  :aria-label="t('shell.clearSearch')"
                  @click="clearLibrarySearch"
                >
                  <X class="size-4" />
                </Button>
                <div
                  v-show="showLibrarySearchSuggestions && librarySuggestionsOpen && searchDraft.trim()"
                  id="library-search-suggest-list"
                  class="absolute top-full right-0 left-0 z-50 mt-1 overflow-hidden rounded-2xl border border-border/80 glass-panel text-popover-foreground"
                  role="listbox"
                  :aria-label="t('shell.searchSuggestPanel')"
                >
                  <ScrollArea class="max-h-72">
                    <div class="p-1.5">
                      <template
                        v-if="librarySearchSuggestionsHasAny(librarySuggestGroups)"
                      >
                        <template
                          v-for="(row, ri) in librarySuggestRows"
                          :key="
                            row.rowType === 'header'
                              ? `h-${row.title}-${ri}`
                              : `i-${row.flatIndex}`
                          "
                        >
                          <Separator
                            v-if="row.rowType === 'header' && ri > 0"
                            class="my-1.5"
                          />
                          <p
                            v-if="row.rowType === 'header'"
                            class="px-2 pb-1 text-xs font-medium text-muted-foreground"
                          >
                            {{ t(suggestTitleKey(row.title)) }}
                          </p>
                          <button
                            v-else
                            :id="`library-search-suggest-${row.flatIndex}`"
                            type="button"
                            :data-suggest-idx="row.flatIndex"
                            class="flex w-full rounded-xl px-2 py-2 text-left text-sm transition-colors hover:bg-muted"
                            :class="
                              librarySuggestHighlightIndex === row.flatIndex ? 'bg-muted' : ''
                            "
                            role="option"
                            :aria-selected="librarySuggestHighlightIndex === row.flatIndex"
                            @mousedown.prevent
                            @click="applyLibrarySuggestRow(row)"
                          >
                            {{ row.label }}
                          </button>
                        </template>
                      </template>
                      <p
                        v-else
                        class="px-2 py-3 text-sm text-muted-foreground"
                      >
                        {{ t("shell.searchSuggestEmpty") }}
                      </p>
                    </div>
                  </ScrollArea>
                </div>
              </div>
              <div
                v-else-if="isCuratedFramesRoute"
                class="relative w-full max-w-xl"
              >
                <Search class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted-foreground" />
                <Input
                  v-model="searchDraftFrames"
                  class="glass-control h-11 rounded-full border-border bg-(--glass-control) pl-10 hover:border-primary/60 focus-visible:bg-card lg:h-10"
                  :class="searchDraftFrames.trim() ? 'pr-12' : ''"
                  :placeholder="t('shell.searchCuratedPlaceholder')"
                />
                <Button
                  v-if="searchDraftFrames.trim()"
                  type="button"
                  variant="ghost"
                  size="icon"
                  class="absolute top-1/2 right-0 size-11 -translate-y-1/2 rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground lg:right-1.5 lg:size-8"
                  :aria-label="t('shell.clearCuratedSearch')"
                  @click="clearCuratedFramesSearch"
                >
                  <X class="size-4" />
                </Button>
              </div>
              <div
                v-else-if="isActorsRoute"
                class="relative w-full max-w-xl"
              >
                <Search class="pointer-events-none absolute top-1/2 left-3 z-[1] -translate-y-1/2 text-muted-foreground" />
                <Input
                  v-model="searchDraftActors"
                  class="glass-control h-11 rounded-full border-border bg-(--glass-control) pl-10 hover:border-primary/60 focus-visible:bg-card lg:h-10"
                  :class="searchDraftActors.trim() ? 'pr-12' : ''"
                  :placeholder="t('actors.searchPlaceholder')"
                  autocomplete="off"
                />
                <Button
                  v-if="searchDraftActors.trim()"
                  type="button"
                  variant="ghost"
                  size="icon"
                  class="absolute top-1/2 right-0 z-[1] size-11 -translate-y-1/2 rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground lg:right-1.5 lg:size-8"
                  :aria-label="t('shell.clearSearch')"
                  @click="clearActorsSearch"
                >
                  <X class="size-4" />
                </Button>
              </div>
            </div>

            <div
              class="flex shrink-0 flex-wrap items-center justify-end gap-2 border-transparent sm:border-l sm:pl-3 lg:pl-4"
            >
              <div class="glass-control -m-[3px] flex flex-wrap items-center justify-end gap-2 rounded-3xl p-[3px]">
                <ImportMenu />
                <Button
                  v-if="agentEnabled"
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-controls="agent-panel"
                  data-agent-entry
                  class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:size-9"
                  :class="agentWindowOpen ? 'text-primary' : ''"
                  :aria-label="t('shell.agentWindowAria')"
                  :title="t('shell.agentWindowAria')"
                  :aria-expanded="agentWindowOpen ? 'true' : 'false'"
                  :aria-pressed="agentWindowOpen ? 'true' : 'false'"
                  @click="toggleAgentWindow"
                >
                  <MessagesSquare class="size-5" aria-hidden="true" />
                </Button>
                <NotificationCenter />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  data-theme-toggle
                  class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:size-9"
                  :aria-label="t('shell.themeToggleAria')"
                  :title="t('shell.themeToggleHint')"
                  @click="onShellAppearanceSwitch(resolvedMode !== 'dark')"
                >
                  <Moon v-if="resolvedMode === 'dark'" class="size-5" aria-hidden="true" />
                  <Sun v-else class="size-5" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </div>

          <div class="flex min-h-0 min-w-0 flex-1 overflow-hidden" data-agent-workspace>
            <div
              v-show="!(agentEnabled && agentWindowOpen && !isLgUp)"
              class="relative flex-1"
              data-router-view-frame
              :class="routerViewFrameClass"
            >
              <RouterView v-slot="{ Component }">
                <!-- 普通导航同步移除旧页，避免旧页在新路由布局里滞留两帧。 -->
                <Transition
                  :css="Boolean(homeLibraryDrawerTransition)"
                  :name="homeLibraryDrawerTransition"
                  :duration="homeLibraryDrawerTransition ? (prefersReducedMotion ? 0 : 560) : undefined"
                  @after-enter="homeLibraryDrawerTransition = undefined"
                >
                  <component :is="Component" />
                </Transition>
              </RouterView>
              <ActivePlaybackHost v-if="playbackHost.target.value" :host="playbackHost" />
            </div>
            <AgentWindowPanel v-if="agentEnabled" />
          </div>
        </section>
      </div>
    </div>

    <TagOrganizationDialog />
    <SubtitleJobDialog v-if="subtitleJobs.movie.value && subtitleJobs.dialogOpen.value" v-model:open="subtitleJobs.dialogOpen.value" :movie="subtitleJobs.movie.value" :initial-file-id="subtitleJobs.fileId.value" />
    <ScanProgressDock />
    <DevDebugTools v-if="isDev" v-model:debug-open="debugOpen" />

    <Teleport to="body">
      <div
        v-if="!isLgUp"
        class="fixed inset-0 z-[100] lg:hidden"
        :class="mobileSidebarOpen ? 'pointer-events-auto' : 'pointer-events-none'"
        :aria-hidden="!mobileSidebarOpen"
      >
        <button
          type="button"
          class="absolute inset-0 bg-black/50 transition-opacity duration-200"
          :class="mobileSidebarOpen ? 'opacity-100' : 'opacity-0'"
          tabindex="-1"
          :aria-label="t('shell.closeMenu')"
          @click="mobileSidebarOpen = false"
        />
        <aside
          data-shell-mobile-drawer
          class="absolute top-0 bottom-0 left-0 flex w-[var(--app-sidebar-mobile-width)] max-w-full flex-col rounded-r-3xl border-r border-border/60 glass-panel transition-transform duration-200 ease-out"
          :class="mobileSidebarOpen ? 'translate-x-0' : '-translate-x-full shadow-none'"
          role="dialog"
          aria-modal="true"
          :aria-label="t('shell.navDialog')"
        >
          <div class="min-h-0 flex-1 overflow-hidden p-3 pt-4">
            <AppSidebar />
          </div>
        </aside>
      </div>
    </Teleport>

    <DevEnvironmentBadge
      v-if="isDev"
      @show-debug-tools="debugOpen = true"
    />
  </div>
</template>

<style>
/* On desktop the same initial inset scrolls away beneath the controls. */
@media (min-width: 1024px) {
  [data-shell-workspace]:has(.shell-scroll, [data-page-overlay]):not(:has([data-agent-window], .home-library-drawer-leave-active)) {
    [data-shell-header] {
      position: relative;
      z-index: 30;
      /* Keep the top of the scrollbar draggable beneath the floating header. */
      margin-right: var(--app-page-scrollbar-width);
      padding-right: calc(var(--app-header-px-lg) - var(--app-page-scrollbar-width));
      border-bottom: 0;
      padding-bottom: 1px;
    }

    :is([data-shell-header], [data-page-toolbar]) .glass-control {
      -webkit-backdrop-filter: var(--glass-blur);
      backdrop-filter: var(--glass-blur);
    }

    [data-agent-workspace] {
      margin-top: calc(-1 * var(--app-header-min-height));
    }

    /* Move the frame's top gutter into the scroller without changing the first screen. */
    [data-router-view-frame]:has(> .shell-scroll, > [data-page-overlay], #settings-scroll-root) {
      padding-top: 0;
    }

    nav:has(+ #settings-scroll-root) {
      margin-top: calc(var(--app-header-min-height) + var(--app-page-py-lg));
    }

    .shell-scroll {
      --page-inset: var(--app-header-min-height);

      > [data-page-heading] {
        position: static;
      }
    }

    .shell-scroll, [data-page-results] :is(.page-scroll, .page-scroll-inset) {
      isolation: isolate;
      padding-top: var(--page-inset);
      scroll-padding-top: var(--page-inset);
    }

    .shell-scroll.page-scroll-inset, [data-actor-detail-page] .shell-scroll, #settings-scroll-root {
      --page-inset: calc(var(--app-header-min-height) + var(--app-page-py-lg));
    }

    &:has(.shell-scroll) [data-shell-header] {
      background-image: linear-gradient(to bottom, color-mix(in srgb, var(--background) 64%, transparent), transparent);
    }

    [data-page-overlay] {
      --page-toolbar-top: calc(var(--app-header-min-height) + var(--app-page-py-lg));
      --page-toolbar-gap: calc(var(--spacing) * 3);
      padding-top: var(--page-toolbar-top);
    }

    [data-page-overlay="movies"] {
      --page-toolbar-top: calc(var(--app-header-min-height) + var(--spacing) * 2);
    }

    [data-page-overlay="frames"] {
      --page-toolbar-gap: calc(var(--spacing) * 4);

      /* Keep the scrollbar reachable through the gallery toolbar's side gutters. */
      [data-page-toolbar] {
        pointer-events: none;
        > * { pointer-events: auto; }
      }
    }

    :has(> [data-page-toolbar]) {
      row-gap: var(--page-toolbar-gap);
    }

    [data-page-toolbar] {
      flex-shrink: 0;
      position: relative;
      z-index: 20;

      [data-page-count] {
        padding: calc(var(--spacing) * 1) calc(var(--spacing) * 2);
        border-radius: 9999px;
      }

      :is([data-variant="ghost"]:not(:hover), [data-slot="tabs-list"], [data-slot="input"], [data-page-count], [data-wishlist-plugin-status]) {
        background-color: var(--glass-control);
        -webkit-backdrop-filter: var(--glass-blur);
        backdrop-filter: var(--glass-blur);
      }
    }

    /* Match the toolbar's wrapped height and gap, keeping the first row in place. */
    [data-page-results] {
      --page-inset: calc(var(--page-toolbar-top) + var(--page-toolbar-height) + var(--page-toolbar-gap));
      margin-top: calc(-1 * var(--page-inset));
      position: relative;
      isolation: isolate;

      &::before {
        content: "";
        position: absolute;
        inset: 0 0 auto;
        height: var(--page-inset);
        z-index: 10;
        pointer-events: none;
        background: linear-gradient(
          to bottom,
          color-mix(in srgb, var(--background) 88%, transparent),
          color-mix(in srgb, var(--background) 54%, transparent) 68%,
          transparent
        );
      }
    }
  }
}

.home-library-drawer-enter-active,
.home-library-drawer-leave-active {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  background: var(--background);
}

.home-library-drawer-enter-active {
  z-index: 1;
  will-change: transform;
  box-shadow: 0 -1.5rem 3rem rgb(0 0 0 / 20%);
  transition: transform 560ms cubic-bezier(0.22, 1, 0.36, 1);
}

.home-library-drawer-enter-from {
  transform: translateY(100%);
}

.home-library-drawer-leave-active {
  z-index: 0;
  pointer-events: none;
}

@media (prefers-reduced-motion: reduce) {
  .home-library-drawer-enter-active,
  .home-library-drawer-leave-active {
    transition-duration: 0.01ms;
  }
}
</style>
