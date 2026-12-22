<script setup lang="ts">
import { computed, onMounted, defineAsyncComponent, onBeforeUnmount, provide, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { onKeyStroke, useFullscreen, useMediaQuery } from "@vueuse/core"
import { MessagesSquare, LayoutDashboard, Menu, Moon, PanelLeftClose, PanelLeftOpen, Sun, X } from "lucide-vue-next"
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router"
import { includesSource } from "@/services/library-views"
import { provideLibraryViews } from "@/composables/use-library-views"
import { provideLocalLibraries } from "@/composables/use-local-libraries"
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
import { Badge } from "@/components/ui/badge"
import { resolveNavigationBackLink } from "@/lib/navigation-intent"
import { getPageSearch } from "@/lib/page-search"
import { getSelectedMovieQuery, isLibraryBrowseRoute, resolveLibraryMode } from "@/lib/library-query"
import { useLibraryWatchToasts } from "@/composables/use-library-watch-toasts"
import { useLibraryStorageStatusAlerts } from "@/composables/use-library-storage-status-alerts"
import NotificationCenter from "@/components/notification-center/NotificationCenter.vue"
import { useDesktopSidebarCollapsed } from "@/composables/use-desktop-sidebar-collapsed"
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

provideLocalLibraries()
const { viewKey } = provideLibraryViews()

/** 与 Tailwind lg 对齐：以下视为「窄屏」，侧栏自动收起，用抽屉进入导航 */
const isLgUp = useMediaQuery("(min-width: 1024px)")
const desktopSidebarCollapsed = useDesktopSidebarCollapsed()
const mobileSidebarOpen = ref(false)
watch(viewKey, () => { mobileSidebarOpen.value = false })

watch(isLgUp, () => {
  mobileSidebarOpen.value = false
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
  if (!isLgUp.value || isBookReaderRoute.value) {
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
const isFramesRoute = computed(() => route.name === "curated-frames")
const isComicsRoute = computed(() => route.name === "comics")
const isPhotosRoute = computed(() => route.name === "photos")
const isBookReaderRoute = computed(
  () => route.name === "comic-reader" || route.name === "photo-viewer",
)
const isTrashRoute = computed(() => isLibraryRoute.value && resolveLibraryMode(route) === "trash")
const isHistoryRoute = computed(() => route.name === "history")
/** 书库列表使用紧凑顶栏，阅读器和详情保留各自布局。 */
const isBookLibraryRoute = computed(() => isComicsRoute.value || isPhotosRoute.value)
/** 这些列表共用顶栏的筛选条件、批量操作和图标区。 */
const hasLibraryTools = computed(() => isLibraryRoute.value || isHistoryRoute.value || isBookLibraryRoute.value)
const showPageActions = computed(/* 有页面工具时允许窄屏按组换行。 */ () => hasLibraryTools.value || isActorsRoute.value || isFramesRoute.value)
const pageSearch = computed(() => getPageSearch(route))
const showSpotlight = computed(() => (isHomeRoute.value && includesSource("movie")) || (isLibraryRoute.value && !isTrashRoute.value) || !!pageSearch.value)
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
const useFlushWorkspaceFrame = computed(/* 壳层搜索与页面展示沿用当前浏览类别。 */ () =>
  [
    "home",
    "library",
    "fc2",
    "favorites",
    "tags",
    "trash",
    "actors",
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
      ? "flex h-full min-h-0 min-w-0 flex-col overflow-hidden pt-[var(--app-page-py)] lg:pt-[var(--app-page-py-lg)]"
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
          v-if="isLgUp && !isBookReaderRoute"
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
            :class="{ 'batch-only-header': isTrashRoute || isHistoryRoute, 'frames-header': isFramesRoute, 'books-header': isBookLibraryRoute }"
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
              <LibrarySpotlight :key="viewKey" v-if="showSpotlight" :page="pageSearch" />
              <Button v-if="showHeaderBack" as-child variant="secondary" class="rounded-full">
                <RouterLink :to="headerBackTarget" :title="headerBackLabel" :aria-label="headerBackLabel" data-header-back>
                  <LayoutDashboard data-icon="inline-start" />
                  <span data-tool-label>{{ headerBackLabel }}</span>
                </RouterLink>
              </Button>
            </div>

            <div
              v-if="hasLibraryTools"
              data-shell-movie-tools
              class="flex min-w-0 flex-1 items-center justify-end"
            />
            <div
              v-else
              :data-shell-frame-tools="isFramesRoute ? '' : undefined"
              class="flex min-w-0 flex-1 items-center justify-end gap-2 has-[button]:min-w-11"
            >
              <Badge v-if="pageSearch?.keyword" as-child variant="secondary">
                <button
                  type="button" data-page-search-chip class="min-h-11 max-w-[min(100%,10rem)] lg:min-h-8"
                  :title="pageSearch.keyword" :aria-label="t('library.savedViewClearChipAria', { label: pageSearch.keyword })"
                  @click="router.replace({ query: pageSearch.patch('') })"
                >
                  <span class="min-w-0 truncate">{{ pageSearch.keyword }}</span>
                  <X aria-hidden="true" />
                </button>
              </Badge>
            </div>

            <div
              class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-3 [&_button]:transition-colors"
              :class="{ 'max-md:contents': showPageActions }"
            >
              <div v-if="isFramesRoute" data-shell-frame-tabs class="contents" />
              <ImportMenu class="glass-control -my-[3px] ml-auto shrink-0 rounded-full p-[3px]" />
              <div
                data-shell-actions
                class="glass-control -my-[3px] -mr-[3px] flex shrink-0 items-center gap-2 rounded-full p-[3px]"
                :class="{ 'max-md:ml-auto': showPageActions }"
              >
                <div v-if="hasLibraryTools" data-shell-movie-actions class="contents gap-[inherit]" />
                <div v-else-if="isActorsRoute" data-shell-actor-actions class="contents gap-[inherit]" />
                <div v-else-if="isFramesRoute" data-shell-frame-actions class="contents gap-[inherit]" />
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
                  <component :is="Component" :key="route.name === 'settings' ? 'settings' : viewKey" />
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
        <div id="mobile-library-portal" />
        <aside
          data-shell-mobile-drawer
          class="absolute top-0 bottom-0 left-0 flex w-[var(--app-sidebar-mobile-width)] max-w-full flex-col rounded-r-3xl border-r border-border/60 glass-panel transition-transform duration-200 ease-out"
          :class="mobileSidebarOpen ? 'translate-x-0' : '-translate-x-full shadow-none'"
          role="dialog"
          aria-modal="true"
          :aria-label="t('shell.navDialog')"
        >
          <div class="min-h-0 flex-1 overflow-hidden p-3 pt-4">
            <AppSidebar library-portal="#mobile-library-portal" @navigate="mobileSidebarOpen = false" />
          </div>
        </aside>
      </div>
    </Teleport>

    <DevEnvironmentBadge
      v-if="isDev && !isBookReaderRoute"
      @show-debug-tools="debugOpen = true"
    />
  </div>
</template>

<style>
[data-shell-movie-tools], [data-shell-frame-tools] {
  container: library-tools / inline-size;
  /* 两个 44px 触控区、各自两侧的 3px 内边距和 6px 间距。 */
  --batch-actions-width: calc(2 * (44px + 6px) + 6px);
}

[data-shell-movie-tools] {
  [data-library-filter-chips] {
    justify-content: safe end;
    scrollbar-width: none;

    [data-library-filter-chip] { max-width: min(10rem, 100%); }
  }
}

@media (width < 80rem) {
  [data-shell-header]:has([data-library-search-trigger], [data-shell-movie-tools]) [data-header-back] {
    width: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
}

@media (width < 64rem) {
  [data-shell-movie-tools]:has([data-library-filter-chips]) { min-width: 5rem; }
  [data-shell-movie-tools]:has([data-library-batch-actions]) { min-width: var(--batch-actions-width); }
}

/* 窄屏时将工具胶囊固定在第二行，避免切换批量模式或清除条件时封面跳动。 */
@media (width < 38rem) {
  .books-header:has([data-book-actions], [data-library-batch-actions]) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    [data-shell-actions] { grid-column: 1 / -1; }
  }
}

@media (width < 30rem) {
  .batch-only-header {
    column-gap: 4px;
    [data-shell-actions] { gap: 2px; }

    /* Reserve the same space before and after switching, minus the 44px toggle, divider and two gaps. */
    &:has([data-library-batch-toggle]) [data-shell-movie-tools] { min-width: calc(var(--batch-actions-width) - 49px); }
  }
}

@media (width < 26rem) {
  [data-shell-actions]:has([data-library-saved-view-actions], [data-book-actions], [data-shell-actor-actions], [data-shell-frame-actions]) {
    gap: 4px;
  }
}

@media (width < 23.5rem) {
  .batch-only-header { padding-inline: 8px; }
  .frames-header:has([data-curated-batch-trigger], [data-library-batch-actions]) { padding-right: 8px; }
}

@media (width < 23.25rem) {
  [data-shell-header]:has([data-library-search-trigger]) {
    column-gap: 4px;
    > div:first-child { column-gap: 4px; }
  }

  [data-shell-actions]:has([data-library-saved-view-actions], [data-book-actions], [data-shell-actor-actions], [data-shell-frame-actions]) {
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
  [data-shell-header]:has([data-library-search-trigger], [data-shell-movie-tools]) [data-import-trigger] {
    width: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
  [data-shell-header]:has([data-library-search-trigger], [data-shell-movie-tools]) [data-header-back] { height: 44px; }
}

/* 返回按钮与首列共用页边距，超宽窗口还要计入图库居中的留白。 */
.frames-header {
  --frames-margin: max(0px, (100% - var(--app-page-scrollbar-width) - var(--frames-max-width)) / 2);
  padding-left: max(var(--frames-controls-inset, 0px), var(--app-page-gutter) + var(--frames-margin));

  [data-header-back] { order: -1; }
}

[data-shell-frame-tools] {
  [data-library-batch-actions] { flex-shrink: 0; }
  [data-page-search-chip] { min-width: 44px; flex-shrink: 1; }
}

/* Keep the same wrapping threshold when the trigger and its gap disappear. */
.frames-header:has([data-curated-batch-trigger], [data-library-batch-actions]) [data-shell-frame-tools] {
  --trigger-space: 0px;
  --search-space: 0px;
  min-width: calc(var(--batch-actions-width) + var(--search-space) - var(--trigger-space));
  &:has([data-page-search-chip]) { --search-space: 52px; }
  &:not(:has([data-library-batch-actions])) {
    --trigger-space: 52px;
    @media (width < 30rem) { --trigger-space: 46px; }
    @media (width >= 64rem) { --trigger-space: 44px; }
  }
}

/* Reserve space for selection controls and the search chip beside the gallery views. */
@media (width < 72rem) {
  .frames-header [data-import-trigger] {
    width: 44px;
    padding-inline: 0;
    [data-tool-label] { display: none; }
  }
}

@media (width < 30rem) {
  .frames-header:has([data-curated-batch-trigger], [data-library-batch-actions]) {
    column-gap: 4px;
    [data-shell-frame-tools], [data-shell-actions] { order: 1; }
    [data-shell-actions] { gap: 2px; }
  }
}

/* Account for the back link, translations, optional Agent and the sidebar width. */
@container library-tools (width < 38rem) {
  [data-library-batch-actions] button {
    width: 44px;
    @media (width >= 64rem) { width: 36px; }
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
    }

    .shell-scroll, [data-page-results] :is(.page-scroll, .page-scroll-inset) {
      isolation: isolate;
      padding-top: var(--page-inset);
      scroll-padding-top: var(--page-inset);
    }

    .shell-scroll.page-scroll-inset, [data-actors-page], [data-actor-detail-page] .shell-scroll, #settings-scroll-root {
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

    :is([data-page-overlay="movies"], [data-page-overlay="frames"], [data-page-overlay="books"]) {
      --page-toolbar-top: calc(var(--app-header-min-height) + var(--app-page-top-gap, var(--spacing) * 2));
      --page-toolbar-height: 0px;
      --page-toolbar-gap: 0px;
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
