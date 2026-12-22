<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { RouterLink } from "vue-router"
import { useI18n } from "vue-i18n"
import { BookOpen, ChevronRight, Film, Images } from "lucide-vue-next"
import { activeLibraryView, includesSource } from "@/services/library-views"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"
import { useLocalLibraries } from "@/composables/use-local-libraries"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import { resolveMediaUrl } from "@/api/media-url"

const { t } = useI18n()
const comic = useComicLibraryService()
const photo = usePhotoLibraryService()
const local = useLocalLibraryService()
const { libraries } = useLocalLibraries()
const films = ref<LocalMovie[]>([])
const failed = ref(false)
const showComics = computed(() => comic.comicLibraryEnabled.value && includesSource("comic"))
const showPhotos = computed(() => photo.photoLibraryEnabled.value && includesSource("photo"))
const showLocal = computed(() => libraries.value.length > 0 && includesSource("local"))
watch([showComics, showPhotos, showLocal, activeLibraryView], async ([books, albums, movies, view], _, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  failed.value = false
  films.value = []
  const tasks = []
  if (books) tasks.push(comic.ensureComicsLoaded())
  if (albums) tasks.push(photo.ensurePhotosLoaded())
  if (movies) tasks.push(local.movies(null, "", 0, "all", view?.id).then(result => {
    if (!stale) films.value = result.items.slice(0, 6)
  }))
  const results = await Promise.allSettled(tasks)
  if (!stale) failed.value = results.some(result => result.status === "rejected")
}, { immediate: true })

const rows = computed(() => [
  { visible: showLocal.value, name: "local-libraries", title: t("libraryView.local"), icon: Film,
    items: films.value.map(movie => ({ id: movie.id, title: movie.title, coverUrl: movie.hasPoster ? local.poster(movie) : "",
      to: { name: "local-libraries", params: { libraryId: movie.libraryId }, query: { movie: movie.id } } })) },
  { visible: showComics.value, name: "comics", title: t("nav.comics"), icon: BookOpen,
    items: comic.comics.value.slice(0, 6).map(book => ({ ...book, to: { name: "comic-detail", params: { id: book.id } } })) },
  { visible: showPhotos.value, name: "photos", title: t("nav.photos"), icon: Images,
    items: photo.photos.value.slice(0, 6).map(book => ({ ...book, to: { name: "photo-detail", params: { id: book.id } } })) },
].filter(row => row.visible))
</script>

<template>
  <section v-for="row in rows" :key="row.name" class="flex flex-col gap-4" :data-home-source="row.name">
    <h2 class="text-lg font-semibold sm:text-xl">
      <RouterLink :to="{ name: row.name }" class="inline-flex min-h-11 items-center gap-2 hover:text-primary sm:min-h-8">
        {{ row.title }}<ChevronRight class="size-5" />
      </RouterLink>
    </h2>
    <div v-if="row.items.length" class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
      <RouterLink v-for="item in row.items" :key="item.id" :to="item.to" class="group min-w-0 space-y-2">
        <div class="flex aspect-[4/5] items-center justify-center overflow-hidden rounded-2xl border bg-muted group-hover:border-primary">
          <img v-if="item.coverUrl" class="size-full object-cover" loading="lazy" :src="resolveMediaUrl(item.coverUrl)" alt="" />
          <component :is="row.icon" v-else class="size-8 text-muted-foreground" />
        </div>
        <p class="truncate text-sm font-medium">{{ item.title }}</p>
      </RouterLink>
    </div>
  </section>
  <p v-if="failed" role="alert" class="text-sm text-destructive">{{ t('localLibrary.failed') }}</p>
</template>
