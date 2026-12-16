<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue"
import { onKeyStroke } from "@vueuse/core"
import { useI18n } from "vue-i18n"
import { useRoute, useRouter } from "vue-router"
import { ArrowRight, BookOpen, Bookmark, CornerDownLeft, Film, Image, Images, Layers, Search, Tag, UserRound, X } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Dialog, DialogClose, DialogContent, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { armHomeDetailReturnRestore } from "@/composables/use-home-scroll-preserve"
import { useLibraryService } from "@/services/library-service"
import { buildLibrarySearchIndex, searchLibraryIndex } from "@/lib/library-search-suggestions"
import { getLibrarySearchQuery, resolveLibraryMode } from "@/lib/library-query"
import { isFC2MovieCode, moviesInBrowseCategory } from "@/lib/movie-category"
import { seriesFromSearch } from "@/lib/movie-search"
import { buildDetailRouteFromBrowse } from "@/lib/navigation-intent"
import type { PageSearch } from "@/lib/page-search"
import type { PageMatch } from "@/lib/page-search-suggestions"

const props = defineProps<{ page?: PageSearch }>()
const { t } = useI18n()
const label = computed(() => props.page ? t("shell.searchPage", { page: t(props.page.heading) }) : t("shell.searchLibrary"))
const placeholder = computed(() => t(props.page?.placeholder ?? "shell.searchLibraryPlaceholder"))
const route = useRoute()
const router = useRouter()
const library = useLibraryService()
const open = ref(false)
const draft = ref("")
const active = ref(0)
const list = ref<HTMLElement>()
const home = computed(() => route.name === "home")
const mode = computed(() => resolveLibraryMode(route))
const needle = computed(() => draft.value.trim())
const index = computed(() => {
  const movies = library.movies.value
  if (home.value) return buildLibrarySearchIndex(movies)
  const category = moviesInBrowseCategory(movies, mode.value)
  return buildLibrarySearchIndex(mode.value === "favorites" ? category.filter(m => m.isFavorite) : category)
})
const pageMatches = shallowRef<PageMatch[]>([])
const pending = ref(false)
const failed = ref(false)
const retry = ref(0)
const loading = computed(() => props.page ? pending.value : !library.moviesLoaded.value)
const error = computed(() => props.page ? (failed.value ? t("shell.searchFailed") : "") : library.loadError.value)
const movieMatches = computed(() => open.value && needle.value && !props.page
  ? searchLibraryIndex(index.value, needle.value) : [])
const icons = {
  series: Layers, movie: Film, actor: UserRound, tag: Tag,
  actors: UserRound, comics: BookOpen, photos: Images, "curated-frames": Image, wishlist: Bookmark,
}
const headings = {
  series: "shell.searchSeries", movie: "shell.searchMovies", actor: "shell.searchSuggestActors", tag: "shell.searchSuggestTags",
}

const results = computed(() => {
  const page = props.page
  if (page) return pageMatches.value.map(item => ({ ...item, heading: page.heading, fc2: false }))
  return movieMatches.value.map(item => ({
    kind: item.kind, heading: headings[item.kind], label: item.label,
    title: item.kind === "movie" ? item.title : undefined,
    count: item.kind !== "movie" ? item.count : undefined,
    fc2: home.value && item.category === "fc2" && (item.kind === "actor" || item.kind === "tag"),
  }))
})

// Invalidate both the debounce timer and in-flight results on edit, dismissal or navigation.
watch([open, needle, () => props.page, retry], ([visible, q, page], _, onCleanup) => {
  pageMatches.value = []
  failed.value = false
  pending.value = Boolean(visible && q && page)
  if (!visible || !q || !page) return
  let cancelled = false
  const { query, fullPath } = route
  const timer = setTimeout(async () => {
    try {
      const { searchPage } = await import("@/lib/page-search-suggestions")
      if (cancelled) return
      const matches = await searchPage(page.scope, q, query, fullPath)
      if (!cancelled) pageMatches.value = matches
    } catch {
      if (!cancelled) failed.value = true
    } finally {
      if (!cancelled) pending.value = false
    }
  }, 200)
  onCleanup(() => {
    cancelled = true
    clearTimeout(timer)
  })
})

