<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Heart, Play } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useLocalLibraryService, type LocalLibrary, type LocalMovie, type LocalSeries, type LocalView } from "@/services/local-library-service"
import { useLibraryService } from "@/services/library-service"
import LocalMovieWikidata from "./LocalMovieWikidata.vue"
import LocalSeriesDetails from "./LocalSeriesDetails.vue"
import LocalSequenceSelect from "./LocalSequenceSelect.vue"
import LocalSubtitleTrack from "./LocalSubtitleTrack.vue"
import LocalMovieRelink from "./LocalMovieRelink.vue"

const props = defineProps<{ initialMovie?: string, viewId?: string, libraryId: string | null, libraries: Pick<LocalLibrary, "id" | "name">[] }>()
const emit = defineEmits<{ relinked: [] }>()
const service = useLocalLibraryService()
const { playerSettings } = useLibraryService()
const nativeStatus = ref("")
type View = LocalView | "series"
const series = ref<LocalSeries[]>([])
const views: View[] = ["all", "series", "continue", "favorites"]
const view = ref<View>("all")
const { t } = useI18n()
const movies = ref<LocalMovie[]>([])
const total = ref(0)
const offset = ref(0)
const query = ref("")
const playing = ref<LocalMovie | null>(null)
const subtitleFailed = ref(false)
const stream = ref("")
const player = ref<HTMLVideoElement>()
const title = ref("")
const rating = ref<number | string>(0)
const busy = ref(false)
const error = ref("")
let lastPosition = 0

async function search(start = 0, nextView = view.value) {
  if (busy.value) return
  busy.value = true
  error.value = ""
  try {
    await changes
    if (nextView === "series") {
      const result = await service.series(props.libraryId, query.value.trim(), start, props.viewId)
      series.value = result.items
      movies.value = []
      total.value = result.total
    } else {
      const result = await service.movies(props.libraryId, query.value.trim(), start, nextView, props.viewId)
      movies.value = result.items
      series.value = []
      total.value = result.total
    }
    view.value = nextView
    offset.value = start
  } catch {
    error.value = "failed"
  } finally {
    busy.value = false
  }
}
onMounted(async () => {
  await search()
  const initial = movies.value.find(movie => movie.id === props.initialMovie)
  if (initial) select(initial)
})

// Serialize progress updates so a slow earlier write cannot undo a final pause.
let changes = Promise.resolve()
function update(movie: LocalMovie, patch: Parameters<typeof service.edit>[1]) {
  changes = changes.then(async () => {
    await service.edit(movie, patch)
  }).catch(() => { error.value = "failed" })
}
function saveProgress(force: boolean) {
  const video = player.value
  const movie = playing.value
  if (!video || !movie || !Number.isFinite(video.duration) || !video.readyState) return
  const position = video.ended ? video.duration : video.currentTime
  if (position === lastPosition || (!force && Math.abs(position - lastPosition) < 5)) return
  movie.durationSec = video.duration
  movie.positionSec = lastPosition = position
  update(movie, { positionSec: position, durationSec: video.duration })
}
function select(movie: LocalMovie | null) {
  saveProgress(true)
  error.value = ""
  title.value = movie?.title ?? ""
  rating.value = movie?.userRating ?? 0
  // A stable movie ID may point to a different file after a move. Avoid reusing buffered bytes.
  nativeStatus.value = ""
  subtitleFailed.value = false
  stream.value = movie ? service.stream(movie) : ""
  playing.value = movie
  lastPosition = movie?.positionSec ?? 0
}
function back() {
  select(null)
  if (view.value === "series") void search(offset.value)
}
async function changeFile(id: string, source?: string) {
  const current = playing.value
  const libraryId = current?.libraryId ?? source
  if (busy.value || !libraryId || current?.id === id) return
  busy.value = true
  try {
    await changes
    const next = await service.movie(libraryId, id)
    if (playing.value !== current) return
    const listed = movies.value.find(row => row.id === next.id)
    select(listed ? Object.assign(listed, next) : next)
  } catch {
    error.value = "failed"
  } finally {
    busy.value = false
  }
}
function sourceUpdated(result: LocalMovie) {
  const movie = playing.value
  if (!movie || movie.id !== result.id) return
  // Never overwrite an unsaved draft or concurrent playback updates.
  if (title.value === movie.title) title.value = result.title
  movie.title = result.title
  movie.wikidataId = result.wikidataId
  movie.wikidataTitle = result.wikidataTitle
  movie.wikidataDescription = result.wikidataDescription
}
function relinked() {
  select(null)
  emit("relinked")
  void search()
}
async function save() {
  const movie = playing.value
  if (!movie || !title.value.trim() || busy.value) return
  busy.value = true
  try {
    const patch = { ...(title.value.trim() !== movie.title ? { title: title.value.trim() } : {}), userRating: Number(rating.value) }
    await service.edit(movie, patch)
    Object.assign(movie, patch)
    busy.value = false
    back()
  } catch {
    error.value = "failed"
  } finally {
    busy.value = false
  }
}
async function toggleFavorite(movie: LocalMovie) {
  busy.value = true
  error.value = ""
  try {
    const result = await service.edit(movie, { isFavorite: !movie.isFavorite })
    movie.isFavorite = result.isFavorite
  } catch {
    error.value = "failed"
    return
  } finally {
    busy.value = false
  }
  if (view.value === "favorites" && !movie.isFavorite) {
    await search(movies.value.length === 1 ? Math.max(0, offset.value - 20) : offset.value)
  }
}
async function playNative() {
  const movie = playing.value
  if (!movie || busy.value) return
  busy.value = true
  nativeStatus.value = ""
  try {
    player.value?.pause()
    saveProgress(true)
    await changes
    await service.nativePlay(movie)
    nativeStatus.value = "nativeStarted"
  } catch {
    nativeStatus.value = "nativeFailed"
  } finally {
    busy.value = false
  }
}
function resume() {
  const video = player.value
  if (video && lastPosition > 0 && lastPosition < video.duration) video.currentTime = lastPosition
}
onBeforeUnmount(() => saveProgress(true))
</script>

