<script setup lang="ts">
import LibraryBatchActions from "@/components/jav-library/LibraryBatchActions.vue"
import AgentSelectionButton from "@/components/jav-library/AgentSelectionButton.vue"
import ExpandableText from "@/components/jav-library/ExpandableText.vue"
import ImportTargetPath from "@/components/jav-library/ImportTargetPath.vue"
import CardAddTagHint from "@/components/jav-library/CardAddTagHint.vue"
import CuratedFrameCard from "@/components/jav-library/CuratedFrameCard.vue"
import CuratedFrameGroupToggle from "@/components/jav-library/CuratedFrameGroupToggle.vue"
import ComicCard from "@/components/jav-library/comics/ComicCard.vue"
import PhotoCard from "@/components/jav-library/photos/PhotoCard.vue"
import BookDetailFacts from "@/components/jav-library/books/BookDetailFacts.vue"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"
import PlayerProgressHoverIndicator from "@/components/jav-library/PlayerProgressHoverIndicator.vue"
import PlayerProgressFrameMarkers from "@/components/jav-library/PlayerProgressFrameMarkers.vue"
import PlayerGlassHeader from "@/components/jav-library/PlayerGlassHeader.vue"
import "@/components/jav-library/task-center.css"
import { Slider } from "@/components/ui/slider"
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
const book = {
  id: "demo-book", title: "蓝色海岸", tags: ["自然", "海岛"], rating: 4, isFavorite: false,
  pageCount: 60, currentPageIndex: 14, addedAt: "2026-01-01", updatedAt: "2026-01-02",
  readStatus: "reading", sourceFileName: "demo.zip", location: "",
}
const frame = { id: "demo-frame", movieId: movie.value.id, code: movie.value.code, positionSec: 20,
  actors: movie.value.actors, tags: movie.value.tags, title: movie.value.title, capturedAt: "2026-01-02" }
const position = ref([30])
const hover = ref(0.7)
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
    <ActorLibraryCard v-else-if="kind === 'actor'" :actor="{ name: 'Lin Song', movieCount: 24, actorId: 'demo-actor' }" compact :batch="state === 'selected'" :selected="checked" @toggle="checked = !checked" />
    <WishlistCard v-else-if="kind === 'wish'" :item="wish" :batch="state === 'selected'" :selected="checked" @toggle="checked = !checked" />
    <LibraryBatchActions v-else-if="kind === 'actions'" :select-visible-disabled="state === 'disabled' || checked" @select-visible="checked = true" @exit="checked = false" />
    <AgentSelectionButton v-else-if="kind === 'copy'" :disabled="state === 'disabled'" />
    <ImportTargetPath v-else-if="kind === 'target'" :path="state === 'empty' ? undefined : '示例资料库/电影'" />
    <ExpandableText v-else-if="kind === 'expand'" :text="'列车穿过海岸，车窗外的灯光渐渐亮起。'.repeat(12)" :collapsed-lines="2" />
    <CardAddTagHint v-else-if="kind === 'hint'" />
    <CuratedFrameCard v-else-if="kind === 'frame'" :row="frame" image-url="/Curated-icon.png" position-label="00:20" :batch-mode="state === 'selected'" :selected="checked" :near-duplicate="false" @toggle-selection="checked = !checked" />
    <div v-else-if="kind === 'group'" class="size-10">
      <CuratedFrameGroupToggle :items="[{ row: frame, url: '' }]" :selected-ids="checked ? [frame.id] : []" :max="20" label="选择分组" @toggle="checked = $event" />
    </div>
    <ComicCard v-else-if="kind === 'comic'" :comic="book" :batch-mode="state === 'selected'" :batch-checked="checked" @toggle-batch-select="checked = !checked" />
    <PhotoCard v-else-if="kind === 'photo'" :photo="book" :batch-mode="state === 'selected'" :batch-checked="checked" @toggle-batch-select="checked = !checked" />
    <BookDetailFacts v-else-if="kind === 'facts'" kind="comics" :page-count="book.pageCount" :added-at="book.addedAt" />
    <MediaEmptyState v-else-if="kind === 'empty'" filtered />
    <div v-else-if="kind === 'hover' || kind === 'markers'" class="relative py-3" data-board-no-pan
      @pointermove="hover = ($event.clientX - ($event.currentTarget as HTMLElement).getBoundingClientRect().left) / ($event.currentTarget as HTMLElement).getBoundingClientRect().width">
      <Slider v-model="position" :max="100" />
      <PlayerProgressHoverIndicator v-if="kind === 'hover'" :ratio="hover" />
      <PlayerProgressFrameMarkers v-else :markers="[{ id: 'one', positionSec: 35 }, { id: 'two', positionSec: 66 }]" :duration-sec="100" @seek="position = [$event]" />
    </div>
    <div v-else-if="kind === 'heading'" class="relative h-28">
      <PlayerGlassHeader visible :title="movie.title" :code="movie.code" />
    </div>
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
