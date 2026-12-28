<script setup lang="ts">
import { provide, ref } from "vue"
import { createMemoryHistory, createRouter, routerKey } from "vue-router"
import type { Movie } from "@/domain/movie/types"
import type { WishlistItem } from "@/domain/wishlist/types"
import type { SpecimenStateId } from "../types"
import ActorLibraryCard from "@/components/jav-library/ActorLibraryCard.vue"
import MovieCard from "@/components/jav-library/MovieCard.vue"
import LibraryFilterChips from "@/components/jav-library/LibraryFilterChips.vue"
import LibraryBatchToggle from "@/components/jav-library/LibraryBatchToggle.vue"
import MovieRatingStars from "@/components/jav-library/MovieRatingStars.vue"
import MovieReleaseBadge from "@/components/jav-library/MovieReleaseBadge.vue"
import WishlistCard from "@/components/jav-library/wishlist/WishlistCard.vue"
import CuratedFrameEmptyState from "@/components/jav-library/CuratedFrameEmptyState.vue"
import BookCardTagRow from "@/components/jav-library/books/BookCardTagRow.vue"
import BookRatingCard from "@/components/jav-library/books/BookRatingCard.vue"
import SettingsScopeBadge from "@/components/jav-library/settings/SettingsScopeBadge.vue"
import TaskItemsPagination from "@/components/jav-library/TaskItemsPagination.vue"
import TaskProcessingItem from "@/components/jav-library/TaskProcessingItem.vue"
import TaskStatusBadge from "@/components/jav-library/TaskStatusBadge.vue"
import TaskStageNode from "@/components/jav-library/TaskStageNode.vue"
import ConnectionRow from "@/desktop-connection/ConnectionRow.vue"
import { connectionMessages } from "@/desktop-connection/messages"
import { useI18n } from "vue-i18n"

defineOptions({ inheritAttrs: false })
const props = defineProps<{ kind: string; state: SpecimenStateId }>()
if (props.kind === "actor") {
  provide(routerKey, createRouter({ history: createMemoryHistory(), routes: [
    { path: "/actor/:actorName", name: "actor-detail", component: ActorLibraryCard },
  ] }))
}
if (props.kind === "connection") {
  const { mergeLocaleMessage } = useI18n()
  for (const [locale, messages] of Object.entries(connectionMessages)) mergeLocaleMessage(locale, messages)
}
const movie = ref<Movie>({
  id: "board-film", code: "DEMO-01", title: "星空与海 · Across the Sea", studio: "Studio",
  actors: ["Lin"], tags: ["自然", "旅行", "风景", "摄影"], userTags: [], runtimeMinutes: 95,
  rating: 4.5, summary: "", isFavorite: false, addedAt: "2026-01-01", location: "",
  resolution: "4K", year: 2026, tone: "", coverClass: "bg-muted",
})
const wish: WishlistItem = {
  id: "board-wish", code: "DEMO-02", metadata: { title: "午夜列车", actors: ["Lin"], summary: "", tags: [],
    studio: "", releaseDate: "2026-01-01", runtimeMinutes: 90, provider: "", homepage: "" },
  status: "pending", enrichmentState: "ready", completed: false, note: "", version: 1,
  error: "", createdAt: "", updatedAt: "", movieIds: [], assets: [],
}
const checked = ref(props.kind === "frames" || props.state === "selected")
const rating = ref<number | null>(3.5)
const page = ref(25)
const filters = ref(["4K", "2026", "自然风光", "电影原声与现场演出"])
const current = ref(props.state === "selected")
const saved = ref(true)
</script>

<template>
  <div class="w-full">
    <LibraryFilterChips v-if="kind === 'chips'" :chips="filters.map(label => ({ key: label, label, clear: () => filters = filters.filter(item => item !== label) }))" />
    <LibraryBatchToggle v-else-if="kind === 'batch'" :disabled="state === 'disabled'" />
    <MovieCard v-else-if="kind === 'movie'" :movie="movie" :batch-mode="state === 'selected'" :batch-checked="checked" show-card-actions show-favorite
      @toggle-favorite="movie.isFavorite = $event.nextValue" @toggle-batch-select="checked = !checked" />
    <ActorLibraryCard v-else-if="kind === 'actor'" :actor="{ name: 'Lin Song', movieCount: 24 }" compact />
    <WishlistCard v-else-if="kind === 'wish'" :item="wish" />
    <MovieReleaseBadge v-else-if="kind === 'release'" :release-date="state === 'empty' ? undefined : '2025-01-01'" />
    <MovieRatingStars v-else-if="kind === 'rating'" :model-value="rating ?? 0" :disabled="state === 'disabled'" @commit="rating = $event" />
    <CuratedFrameEmptyState v-else-if="kind === 'frames'" :variant="checked ? 'filtered' : 'library'" :show-clear-filter="checked" @clear-filter="checked = false" />
    <BookCardTagRow v-else-if="kind === 'tags'" :tags="state === 'empty' ? [] : movie.tags" :rating="4.5" />
    <BookRatingCard v-else-if="kind === 'book-rating'" :rating="rating" :disabled="state === 'disabled'" @commit="rating = $event" />
    <SettingsScopeBadge v-else-if="kind === 'scope'" scope="mixed" />
    <TaskProcessingItem v-else-if="kind === 'item'" title="字幕校对 · 第三章" :warning="state === 'error'" :status="state === 'error' ? '失败' : '处理中'" />
    <TaskItemsPagination v-else-if="kind === 'pages'" :offset="page" :total="125" :disabled="state === 'disabled'" @change="page = $event" />
    <div v-else-if="kind === 'status'" class="flex flex-wrap items-center gap-2">
      <TaskStatusBadge v-for="status in ['queued', 'running', 'succeeded', 'partial', 'failed', 'cancelled'] as const" :key="status" :state="status" />
    </div>
    <div v-else-if="kind === 'stage'" class="flex items-center gap-3">
      <TaskStageNode v-for="status in ['pending', 'running', 'success', 'error', 'paused'] as const" :key="status" :state="status" />
    </div>
    <ul v-else-if="kind === 'connection'">
      <ConnectionRow name="Curated Studio" url="https://studio.example.invalid" :disabled="state === 'disabled'" :saved="saved" :current="current" @connect="current = true" @forget="saved = false" />
    </ul>
  </div>
</template>
