<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { BookOpen } from "lucide-vue-next"
import type { ComicBook } from "@/domain/comic/types"
import { bookDisplayTags } from "@/lib/book-metadata"
import BookCardTagRow from "@/components/jav-library/books/BookCardTagRow.vue"
import {
  Card,
  CardContent,
  CardDescription,
  CardTitle,
} from "@/components/ui/card"

const props = withDefaults(
  defineProps<{
    comic: ComicBook
    selected?: boolean
    batchMode?: boolean
    batchChecked?: boolean
    posterLoading?: "lazy" | "eager"
    posterFetchPriority?: "high" | "low" | "auto"
  }>(),
  {
    selected: false,
    batchMode: false,
    batchChecked: false,
    posterLoading: "lazy",
    posterFetchPriority: "auto",
  },
)

const emit = defineEmits<{
  openDetails: [comicId: string]
  openReader: [comicId: string, pageIndex: number]
  toggleFavorite: [payload: { comicId: string; nextValue: boolean }]
  toggleBatchSelect: [comicId: string]
}>()

const { t } = useI18n()

const coverSrc = computed(() => props.comic.coverUrl ?? props.comic.pages?.[0]?.thumbUrl ?? "")
const progressLabel = computed(() => {
  if (props.comic.pageCount <= 0) {
    return "0 / 0"
  }
  const page = Math.min(props.comic.pageCount, Math.max(1, props.comic.currentPageIndex + 1))
  return `${page} / ${props.comic.pageCount}`
})
/** 已开始阅读时返回 0–100 的封面进度；未开始为 0，封面不画进度条。 */
const progressPercent = computed(() => {
  if (props.comic.pageCount <= 0 || props.comic.currentPageIndex === 0) return 0
  return Math.min(100, Math.max(0, ((props.comic.currentPageIndex + 1) / props.comic.pageCount) * 100))
})
const cardTags = computed(/* 与库页筛选共用已确认人物名称和个人标签。 */ () => bookDisplayTags(props.comic, "authors"))

/** 批量模式下改勾选当前卡片，否则打开详情。 */
function handleOpenDetails() {
  if (props.batchMode) {
    emit("toggleBatchSelect", props.comic.id)
    return
  }
  emit("openDetails", props.comic.id)
}
</script>

<template>
  <Card
    data-comic-card
    :data-comic-card-id="comic.id"
    class="group gap-0 overflow-hidden rounded-[1.2rem] bg-card/80 py-0 shadow-md shadow-black/5 transition-[box-shadow,border-color] duration-150 motion-reduce:transition-none"
    :class="
      props.selected || props.batchChecked
        ? 'border-0 ring-2 ring-inset ring-primary shadow-lg shadow-primary/20'
        : 'border-0 hover:ring-1 hover:ring-inset hover:ring-primary/50 hover:shadow-lg'
    "
  >
    <button
      type="button"
      data-comic-card-open
      :aria-label="comic.title"
      :aria-pressed="props.batchMode ? props.batchChecked : undefined"
      class="flex w-full flex-col text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      @click="handleOpenDetails"
    >
      <div class="p-[var(--movie-card-padding)] pb-0">
        <div
          data-comic-poster
          class="relative flex w-full items-start overflow-hidden rounded-[0.95rem] border border-border/60 bg-muted/30 aspect-[358/537]"
        >
          <img
            v-if="coverSrc"
            :src="coverSrc"
            :alt="comic.title"
            class="absolute inset-0 z-[1] h-full w-full object-cover"
            decoding="async"
            :loading="props.posterLoading"
            :fetch-priority="props.posterFetchPriority"
          >
          <div
            v-else
            class="absolute inset-0 z-[1] flex items-center justify-center bg-muted text-muted-foreground"
            aria-hidden="true"
          >
            <BookOpen class="size-10" />
          </div>

          <div
            v-if="coverSrc"
            class="pointer-events-none absolute inset-0 z-[1] bg-gradient-to-t from-black/50 via-transparent to-black/25"
            aria-hidden="true"
          />

          <div
            v-if="progressPercent > 0"
            data-comic-progress
            class="absolute right-0 bottom-0 left-0 z-[2] h-1 bg-black/50"
            aria-hidden="true"
          >
            <div class="h-full bg-primary transition-[width] duration-300 motion-reduce:transition-none" :style="{ width: `${progressPercent}%` }" />
          </div>
        </div>
      </div>

      <CardContent
        data-comic-card-body
        class="flex min-h-[var(--movie-card-body-min-height)] flex-col justify-between gap-[var(--movie-card-body-gap)] p-[var(--movie-card-padding)]"
      >
        <div class="flex min-h-0 min-w-0 flex-col justify-start gap-0.5">
          <CardTitle class="truncate text-[13px]">{{ comic.title }}</CardTitle>
          <CardDescription class="truncate text-[11px]">
            {{ t("comics.pageCount", { count: comic.pageCount }) }} <template v-if="comic.currentPageIndex > 0">· {{ progressLabel }}</template>
          </CardDescription>
        </div>

        <BookCardTagRow :rating="comic.rating" :tags="cardTags" />
      </CardContent>
    </button>
  </Card>
</template>