<template>
  <div class="min-w-0 space-y-4" :aria-busy="busy">
    <p v-if="error" role="alert" class="text-sm text-destructive">{{ t(`localLibrary.${error}`) }}</p>
    <template v-if="playing">
      <h2 class="break-words text-lg font-semibold">{{ playing.title }}</h2>
      <video :key="playing.id" ref="player" class="aspect-video max-h-[60vh] w-full rounded-lg bg-muted" controls playsinline autoplay
        :src="stream" @loadedmetadata="resume" @pause="saveProgress(true)" @ended="saveProgress(true)"
        @timeupdate="saveProgress(false)" @error="error = 'unavailable'">
        <LocalSubtitleTrack v-if="playing.hasSubtitle" :movie="playing" @unavailable="subtitleFailed = true" />
      </video>
      <p v-if="subtitleFailed" role="status" class="text-sm text-muted-foreground">{{ t('localLibrary.subtitleFailed') }}</p>
      <LocalSequenceSelect :movie="playing" :disabled="busy || title !== playing.title || Number(rating) !== playing.userRating" @change="changeFile" />
      <details v-if="playerSettings.nativePlayerEnabled" :key="`native-${playing.id}`" data-local-native class="space-y-2 text-sm">
        <summary class="cursor-pointer text-muted-foreground">{{ t('localLibrary.native') }}</summary>
        <p>{{ t('localLibrary.nativeHint') }}</p>
        <Button variant="outline" class="max-sm:min-h-11" :disabled="busy" @click="playNative">{{ t('localLibrary.nativeOpen') }}</Button>
        <p v-if="nativeStatus" role="status">{{ t(`localLibrary.${nativeStatus}`) }}</p>
      </details>
      <LocalMovieRelink v-if="error === 'unavailable'" :movie="playing" @linked="relinked" />
      <p v-if="playing.hasNfo" class="break-all text-sm text-muted-foreground">{{ ['NFO', playing.year, playing.externalId].filter(Boolean).join(' · ') }}</p>
      <LocalMovieWikidata v-if="playing.allowWikidata" :key="playing.id" :movie="playing" :disabled="busy || title !== playing.title" @updated="sourceUpdated" />
      <form class="flex flex-wrap items-end gap-2" @submit.prevent="save">
        <label class="min-w-0 flex-1 basis-44 text-sm">{{ t('localLibrary.movieTitle') }}<Input v-model="title" required /></label>
        <label class="w-24 text-sm">{{ t('localLibrary.rating') }}<Input v-model="rating" type="number" min="0" max="5" step="0.5" required /></label>
        <Button type="submit" :disabled="busy || !title.trim()">{{ t('localLibrary.save') }}</Button>
      </form>
      <Button variant="outline" :disabled="busy" @click="back">{{ t('localLibrary.back') }}</Button>
    </template>
    <template v-else>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap gap-1" role="group" :aria-label="t('localLibrary.title')">
          <Button v-for="key in views" :key="key" :variant="view === key ? 'secondary' : 'ghost'"
            size="sm" class="max-sm:min-h-11" :disabled="busy" :aria-pressed="view === key" @click="search(0, key)">
            {{ t(`localLibrary.${key}`) }}
          </Button>
        </div>
        <form class="flex min-w-0 flex-1 basis-60 gap-2 sm:max-w-sm" @submit.prevent="search()">
          <Input v-model="query" type="search" :aria-label="t('localLibrary.search')" :placeholder="t('localLibrary.search')" />
          <Button type="submit" class="h-11 sm:h-10" :disabled="busy">{{ t('localLibrary.submit') }}</Button>
        </form>
      </div>
      <p v-if="busy && !total" role="status">{{ t('localLibrary.loading') }}</p>
      <Button v-else-if="error" variant="outline" :disabled="busy" @click="search(offset)">{{ t('localLibrary.retry') }}</Button>
      <p v-else-if="!total" class="py-8 text-center text-sm text-muted-foreground" role="status">{{ t('localLibrary.noResults') }}</p>
      <ul v-if="view === 'series'" class="divide-y divide-border">
        <li v-for="row in series" :key="row.id" class="py-2">
          <LocalSeriesDetails :series="row" :disabled="busy" :source="!libraryId ? libraries.find(lib => lib.id === row.libraryId)?.name : undefined" @play="changeFile($event, row.libraryId)" />
        </li>
      </ul>
      <ul v-else class="divide-y divide-border">
        <li v-for="movie in movies" :key="movie.id" class="flex min-w-0 items-center gap-2 py-1">
          <Button variant="ghost" class="h-auto min-h-11 min-w-0 flex-1 justify-start gap-3" :disabled="busy" @click="select(movie)">
            <img v-if="movie.hasPoster" class="h-16 w-11 shrink-0 rounded-md object-cover" loading="lazy" alt=""
              :src="service.poster(movie)" @error="movie.hasPoster = false" />
            <Play v-else class="text-primary" aria-hidden="true" />
            <span class="min-w-0 flex-1 text-left">
              <span class="block truncate">{{ movie.title }} <span class="text-muted-foreground">{{ movie.year }}</span></span>
              <span v-if="!libraryId" class="block truncate text-xs text-muted-foreground">{{ libraries.find(lib => lib.id === movie.libraryId)?.name }}</span>
              <progress v-if="movie.positionSec > 0 && movie.durationSec > movie.positionSec" class="mt-1 block h-1 w-full max-w-36 accent-primary"
                :aria-label="t('localLibrary.continue')" :value="movie.positionSec" :max="movie.durationSec" />
            </span>
            <span v-if="movie.userRating" class="text-muted-foreground">{{ movie.userRating }}/5</span>
          </Button>
          <Button variant="ghost" size="icon" class="max-sm:size-11" :disabled="busy" :aria-pressed="movie.isFavorite"
            :aria-label="t('localLibrary.favorite')" @click="toggleFavorite(movie)">
            <Heart :class="movie.isFavorite && 'fill-current text-primary'" />
          </Button>
        </li>
      </ul>
      <div class="flex items-center justify-between text-sm">
        <Button variant="outline" size="sm" :disabled="busy || !offset" @click="search(offset - 20)">{{ t('localLibrary.previous') }}</Button>
        {{ t(view === 'series' ? 'localLibrary.seriesCount' : 'localLibrary.count', { n: total }) }}
        <Button variant="outline" size="sm" :disabled="busy || offset + movies.length + series.length >= total" @click="search(offset + 20)">{{ t('localLibrary.next') }}</Button>
      </div>
    </template>
  </div>
</template>