watch(() => route.fullPath, () => { open.value = false })
watch(open, visible => {
  if (visible) {
    const q = getLibrarySearchQuery(route.query)
    draft.value = props.page?.keyword ?? (seriesFromSearch(q) || q)
  }
})
watch(results, () => {
  active.value = 0
  if (list.value) list.value.scrollTop = 0
})

onKeyStroke(["k", "K"], event => {
  if (!(event.metaKey || event.ctrlKey) || event.isComposing || event.defaultPrevented) return
  if (document.querySelector('[role="dialog"][data-state="open"], [aria-hidden="false"] > [data-shell-mobile-drawer]') && !open.value) return
  event.preventDefault()
  open.value = true
})

function choose(position: number) {
  if (!needle.value) return
  if (props.page) {
    const match = pageMatches.value[position]
    open.value = false
    if (match && "to" in match) void router.push(match.to)
    else void router.replace({ query: props.page.patch(match?.filter ?? needle.value) })
    return
  }
  const item = movieMatches.value[position]
  const name = home.value ? item?.category ?? (isFC2MovieCode(needle.value) ? "fc2" : "library") : mode.value
  open.value = false
  if (item?.kind === "movie") {
    if (home.value) armHomeDetailReturnRestore()
    void router.push(home.value
      ? { name: "detail", params: { id: item.movieId }, query: { back: "home", browse: name } }
      : buildDetailRouteFromBrowse(item.movieId, route.query, name))
    return
  }
  const query = !item ? { q: needle.value }
    : item.kind === "series" ? { q: `series:${item.label}` }
    : { [item.kind]: item.label }
  const { sort, tab } = route.query
  void router.push({ name, query: { sort, tab, ...query } })
}

