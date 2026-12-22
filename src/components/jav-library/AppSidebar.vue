<script setup lang="ts">
import type { Component } from "vue"
import { computed, onMounted } from "vue"
import { useI18n } from "vue-i18n"
import {
  Clapperboard,
  ChartNoAxesColumnIncreasing,
  Film,
  History,
  House,
  Images,
  LibraryBig,
  Library,
  RefreshCw,
  Settings2,
  Trash2,
  Users,
} from "lucide-vue-next"
import { RouterLink, useRoute } from "vue-router"
import type { AppPage, LibraryMode } from "@/domain/library/types"
import { Button } from "@/components/ui/button"
import { Separator } from "@/components/ui/separator"
import LibrarySwitcher from "@/components/jav-library/LibrarySwitcher.vue"
import { activeLibraryView, includesSource } from "@/services/library-views"
import { useLibraryViews } from "@/composables/use-library-views"
import SidebarPlaybackEntry from "@/components/jav-library/SidebarPlaybackEntry.vue"
import SidebarTaskEntry from "@/components/jav-library/SidebarTaskEntry.vue"
import { useLocalLibraries } from "@/composables/use-local-libraries"
import { useBackendHealth } from "@/composables/use-backend-health"
import { buildBrowseRouteTarget } from "@/lib/library-query"
import { statusDotClass } from "@/lib/ui/status-tone"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"

const emit = defineEmits<{ navigate: [] }>()
const props = withDefaults(
  defineProps<{
    compact?: boolean
    libraryPortal?: string
  }>(),
  {
    compact: false,
  },
)

interface NavigationItem {
  label: string
  page: AppPage | "local-libraries"
  libraryId?: string
  icon: Component
}

interface SidebarNavGroups {
  browse: NavigationItem[]
  yours: NavigationItem[]
}

interface SidebarNavSection {
  key: "browse" | "yours" | "local"
  title: string
  items: NavigationItem[]
}

const { t, locale } = useI18n()
const route = useRoute()
const { libraries } = useLocalLibraries()
const { localOwners } = useLibraryViews()
const localLibraries = computed(() => libraries.value.filter(lib => !localOwners.value || localOwners.value.has(lib.id)))
const comicService = useComicLibraryService()
const photoService = usePhotoLibraryService()
const {
  useWebApi: backendUseWebApi,
  status: backendStatus,
  probing: backendProbing,
  versionDisplay: backendVersionDisplay,
  checkNow: checkBackendHealth,
} = useBackendHealth()

onMounted(() => {
  void Promise.resolve(comicService.refreshSettings()).catch((error) => {
    console.warn("[sidebar] comic settings refresh failed", error)
  })
  void Promise.resolve(photoService.refreshSettings()).catch((error) => {
    console.warn("[sidebar] photo settings refresh failed", error)
  })
})

const comicLibraryEnabled = computed(() => comicService.comicLibraryEnabled.value)
const photoLibraryEnabled = computed(() => photoService.photoLibraryEnabled.value)

const backendStatusText = computed(() => {
  void locale.value
  switch (backendStatus.value) {
    case "mock":
      return t("nav.backendMock")
    case "checking":
      return t("nav.backendChecking")
    case "online":
      return t("nav.backendOnline")
    case "offline":
      return t("nav.backendOffline")
    default:
      return ""
  }
})

const backendDotClass = computed(() => {
  switch (backendStatus.value) {
    case "checking":
      return "bg-muted-foreground/55 animate-pulse"
    case "online":
      return statusDotClass("success")
    case "offline":
      return statusDotClass("danger")
    case "mock":
      return statusDotClass("warning")
    default:
      return "bg-muted-foreground/40"
  }
})

const backendMetaText = computed(() => {
  if (backendVersionDisplay.value) {
    return backendVersionDisplay.value
  }
  return backendUseWebApi ? null : "mock"
})

const backendAriaLabel = computed(() => {
  const suffix = backendMetaText.value ? `, ${backendMetaText.value}` : ""
  if (backendStatus.value === "online") {
    return backendMetaText.value
      ? `${t("nav.backendLabel")}: ${backendMetaText.value}`
      : t("nav.backendLabel")
  }
  return `${t("nav.backendLabel")}: ${backendStatusText.value}${suffix}`
})

const backendCompactTitle = computed(() => {
  if (backendStatus.value === "online") {
    return backendMetaText.value ?? t("nav.backendLabel")
  }
  return backendMetaText.value
    ? `${backendStatusText.value}\n${backendMetaText.value}`
    : backendStatusText.value
})

