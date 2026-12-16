<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { Images } from "lucide-vue-next"
import type { PhotoBook } from "@/domain/photo/types"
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
    photo: PhotoBook
    batchMode?: boolean
    batchChecked?: boolean
    posterLoading?: "lazy" | "eager"
    posterFetchPriority?: "high" | "low" | "auto"
  }>(),
  {
    batchMode: false,
    batchChecked: false,
    posterLoading: "lazy",
    posterFetchPriority: "auto",
  },
)

const emit = defineEmits<{
  openDetails: [photoId: string]
  openViewer: [photoId: string, pageIndex: number]
  toggleBatchSelect: [photoId: string]
}>()

const { t } = useI18n()

const coverSrc = computed(() => props.photo.coverUrl ?? props.photo.pages?.[0]?.thumbUrl ?? "")
const progressLabel = computed(() => {
  if (props.photo.pageCount <= 0) {
    return "0 / 0"
  }
  const page = Math.min(props.photo.pageCount, Math.max(1, props.photo.currentPageIndex + 1))
  return `${page} / ${props.photo.pageCount}`
})
/** 已开始浏览时返回 0–100 的封面进度；未开始为 0，封面不画进度条。 */
const progressPercent = computed(() => {
  if (props.photo.pageCount <= 0 || props.photo.currentPageIndex === 0) return 0
  return Math.min(100, Math.max(0, ((props.photo.currentPageIndex + 1) / props.photo.pageCount) * 100))
})
const cardTags = computed(/* 与库页筛选共用已确认人物名称和个人标签。 */ () => bookDisplayTags(props.photo, "models"))

/** 单击封面或正文时，批量模式切换选中状态，浏览模式打开详情。 */
function openDetails() {
  if (props.batchMode) {
    emit("toggleBatchSelect", props.photo.id)
    return
  }
  emit("openDetails", props.photo.id)
}
</script>

<template>
  <Card
    data-photo-card
    :data-photo-card-id="photo.id"
    class="group gap-0 overflow-hidden rounded-[1.2rem] bg-card/80 py-0 shadow-md shadow-black/5 transition-[box-shadow,border-color] duration-150 motion-reduce:transition-none"
    :class="props.batchChecked ? 'border-0 ring-2 ring-inset ring-primary shadow-lg shadow-primary/20' : 'border-0 hover:ring-1 hover:ring-inset hover:ring-primary/50 hover:shadow-lg'"
  >
    <button
      type="button"
      data-photo-card-open
      :aria-label="photo.title"
      :aria-pressed="props.batchMode ? props.batchChecked : undefined"
      class="flex w-full flex-col text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      @click="openDetails"
      @dblclick.stop="!props.batchMode && emit('openViewer', photo.id, photo.currentPageIndex)"
    >
      <div class="p-[var(--movie-card-padding)] pb-0">
        <div
          data-photo-poster
          class="relative flex w-full items-start overflow-hidden rounded-[0.95rem] border border-border/60 bg-muted/30 aspect-[358/537]"
        >
          <img
            v-if="coverSrc"
            :src="coverSrc"
            :alt="photo.title"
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
            <Images class="size-10" />
          </div>

          <div
            v-if="coverSrc"
            class="pointer-events-none absolute inset-0 z-[1] bg-gradient-to-t from-black/50 via-transparent to-black/25"
            aria-hidden="true"
          />

          <div
            v-if="progressPercent > 0"
            data-photo-progress
            class="absolute right-0 bottom-0 left-0 z-[2] h-1 bg-black/50"
            aria-hidden="true"
          >
            <div class="h-full bg-primary transition-[width] duration-300 motion-reduce:transition-none" :style="{ width: `${progressPercent}%` }" />
          </div>
        </div>
      </div>

      <CardContent
        data-photo-card-body
        class="flex min-h-[var(--movie-card-body-min-height)] flex-col justify-between gap-[var(--movie-card-body-gap)] p-[var(--movie-card-padding)]"
      >
        <div class="flex min-h-0 min-w-0 flex-col justify-start gap-0.5">
          <CardTitle class="truncate text-[13px]">{{ photo.title }}</CardTitle>
          <CardDescription class="truncate text-[11px]">
            {{ t("photos.pageCount", { count: photo.pageCount }) }} <template v-if="photo.currentPageIndex > 0">· {{ progressLabel }}</template>
          </CardDescription>
        </div>

        <BookCardTagRow :rating="photo.rating" :tags="cardTags" />
      </CardContent>
    </button>
  </Card>
</template>
