<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { onKeyStroke } from "@vueuse/core"
import { useI18n } from "vue-i18n"
import { useRoute, useRouter } from "vue-router"
import { ArrowRight, CornerDownLeft, Film, Layers, Search, Tag, UserRound, X } from "lucide-vue-next"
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

const { t } = useI18n()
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
const results = computed(() => open.value && needle.value ? searchLibraryIndex(index.value, needle.value) : [])
const icons = { series: Layers, movie: Film, actor: UserRound, tag: Tag }
const headings = {
  series: "shell.searchSeries", movie: "shell.searchMovies", actor: "shell.searchSuggestActors", tag: "shell.searchSuggestTags",
}

watch(() => route.fullPath, () => { open.value = false })
watch(open, visible => {
  if (visible) {
    const q = getLibrarySearchQuery(route.query)
    draft.value = seriesFromSearch(q) || q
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
  const item = results.value[position]
  if (!needle.value) return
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
        :aria-label="t('shell.searchLibrary')" aria-keyshortcuts="Control+K Meta+K"
        :title="`${t('shell.searchLibrary')} (⌘ K / Ctrl K)`"
      >
        <Search class="size-5" aria-hidden="true" />
      </Button>
    </DialogTrigger>
    <DialogContent
      class="top-[min(16dvh,8rem)] flex max-h-[78dvh] min-w-0 origin-top translate-y-0 flex-col gap-3 border-0 bg-transparent p-0 shadow-none backdrop-filter-none transition-none sm:max-w-[44rem]"
      :show-close-button="false" :aria-describedby="undefined" data-library-spotlight
      @click.self="open = false"
    >
      <DialogTitle class="sr-only">{{ t('shell.searchLibrary') }}</DialogTitle>
      <div
        data-spotlight-bar
        class="glass-panel flex shrink-0 items-center gap-3 rounded-full border border-input py-1.5 pr-2 pl-5 sm:py-3 sm:pr-3 sm:pl-6"
      >
        <Search aria-hidden="true" class="size-5 shrink-0 text-muted-foreground sm:size-6" />
        <Input
          v-model="draft" autocomplete="off" role="combobox" aria-autocomplete="list"
          class="min-w-0 flex-1 rounded-none border-0 bg-transparent p-0 shadow-none focus-visible:ring-0 sm:text-xl md:text-xl"
          :placeholder="t('shell.searchLibraryPlaceholder')" :aria-label="t('shell.searchLibraryPlaceholder')"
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
        v-show="needle || library.loadError.value || !library.moviesLoaded.value"
        ref="list" data-spotlight-results
        class="glass-panel min-h-0 overflow-y-auto overscroll-contain rounded-3xl border p-2 sm:rounded-[1.75rem]"
      >
        <div v-if="library.loadError.value" role="alert" class="flex items-center justify-between gap-2 p-3 text-sm">
          {{ library.loadError.value }}
          <Button variant="outline" @click="library.reloadMoviesFromApi()">{{ t('common.reload') }}</Button>
        </div>
        <p v-else-if="!library.moviesLoaded.value" role="status" class="p-3 text-sm text-muted-foreground">{{ t('common.loading') }}</p>
        <div v-show="needle" id="library-search-suggest-list" role="listbox" :aria-label="t('shell.searchSuggestPanel')">
          <template v-for="(item, i) in results" :key="i">
            <div v-if="results[i - 1]?.kind !== item.kind" role="presentation" class="px-3 pt-3 pb-1 text-xs font-medium text-muted-foreground">
              {{ t(headings[item.kind]) }}
            </div>
            <button
              :id="`library-match-${i}`" type="button" role="option" tabindex="-1" :aria-selected="i === active" :data-search-kind="item.kind"
              class="flex min-h-12 w-full items-center gap-3 rounded-2xl px-3 py-2 text-left text-sm aria-selected:bg-primary/12"
              @pointermove="active = i" @mousedown.prevent @click="choose(i)"
            >
              <component :is="icons[item.kind]" class="size-4 shrink-0" :class="i === active ? 'text-primary' : 'text-muted-foreground'" aria-hidden="true" />
              <span class="min-w-0 flex-1">
                <span class="block truncate font-medium">{{ item.label || (item.kind === 'movie' ? item.title : '') }}</span>
                <span v-if="item.kind === 'movie' && item.label" class="block truncate text-xs text-muted-foreground">{{ item.title }}</span>
              </span>
              <span v-if="home && item.category === 'fc2' && item.kind !== 'movie' && item.kind !== 'series'" class="text-xs text-muted-foreground">FC2</span>
              <span v-if="item.kind !== 'movie'" class="text-xs text-muted-foreground">{{ t('shell.searchCount', { count: item.count }) }}</span>
              <CornerDownLeft class="size-4 shrink-0 text-primary" :class="{ invisible: i !== active }" aria-hidden="true" />
            </button>
          </template>
          <p v-if="!results.length && library.moviesLoaded.value && !library.loadError.value" role="status" class="p-3 text-sm text-muted-foreground">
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