const sidebarNavGroups = computed(/* 使用同一导航结构展示影片和 FC2 入口。 */ (): SidebarNavGroups => {
  void locale.value
  const browse: NavigationItem[] = [
    { label: t("nav.home"), page: "home", icon: House },
  ]
  if (includesSource("movie")) browse.push(
    { label: t("nav.library"), page: "library", icon: Film },
    { label: t("nav.fc2"), page: "fc2", icon: Film },
  )

  if (includesSource("comic") && comicLibraryEnabled.value) {
    browse.push({ label: t("nav.comics"), page: "comics", icon: Images })
  }
  if (includesSource("photo") && photoLibraryEnabled.value) {
    browse.push({ label: t("nav.photos"), page: "photos", icon: Images })
  }

  if (activeLibraryView.value) {
    // Global actor, frame and insights endpoints currently cover the entire Server.
    return { browse, yours: includesSource("movie") ? [{ label: t("nav.history"), page: "history", icon: History }] : [] }
  }
  browse.push(
    { label: t("nav.actors"), page: "actors", icon: Users },
    { label: t("nav.trash"), page: "trash", icon: Trash2 },
  )

  return {
    browse,
    yours: [
      { label: t("wishlist.title"), page: "wishlist", icon: LibraryBig },
      { label: t("nav.insights"), page: "insights", icon: ChartNoAxesColumnIncreasing },
      { label: t("nav.curatedFrames"), page: "curated-frames", icon: Clapperboard },
      { label: t("nav.history"), page: "history", icon: History },
    ],
  }
})

const sidebarSections = computed((): SidebarNavSection[] => {
  const groups = sidebarNavGroups.value
  const sections: SidebarNavSection[] = [{ key: "browse", title: t("nav.browse"), items: groups.browse }]
  if (localLibraries.value.length) {
    const items: NavigationItem[] = localLibraries.value.map(lib => ({
      label: lib.name, page: "local-libraries", libraryId: lib.id, icon: Film,
    }))
    if (items.length > 1) items.unshift({ label: activeLibraryView.value?.name ?? t("localLibrary.aggregate"), page: "local-libraries", icon: Library })
    sections.push({ key: "local", title: t("localLibrary.title"), items })
  }
  if (groups.yours.length) sections.push({ key: "yours", title: t("nav.yours"), items: groups.yours })
  return sections
})

const isActive = ({ page, libraryId }: NavigationItem) => {
  if (page === "local-libraries") return route.name === page && (route.params.libraryId || undefined) === libraryId
  if (page === "wishlist") return String(route.name).startsWith("wishlist")
  if (page === "actors") {
    return route.name === "actors" || route.name === "actor-detail"
  }
  if (page === "comics") {
    return ["comics", "comic-detail", "comic-reader"].includes(String(route.name ?? ""))
  }
  if (page === "photos") {
    return ["photos", "photo-detail", "photo-viewer"].includes(String(route.name ?? ""))
  }
  return route.name === page
}

const brandHomeTarget = computed(() => ({ name: "home" as const }))
const brandName = typeof window !== "undefined" && window.javLibrary
  ? "Curated Desktop"
  : "Curated Web"

const getNavigationTarget = ({ page, libraryId }: NavigationItem) => {
  if (page === "local-libraries") return { name: page, params: { libraryId: libraryId ?? "" } }
  if (page === "wishlist") return { name: "wishlist" }
  if (page === "home") {
    return { name: "home" }
  }
  if (page === "settings") {
    return { name: page }
  }
  if (page === "history") {
    return { name: "history" }
  }
  if (page === "insights") {
    return { name: "insights" }
  }
  if (page === "curated-frames") {
    return { name: "curated-frames" }
  }
  if (page === "actors") {
    return { name: "actors" }
  }
  if (page === "comics") {
    return { name: "comics" }
  }
  if (page === "photos") {
    return { name: "photos" }
  }
  return buildBrowseRouteTarget(page as LibraryMode, route.query)
}
</script>

