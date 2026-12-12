<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Heart, Play } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog"
import { localLibraryService as service, type LocalLibrary, type LocalMovie } from "@/services/adapters/web/web-local-library-service"

const props = defineProps<{ library: LocalLibrary }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const movies = ref<LocalMovie[]>([])
const total = ref(0)
const offset = ref(0)
const query = ref("")
const playing = ref<LocalMovie | null>(null)
const player = ref<HTMLVideoElement>()
const title = ref("")
const rating = ref<number | string>(0)
const busy = ref(false)
const error = ref("")
let lastPosition = 0

async function search(start = 0) {
  if (busy.value) return
  busy.value = true
  error.value = ""
  try {
    const result = await service.movies(props.library.id, query.value.trim(), start)
    movies.value = result.items
    total.value = result.total
    offset.value = start
  } catch {
    error.value = "failed"
  } finally {
    busy.value = false
  }
}
onMounted(() => { void search() })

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
  const position = video.ended ? 0 : video.currentTime
  if (position === lastPosition || (!force && Math.abs(position - lastPosition) < 5)) return
  movie.positionSec = lastPosition = position
  update(movie, { positionSec: position, durationSec: video.duration })
}
function select(movie: LocalMovie | null) {
  saveProgress(true)
  error.value = ""
  title.value = movie?.title ?? ""
  rating.value = movie?.userRating ?? 0
  playing.value = movie
  lastPosition = movie?.positionSec ?? 0
}
async function save() {
  const movie = playing.value
  if (!movie || !title.value.trim() || busy.value) return
  busy.value = true
  try {
    const patch = { ...(title.value.trim() !== movie.title ? { title: title.value.trim() } : {}), userRating: Number(rating.value) }
    await service.edit(movie, patch)
    Object.assign(movie, patch)
    select(null)
  } catch {
    error.value = "failed"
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
  <Dialog :open="true" @update:open="open => { if (!open) emit('close') }">
    <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle class="break-words pr-6">{{ playing?.title ?? library.name }}</DialogTitle>
        <DialogDescription>{{ t('localLibrary.private') }}</DialogDescription>
      </DialogHeader>
      <p v-if="error" role="alert" class="text-sm text-destructive">{{ t(`localLibrary.${error}`) }}</p>
      <template v-if="playing">
        <video ref="player" class="aspect-video w-full rounded-lg bg-muted" controls playsinline autoplay
          :src="service.stream(playing)" @loadedmetadata="resume" @pause="saveProgress(true)" @ended="saveProgress(true)"
          @timeupdate="saveProgress(false)" @error="error = 'unavailable'" />
        <p v-if="playing.hasNfo" class="break-all text-sm text-muted-foreground">NFO · {{ [playing.year, playing.externalId].filter(Boolean).join(' · ') }}</p>
        <form class="flex flex-wrap items-end gap-2" @submit.prevent="save">
          <label class="min-w-0 flex-1 text-sm">{{ t('localLibrary.movieTitle') }}<Input v-model="title" required /></label>
          <label class="w-24 text-sm">{{ t('localLibrary.rating') }}<Input v-model="rating" type="number" min="0" max="5" step="0.5" required /></label>
          <Button type="submit" :disabled="busy || !title.trim()">{{ t('localLibrary.save') }}</Button>
        </form>
        <Button variant="outline" :disabled="busy" @click="select(null)">{{ t('localLibrary.back') }}</Button>
      </template>
      <template v-else>
        <form class="flex gap-2" @submit.prevent="search()">
          <Input v-model="query" type="search" :aria-label="t('localLibrary.search')" :placeholder="t('localLibrary.search')" />
          <Button type="submit" :disabled="busy">{{ t('localLibrary.search') }}</Button>
        </form>
        <ul class="divide-y divide-border">
          <li v-for="movie in movies" :key="movie.id" class="flex items-center gap-2 py-1">
            <Button variant="ghost" class="min-w-0 flex-1 justify-start" @click="select(movie)">
              <Play aria-hidden="true" /><span class="truncate">{{ movie.title }}</span>
              <span class="text-muted-foreground">{{ movie.year }}</span>
            </Button>
            <Button variant="ghost" size="icon" :aria-pressed="movie.isFavorite" :aria-label="t('localLibrary.favorite')"
              @click="movie.isFavorite = !movie.isFavorite; update(movie, { isFavorite: movie.isFavorite })">
              <Heart :class="movie.isFavorite && 'fill-current text-primary'" />
            </Button>
          </li>
        </ul>
        <div class="flex items-center justify-between text-sm">
          <Button variant="outline" size="sm" :disabled="busy || !offset" @click="search(offset - 20)">{{ t('localLibrary.previous') }}</Button>
          {{ t('localLibrary.count', { n: total }) }}
          <Button variant="outline" size="sm" :disabled="busy || offset + movies.length >= total" @click="search(offset + 20)">{{ t('localLibrary.next') }}</Button>
        </div>
      </template>
    </DialogContent>
  </Dialog>
</template>