function handleKey(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || !needle.value) return
  if (event.key === "Enter") {
    event.preventDefault()
    choose(active.value)
    return
  }
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return
  event.preventDefault()
  const count = results.value.length + 1
  active.value = (active.value + (event.key === "ArrowDown" ? 1 : -1) + count) % count
  list.value?.querySelector(`#library-match-${active.value}`)?.scrollIntoView({ block: "nearest" })
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child>
      <Button
        type="button" variant="ghost" size="icon" data-library-search-trigger
        class="size-11 rounded-full hover:text-foreground lg:size-9"
        :class="open ? 'glass-control text-foreground' : 'text-muted-foreground'"
        :aria-label="label" aria-keyshortcuts="Control+K Meta+K"
        :title="`${label} (⌘ K / Ctrl K)`"
      >
        <Search class="size-5" aria-hidden="true" />
      </Button>
    </DialogTrigger>
    <DialogContent
      class="top-[min(16dvh,8rem)] flex max-h-[78dvh] min-w-0 origin-top translate-y-0 flex-col gap-3 border-0 bg-transparent p-0 shadow-none backdrop-filter-none transition-none sm:max-w-[44rem]"
      :show-close-button="false" :aria-describedby="undefined" data-library-spotlight
      @click.self="open = false"
    >
      <DialogTitle class="sr-only">{{ label }}</DialogTitle>
      <div
        data-spotlight-bar
        class="glass-panel flex shrink-0 items-center gap-3 rounded-full border border-input py-1.5 pr-2 pl-5 sm:py-3 sm:pr-3 sm:pl-6"
      >
        <Search aria-hidden="true" class="size-5 shrink-0 text-muted-foreground sm:size-6" />
        <Input
          v-model="draft" autocomplete="off" role="combobox" aria-autocomplete="list"
          class="min-w-0 flex-1 rounded-none border-0 bg-transparent p-0 shadow-none focus-visible:ring-0 sm:text-xl md:text-xl"
          :placeholder="placeholder" :aria-label="placeholder"
          aria-controls="library-search-suggest-list" :aria-expanded="!!needle"
          :aria-activedescendant="needle ? `library-match-${active}` : undefined"
          @focus="($event.target as HTMLInputElement).select()" @keydown="handleKey"
        />
        <DialogClose as-child>
          <Button variant="ghost" size="icon" class="size-11 rounded-full text-muted-foreground" :aria-label="t('common.close')">
            <X aria-hidden="true" />
          </Button>
        </DialogClose>
      </div>
      <div
        v-show="needle || error || loading"
        ref="list" data-spotlight-results
        class="glass-panel min-h-0 overflow-y-auto overscroll-contain rounded-3xl border p-2 sm:rounded-[1.75rem]"
      >
        <div v-if="error" role="alert" class="flex items-center justify-between gap-2 p-3 text-sm">
          {{ error }}
          <Button variant="outline" @click="page ? retry++ : library.reloadMoviesFromApi()">{{ t('common.reload') }}</Button>
        </div>
        <p v-else-if="loading" role="status" class="p-3 text-sm text-muted-foreground">{{ t('common.loading') }}</p>
        <div v-show="needle" id="library-search-suggest-list" role="listbox" :aria-label="t('shell.searchSuggestPanel')">
          <template v-for="(item, i) in results" :key="i">
            <div v-if="results[i - 1]?.kind !== item.kind" role="presentation" class="px-3 pt-3 pb-1 text-xs font-medium text-muted-foreground">
              {{ t(item.heading) }}
            </div>
            <button
              :id="`library-match-${i}`" type="button" role="option" tabindex="-1" :aria-selected="i === active" :data-search-kind="item.kind"
              class="flex min-h-12 w-full items-center gap-3 rounded-2xl px-3 py-2 text-left text-sm aria-selected:bg-primary/12"
              @pointermove="active = i" @mousedown.prevent @click="choose(i)"
            >
              <component :is="icons[item.kind]" class="size-4 shrink-0" :class="i === active ? 'text-primary' : 'text-muted-foreground'" aria-hidden="true" />
              <span class="min-w-0 flex-1">
                <span class="block truncate font-medium">{{ item.label || item.title }}</span>
                <span v-if="item.title && item.label" class="block truncate text-xs text-muted-foreground">{{ item.title }}</span>
              </span>
              <span v-if="item.fc2" class="text-xs text-muted-foreground">{{ t('nav.fc2') }}</span>
              <span v-if="item.count != null" class="text-xs text-muted-foreground">{{ t('shell.searchCount', { count: item.count }) }}</span>
              <CornerDownLeft class="size-4 shrink-0 text-primary" :class="{ invisible: i !== active }" aria-hidden="true" />
            </button>
          </template>
          <p v-if="!results.length && !loading && !error" role="status" class="p-3 text-sm text-muted-foreground">
            {{ t('shell.searchSuggestEmpty') }}
          </p>
          <button
            :id="`library-match-${results.length}`" role="option" type="button" tabindex="-1" :aria-selected="active === results.length"
            class="mt-1 flex min-h-12 w-full items-center gap-3 rounded-2xl px-3 text-left text-sm aria-selected:bg-primary/12"
            @pointermove="active = results.length" @mousedown.prevent @click="choose(results.length)"
          >
            <Search class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="flex-1 truncate">{{ t('shell.searchAll', { value: needle }) }}</span>
            <ArrowRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          </button>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>

<style>
/* Desktop macOS pins the sidebar toggle next to the window controls. Reserve
   the trigger's space in the header so the back link also clears both icons. */
@container style(--app-window-toggle-left) {
  [data-shell-header] > div:has(> [data-library-search-trigger])::before {
    content: "";
    width: var(--app-window-toggle-size);
  }

  [data-library-search-trigger] {
    position: fixed;
    top: calc((var(--app-window-controls-height) - var(--app-window-toggle-size)) / 2);
    left: calc(var(--app-window-toggle-left) + var(--app-window-toggle-size) + var(--spacing) * 2);
    -webkit-app-region: no-drag;
  }
}
</style>