<template>
  <aside
    :data-sidebar-compact="props.compact"
    class="flex h-full min-h-0 w-full min-w-0 flex-col overflow-x-hidden text-sidebar-foreground motion-reduce:transition-none"
    :class="props.compact ? 'px-2 pb-3' : 'px-3.5 pb-3.5'"
  >
    <div v-if="!props.compact" data-sidebar-header class="flex shrink-0 items-center justify-center py-5">
      <RouterLink
        :to="brandHomeTarget"
        data-sidebar-brand-link
        class="font-curated min-w-0 truncate p-1 text-xl leading-6 font-semibold tracking-wide text-primary"
        :title="`${brandName} · ${t('nav.home')}`"
        :aria-label="`${brandName} · ${t('nav.home')}`"
      >
        {{ brandName }}
      </RouterLink>
    </div>

    <LibrarySwitcher :compact="props.compact" :portal="props.libraryPortal" @navigate="emit('navigate')" />

    <!-- Give the focus ring room inside the scrollport without moving the links. -->
    <div class="app-sidebar-scroll -mx-1 min-h-0 min-w-0 flex-1 scroll-py-1 overflow-x-hidden overflow-y-auto overscroll-contain px-1">
      <div class="flex flex-col pt-1.5 pb-1" :class="props.compact ? 'gap-3' : 'gap-5'">
        <template v-for="section in sidebarSections" :key="section.key">
          <section
            class="flex flex-col gap-2"
            :class="{ 'pr-2.5': !props.compact }"
            :aria-label="section.title"
          >
            <span
              class="overflow-hidden text-sm font-medium uppercase tracking-normal text-muted-foreground transition-[opacity,max-height,padding] duration-200 motion-reduce:transition-none"
              :class="props.compact ? 'max-h-0 px-0 opacity-0' : 'max-h-8 px-2 opacity-100'"
              :aria-hidden="props.compact"
            >
              {{ section.title }}
            </span>

            <RouterLink
              v-for="item in section.items"
              :key="item.libraryId ?? item.page"
              :aria-label="item.label"
              :to="getNavigationTarget(item)"
              data-sidebar-nav-link
              :title="props.compact ? item.label : undefined"
              class="group flex min-w-0 items-center outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/60"
              :class="[
                isActive(item)
                  ? 'glass-selected'
                  : 'hover:bg-sidebar-accent/60',
                props.compact
                  ? 'mx-auto size-10 shrink-0 justify-center rounded-full p-0'
                  : 'min-h-10 w-full justify-between rounded-full px-3',
              ]"
            >
              <span
                class="flex min-w-0 items-center overflow-hidden"
                :class="props.compact ? 'justify-center' : 'gap-2 truncate'"
              >
                <component :is="item.icon" class="size-5 shrink-0" data-icon="inline-start" />
                <span
                  class="truncate transition-[opacity,max-width] duration-200 motion-reduce:transition-none"
                  :class="props.compact ? 'max-w-0 opacity-0' : 'max-w-[10rem] opacity-100'"
                  :aria-hidden="props.compact"
                >
                  {{ item.label }}
                </span>
              </span>
            </RouterLink>
          </section>
        </template>
      </div>
    </div>

    <Separator
      class="my-2.5 shrink-0 bg-sidebar-border/80"
      :class="props.compact ? 'mx-auto w-10' : ''"
    />

    <SidebarPlaybackEntry :compact="props.compact" />
    <SidebarTaskEntry :compact="props.compact" />

    <section
      v-if="!props.compact"
      class="mb-2 flex min-w-0 flex-col gap-2"
    >
      <div
        class="flex min-w-0 items-center gap-2 rounded-2xl border border-border/60 glass-card px-3 py-2"
        role="status"
        :aria-label="backendAriaLabel"
        :aria-live="backendUseWebApi ? 'polite' : 'off'"
      >
        <span class="mt-0.5 size-2 shrink-0 rounded-full" :class="backendDotClass" aria-hidden="true" />
        <div class="min-w-0 flex-1">
          <div
            v-if="backendStatus !== 'online'"
            class="truncate text-xs text-muted-foreground"
          >
            {{ backendStatusText }}
          </div>
          <div
            v-if="backendMetaText"
            class="truncate text-muted-foreground/80"
            :class="backendStatus === 'online' ? 'text-xs' : 'text-[11px]'"
            :title="backendMetaText"
          >
            {{ backendMetaText }}
          </div>
        </div>
        <Button
          v-if="backendUseWebApi"
          type="button"
          variant="ghost"
          size="icon"
          class="size-8 shrink-0 rounded-xl text-muted-foreground hover:text-foreground"
          :title="t('nav.backendRecheck')"
          :aria-label="t('nav.backendRecheck')"
          :disabled="backendProbing"
          @click="checkBackendHealth"
        >
          <RefreshCw
            class="size-4"
            :class="{ 'motion-safe:animate-spin': backendProbing }"
          />
        </Button>
      </div>
    </section>

    <div
      v-else
      class="mb-2 flex w-full shrink-0 items-center justify-center"
      role="status"
      :aria-label="backendAriaLabel"
      :aria-live="backendUseWebApi ? 'polite' : 'off'"
    >
      <span
        class="size-2.5 shrink-0 rounded-full"
        :class="backendDotClass"
        :title="backendCompactTitle"
      />
    </div>

    <RouterLink
      data-sidebar-nav-link
      :to="{ name: 'settings' }"
      :title="props.compact ? t('nav.settings') : undefined"
      class="group flex min-w-0 items-center outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/60"
      :class="[
        route.name === 'settings'
          ? 'glass-selected'
          : 'hover:bg-sidebar-accent/60',
        props.compact
          ? 'mx-auto size-10 shrink-0 justify-center rounded-full p-0'
          : 'min-h-10 w-full justify-between rounded-full px-3',
      ]"
    >
      <span
        class="flex min-w-0 items-center overflow-hidden"
        :class="props.compact ? 'justify-center' : 'gap-2 truncate'"
      >
        <Settings2 class="size-5 shrink-0" data-icon="inline-start" />
        <span
          class="truncate transition-[opacity,max-width] duration-200 motion-reduce:transition-none"
          :class="props.compact ? 'max-w-0 opacity-0' : 'max-w-[10rem] opacity-100'"
          :aria-hidden="props.compact"
        >
          {{ t("nav.settings") }}
        </span>
      </span>
    </RouterLink>
  </aside>
</template>

<style scoped>
.glass-selected {
  --glass-selection: var(--sidebar-accent);
  --glass-selected-ink: var(--primary);
}

.app-sidebar-scroll {
  scrollbar-width: none;
}

.app-sidebar-scroll::-webkit-scrollbar {
  display: none;
}
</style>
