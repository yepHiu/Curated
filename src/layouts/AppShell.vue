<script setup lang="ts">
import { computed, onMounted, defineAsyncComponent, onBeforeUnmount, provide, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { onKeyStroke, useFullscreen, useMediaQuery, watchDebounced } from "@vueuse/core"
import { MessagesSquare, LayoutDashboard, Menu, Moon, PanelLeftClose, PanelLeftOpen, Search, Sun, X } from "lucide-vue-next"
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router"
import LibrarySpotlight from "@/components/jav-library/LibrarySpotlight.vue"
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
import { resolveNavigationBackLink } from "@/lib/navigation-intent"
import { patchBookLibraryQuery } from "@/lib/book-library-query"
import {
  ACTORS_SEARCH_QUERY_KEY,
  getActorsSearchQuery,
  mergeActorsQuery,
} from "@/lib/actors-route-query"
import {
  getCuratedFrameSearchQuery,
  getLibrarySearchQuery,
  getSelectedMovieQuery,
  isLibraryBrowseRoute,
  mergeCuratedFramesQuery,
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
const isMacWindow = window.javLibrary?.windowChrome === "macos"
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
const showMovieTools = computed(() => isLibraryRoute.value && resolveLibraryMode(route) !== "trash")
const showSpotlight = computed(() => isHomeRoute.value || showMovieTools.value)
const isBookLibraryRoute = computed(() => isComicsRoute.value || isPhotosRoute.value)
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

onKeyStroke("Escape", (e) => {
  if (mobileSidebarOpen.value && !isLgUp.value) {
    e.preventDefault()
    mobileSidebarOpen.value = false
  }
})

const bookSearch = ref("")
watch([() => route.name, () => route.query.q], () => {
  bookSearch.value = isBookLibraryRoute.value ? getLibrarySearchQuery(route.query) : ""
}, { immediate: true })

function updateBookSearch(value: string) {
  if (!isBookLibraryRoute.value || value.trim() === getLibrarySearchQuery(route.query).trim()) return
  void router.replace({
    name: route.name ?? "comics",
    query: patchBookLibraryQuery(route.query, { q: value.trim() }),
  })
}
watchDebounced(bookSearch, updateBookSearch, { debounce: 280 })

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
                class="hidden shrink-0 rounded-full hover:text-foreground lg:inline-flex"
                :class="isMacWindow ? 'text-muted-foreground' : 'glass-control text-foreground'"
                data-sidebar-toggle="desktop"
                :aria-expanded="!desktopSidebarCollapsed"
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
              <LibrarySpotlight v-if="showSpotlight" />
              <Button v-if="showHeaderBack" as-child variant="secondary" class="rounded-full">
                <RouterLink :to="headerBackTarget" :title="headerBackLabel" :aria-label="headerBackLabel" data-header-back>
                  <LayoutDashboard data-icon="inline-start" />
                  <span data-tool-label>{{ headerBackLabel }}</span>
                </RouterLink>
              </Button>
            </div>

            <div
              v-if="showMovieTools"
              data-shell-movie-tools
              class="flex min-w-0 flex-1 items-center justify-end"
            />
            <div v-else class="flex flex-1 justify-center px-0 lg:px-3">
              <div
                v-if="isBookLibraryRoute"
                class="relative w-full max-w-xl"
              >
                <Search class="pointer-events-none absolute top-1/2 left-3 z-[1] -translate-y-1/2 text-muted-foreground" />
                <Input
                  v-model="bookSearch"
                  class="glass-control h-11 rounded-full border-border bg-(--glass-control) pl-10 hover:border-primary/60 focus-visible:bg-card lg:h-10"
                  :class="bookSearch.trim() ? 'pr-12' : ''"
                  :placeholder="isComicsRoute ? t('comics.searchPlaceholder') : t('photos.searchPlaceholder')"
                  autocomplete="off"
                />
                <Button
                  v-if="bookSearch.trim()"
                  type="button"
                  variant="ghost"
                  size="icon"
                  class="absolute top-1/2 right-0 z-[1] size-11 -translate-y-1/2 rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground lg:right-1.5 lg:size-8"
                  :aria-label="t('shell.clearSearch')"
                  @click="bookSearch = ''; updateBookSearch('')"
                >
                  <X class="size-4" />
                </Button>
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
              class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-3 [&_button]:transition-colors"
              :class="{ 'max-md:contents': showMovieTools }"
            >
              <ImportMenu class="glass-control -my-[3px] ml-auto shrink-0 rounded-full p-[3px]" />
              <div
                data-shell-actions
                class="glass-control -my-[3px] -mr-[3px] flex shrink-0 items-center gap-2 rounded-full p-[3px]"
                :class="{ 'max-md:ml-auto': showMovieTools }"
              >
                <div v-if="showMovieTools" data-shell-movie-actions class="contents gap-[inherit]" />
                <div data-shell-global-actions class="flex items-center gap-[inherit]">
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
          </div>

          <div class="flex min-h-0 min-w-0 flex-1 overflow-hidden" data-agent-workspace>
            <div
              v-show="!(agentEnabled && agentWindowOpen && !isLgUp)"
              class="relative flex-1"
              data-router-view-frame
              :data-movie-scroll-frame="route.name === 'detail' ? '' : undefined"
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
[data-shell-movie-tools] {
  container: movie-tools / inline-size;

  [data-library-filter-chips] {
    justify-content: safe end;
    scrollbar-width: none;

    [data-library-filter-chip] { max-width: min(10rem, 100%); }
  }
}

@media (width < 80rem) {
  [data-shell-header]:has([data-shell-movie-tools]) [data-header-back] {
    width: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
}

@media (width < 64rem) {
  [data-shell-movie-tools]:has([data-library-filter-chips]) { min-width: 5rem; }
  [data-shell-movie-tools]:has([data-library-batch-actions]) { min-width: 6rem; }
}

@media (width < 26rem) {
  [data-shell-actions]:has([data-library-saved-view-actions]) {
    gap: 4px;
  }
}

@media (width < 23.25rem) {
  [data-shell-header]:has([data-library-search-trigger]) {
    column-gap: 4px;
    > div:first-child { column-gap: 4px; }
  }

  [data-shell-actions]:has([data-library-saved-view-actions]) {
    gap: 2px;
  }
}

/* Keep both groups intact when seven touch targets cannot fit side by side. */
@media (width < 22.5rem) {
  [data-shell-actions]:has([data-library-saved-view-actions]):has([data-agent-entry]) {
    flex-direction: column;
    gap: 4px;
    border-radius: var(--radius-3xl);

    [data-slot="separator"] { width: calc(100% - 2rem); height: 1px; }
  }
}

@media (width < 48rem) {
  [data-shell-header]:has([data-library-search-trigger]) [data-import-trigger] {
    width: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
  [data-shell-header]:has([data-shell-movie-tools]) [data-header-back] { height: 44px; }
}

/* Account for the back link, translations, optional Agent and the sidebar width. */
@container movie-tools (width < 38rem) {
  [data-library-batch-actions] > button {
    width: 44px;
    height: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
}

/* On desktop the same initial inset scrolls away beneath the controls. */
@media (min-width: 1024px) {
  [data-shell-workspace]:has(.shell-scroll, [data-page-overlay]):not(:has([data-agent-window], .home-library-drawer-leave-active)) {
    --page-content-top: calc(var(--app-header-min-height) + var(--app-page-top-gap, var(--app-page-py-lg)));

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
      margin-top: var(--page-content-top);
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
      --page-inset: var(--page-content-top);
    }

    &:has(.shell-scroll) [data-shell-header] {
      background-image: linear-gradient(to bottom, color-mix(in srgb, var(--background) 64%, transparent), transparent);
    }

    [data-page-overlay] {
      --page-toolbar-top: var(--page-content-top);
      --page-toolbar-gap: calc(var(--spacing) * 3);
      padding-top: var(--page-toolbar-top);
    }

    [data-page-overlay="movies"] {
      --page-toolbar-top: calc(var(--app-header-min-height) + var(--app-page-top-gap, var(--spacing) * 2));

      &:not(:has([data-page-toolbar])) {
        --page-toolbar-gap: 0px;
      }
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
