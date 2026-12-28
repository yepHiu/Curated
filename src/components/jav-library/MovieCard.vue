<script lang="ts">
/** Wait to distinguish a single click (details) from a double-click (player). */
export const MOVIE_CARD_OPEN_DETAILS_DELAY_MS = 300

let pendingOpenDetailsTimer: ReturnType<typeof setTimeout> | null = null
let pendingOpenDetailsMovieId = ""

function clearPendingOpenDetails(movieId?: string) {
  if (movieId && pendingOpenDetailsMovieId !== movieId) {
    return
  }
  if (pendingOpenDetailsTimer == null) {
    return
  }
  clearTimeout(pendingOpenDetailsTimer)
  pendingOpenDetailsTimer = null
  pendingOpenDetailsMovieId = ""
}

function scheduleOpenDetails(movieId: string, open: () => void) {
  clearPendingOpenDetails()
  pendingOpenDetailsMovieId = movieId
  pendingOpenDetailsTimer = setTimeout(() => {
    pendingOpenDetailsTimer = null
    pendingOpenDetailsMovieId = ""
    open()
  }, MOVIE_CARD_OPEN_DETAILS_DELAY_MS)
}
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Clapperboard, Heart, Star } from "lucide-vue-next"
import type { Movie } from "@/domain/movie/types"
import { Badge } from "@/components/ui/badge"
import {
  Card,
  CardContent,
  CardDescription,
  CardTitle,
} from "@/components/ui/card"
import { Toggle } from "@/components/ui/toggle"
import CardMoreButton from "./CardMoreButton.vue"
import CardAddTagHint from "@/components/jav-library/CardAddTagHint.vue"
import MediaStill from "@/components/jav-library/MediaStill.vue"
import {
  getProgress,
  playbackProgressRevision,
} from "@/lib/playback-progress-storage"
import { isImageUrlLoaded } from "@/lib/image-load-cache"
import { buildVersionedImageUrl, getMovieImageVersion } from "@/lib/image-version"

const props = withDefaults(
  defineProps<{
    movie: Movie
    compact?: boolean
    maxTags?: number
    showCardActions?: boolean
    showFavorite?: boolean
    batchMode?: boolean
    batchChecked?: boolean
    posterLoading?: "lazy" | "eager"
    posterFetchPriority?: "high" | "low" | "auto"
  }>(),
  {
    maxTags: 3,
    batchMode: false,
    batchChecked: false,
    posterLoading: "eager",
    posterFetchPriority: "auto",
  },
)

const emit = defineEmits<{
  openDetails: [movieId: string]
  openPlayer: [movieId: string]
  toggleFavorite: [payload: { movieId: string; nextValue: boolean }]
  contextMenu: [event: MouseEvent]
  toggleBatchSelect: [payload: { movieId: string; shiftKey: boolean }]
}>()

const { t } = useI18n()

type CardTagEntry = { text: string; source: "system" | "user" | "metadata" }

/** 系统标签优先，其余位置先显示个人标签，再显示元数据。只在卡片上合并同名 LTX。 */
const cardTagsDisplay = computed(() => {
  const { hasLtx, userTags, tags: metadata } = props.movie
  const tags: CardTagEntry[] = []
  const occupied = new Set<string>()
  let overflow = 0

  /** 已折叠的标签也参与去重，避免同名来源重复计数。 */
  function addTag(text: string, source: CardTagEntry["source"]) {
    const name = text.trim()
    const key = hasLtx && name.toUpperCase() === "LTX" ? "LTX" : name
    if (!key || occupied.has(key)) return
    occupied.add(key)
    if (tags.length < props.maxTags) tags.push({ text: name, source })
    else overflow++
  }

  if (hasLtx) addTag("LTX", "system")
  for (const tag of userTags) addTag(tag, "user")
  for (const tag of metadata) addTag(tag, "metadata")
  return { tags, overflow }
})

/** 列表有效分满档（0–5 制，含浮点） */
const isFullRating = computed(() => props.movie.rating >= 4.99)

/** 列表优先用缩略图，减轻带宽；无则回落封面 */
const posterSrc = computed(() => props.movie.thumbUrl || props.movie.coverUrl || "")

/** 图片版本号 - 用于强制刷新重新搜刮后的海报 */
const imageVersion = computed(() => getMovieImageVersion(props.movie.id))
const versionedPosterSrc = computed(() => buildVersionedImageUrl(posterSrc.value, imageVersion.value))
const javdbSearchUrl = computed(
  () => `https://javdb.com/search?q=${encodeURIComponent(props.movie.code.trim())}&f=all`,
)

/** 渐变叠层仅在海报解码完成后显示，避免盖住骨架屏（见 MediaStill 内 Skeleton） */
const posterImageLoaded = ref(false)
const posterFailed = ref(false)
const compactPlaceholder = computed(() => props.compact && (!posterSrc.value || posterFailed.value))
watch(
  () => `${props.movie.id}\0${versionedPosterSrc.value ?? ""}`,
  () => {
    posterFailed.value = false
    posterImageLoaded.value = isImageUrlLoaded(versionedPosterSrc.value)
  },
  { immediate: true },
)

/** 与 PlaybackHistoryCard 相同算法；依赖 revision 以便播放器回写进度后卡片更新 */
const progressPercent = computed(() => {
  void playbackProgressRevision.value
  const row = getProgress(props.movie.id)
  if (!row) return null
  const dur = row.durationSec
  if (!dur || dur <= 0) return null
  return Math.min(100, Math.max(0, (row.positionSec / dur) * 100))
})

const fullStarBadgePositionClass = computed(() => {
  const hasFav = props.showFavorite !== false
  const hasProg = progressPercent.value != null
  const h = hasFav ? "right-[3.75rem]" : "right-2.5"
  const v = hasProg ? "bottom-3" : "bottom-2.5"
  return `${h} ${v}`
})

const handleCardClick = (event: MouseEvent) => {
  if (props.batchMode) {
    clearPendingOpenDetails(props.movie.id)
    emit("toggleBatchSelect", { movieId: props.movie.id, shiftKey: event.shiftKey })
    return
  }

  if (event.detail >= 2) {
    clearPendingOpenDetails()
    emit("openPlayer", props.movie.id)
    return
  }

  if (event.detail === 0) {
    clearPendingOpenDetails()
    emit("openDetails", props.movie.id)
    return
  }

  const movieId = props.movie.id
  scheduleOpenDetails(movieId, () => {
    emit("openDetails", movieId)
  })
}

watch(
  () => props.movie.id,
  (_id, previousId) => {
    clearPendingOpenDetails(previousId)
  },
)

onBeforeUnmount(() => {
  clearPendingOpenDetails(props.movie.id)
})

/** 快速从海报移到更多按钮时，取消尚未触发的详情跳转。 */
function openCardMenu(event: MouseEvent) {
  clearPendingOpenDetails()
  emit("contextMenu", event)
}

const handleFavoriteChange = (nextValue: boolean) => {
  emit("toggleFavorite", { movieId: props.movie.id, nextValue })
}
</script>

<template>
  <Card
    class="group relative gap-0 overflow-hidden rounded-[1.2rem] bg-card/80 py-0 shadow-md shadow-black/5 transition-[box-shadow,border-color] duration-150 motion-reduce:transition-none"
    :class="
      props.batchChecked
        ? 'border-2 border-primary shadow-lg shadow-primary/20'
        : 'border-0 hover:ring-1 hover:ring-inset hover:ring-primary/50 hover:shadow-lg'
    "
    :data-movie-card-id="movie.id"
    :data-movie-card-selected="props.batchChecked ? 'true' : undefined"
  >
    <button
      type="button"
      class="flex w-full flex-col text-left select-none focus-visible:outline-none"
      :class="{ 'rounded-[inherit] focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring': compact }"
      :data-movie-batch-toggle="props.batchMode ? '' : undefined"
      :aria-pressed="props.batchMode ? props.batchChecked : undefined"
      :aria-label="props.batchMode ? t('library.batchCardToggleAria') : undefined"
      @click="handleCardClick"
      @dblclick.prevent
      @contextmenu.prevent="!props.batchMode && emit('contextMenu', $event)"
    >
      <div class="p-[var(--movie-card-padding)] pb-0">
        <div
          data-movie-poster
          class="relative flex w-full items-start overflow-hidden rounded-[0.95rem] border border-border/60 aspect-[358/537]"
          :class="posterSrc && !compactPlaceholder ? 'bg-muted/30' : `bg-gradient-to-br p-2.5 ${movie.tone}`"
        >
          <MediaStill
            v-if="posterSrc && !compactPlaceholder"
            :src="posterSrc"
            :alt="movie.code"
            :version="imageVersion"
            class="absolute inset-0 z-[1]"
            :loading="props.posterLoading"
            :fetch-priority="props.posterFetchPriority"
            @load="posterImageLoaded = true"
            @error="posterImageLoaded = false; posterFailed = true"
          />
          <div v-else-if="compact" class="absolute inset-0 flex flex-col items-center justify-center gap-2 px-2 text-muted-foreground">
            <Clapperboard class="size-7" />
            <span class="max-w-full truncate font-mono text-sm font-medium">{{ movie.code }}</span>
          </div>
          <div
            v-if="posterImageLoaded"
            class="pointer-events-none absolute inset-0 z-[1] bg-gradient-to-t from-black/50 via-transparent to-black/25"
            aria-hidden="true"
          />

          <div
            v-if="isFullRating"
            class="pointer-events-none absolute z-[2] flex items-center gap-0.5 rounded-full border border-primary/35 bg-background/88 px-1.5 py-0.5 text-[10px] font-medium tabular-nums text-primary shadow-sm backdrop-blur-sm"
            :class="fullStarBadgePositionClass"
            role="img"
            :aria-label="t('library.ratingFiveStarsBadgeAria')"
          >
            <span aria-hidden="true">5</span>
            <Star
              class="size-3 shrink-0 fill-primary text-primary"
              aria-hidden="true"
            />
          </div>

          <Toggle
            v-if="props.showFavorite !== false"
            :pressed="props.movie.isFavorite"
            variant="outline"
            size="sm"
            data-movie-favorite-toggle
            class="absolute right-2.5 bottom-2.5 z-[2] size-11 rounded-full border-border/60 bg-background/80 px-0 shadow-sm backdrop-blur hover:bg-background/90 data-[state=on]:border-primary data-[state=on]:bg-primary data-[state=on]:text-primary-foreground"
            @update:pressed="handleFavoriteChange(Boolean($event))"
            @click.stop
          >
            <Heart />
          </Toggle>

          <div
            v-if="progressPercent != null"
            class="absolute right-0 bottom-0 left-0 z-[2] h-1 bg-black/50"
            aria-hidden="true"
          >
            <div
              class="h-full bg-primary transition-[width] duration-300 motion-reduce:transition-none"
              :style="{ width: `${progressPercent}%` }"
            />
          </div>
        </div>
      </div>

      <CardContent
        class="flex flex-col justify-between gap-[var(--movie-card-body-gap)] p-[var(--movie-card-padding)]"
        :class="{ 'min-h-[var(--movie-card-body-min-height)]': !compact }"
      >
        <div class="flex min-h-0 min-w-0 flex-col justify-start gap-0.5">
          <CardTitle class="truncate text-[13px]" :title="compact ? movie.title : undefined">{{ movie.title }}</CardTitle>
          <CardDescription class="truncate text-[11px]">
            {{ movie.actors.join(" · ") }}
          </CardDescription>
        </div>

        <!-- Badge 默认含 py-0.5 + 边框，高度常 > h-5；勿用固定矮行 + overflow-hidden 以免裁切 -->
        <div v-if="!compact" data-movie-tag-row class="flex min-h-6 min-w-0 items-center gap-1 overflow-hidden">
          <CardAddTagHint v-if="!cardTagsDisplay.tags.length && !cardTagsDisplay.overflow" />
          <Badge
            v-for="(item, i) in cardTagsDisplay.tags"
            :key="`${i}-${item.text}`"
            variant="secondary"
            data-movie-card-tag
            :data-movie-ltx="item.source === 'system' ? '' : undefined"
            :aria-label="item.source === 'system' ? t('ltx.has') : undefined"
            :class="item.source === 'system' ? 'shrink-0' : 'shrink'"
            class="min-w-0 max-w-[4.75rem] justify-start rounded-full border border-border/60 bg-secondary/70 px-1.5 text-[10px] leading-tight"
          >
            <span dir="ltr" class="block min-w-0 truncate text-left">{{ item.text }}</span>
          </Badge>
          <Badge
            v-if="cardTagsDisplay.overflow > 0"
            variant="outline"
            data-movie-tag-overflow
            class="shrink-0 rounded-full border-muted-foreground/35 px-1.5 text-[10px] leading-tight text-muted-foreground"
          >
            +{{ cardTagsDisplay.overflow }}
          </Badge>
        </div>
      </CardContent>
    </button>
    <CardMoreButton v-if="showCardActions && !batchMode" :title="movie.code" @open="openCardMenu" />
    <div v-if="!compactPlaceholder" class="pointer-events-none absolute inset-x-0 top-0 z-[3] p-[var(--movie-card-padding)]" :class="{ 'pr-10': compact }">
      <!-- 番号和文件数量共用海报左上角的纵向布局，数量标签不占用底部资料空间。 -->
      <div class="m-[var(--movie-card-padding)] flex min-w-0 flex-col items-start gap-1">
        <Badge
          :as="props.batchMode ? 'span' : 'a'"
          variant="outline"
          :href="props.batchMode ? undefined : javdbSearchUrl"
          :target="props.batchMode ? undefined : '_blank'"
          :rel="props.batchMode ? undefined : 'noopener noreferrer'"
          data-movie-code-link
          class="h-5 w-fit max-w-full select-none truncate rounded-full border-border/40 bg-background/90 px-1.5 text-[10px] text-foreground shadow-sm backdrop-blur-sm focus-visible:ring-offset-2 focus-visible:ring-offset-background"
          :class="props.batchMode ? 'pointer-events-none' : 'pointer-events-auto hover:bg-background/95'"
        >
          {{ movie.code }}
        </Badge>
        <Badge
          v-if="(movie.fileCount ?? 1) > 1"
          variant="outline"
          data-movie-file-count
          class="h-5 max-w-full truncate border-border/40 bg-background/90 px-1.5 text-[10px] text-muted-foreground shadow-sm backdrop-blur-sm"
        >
          {{ t("player.fileCount", { count: movie.fileCount }) }}
        </Badge>
      </div>
    </div>
  </Card>
</template>

<style scoped>
@media (max-width: 767px), (pointer: coarse) {
  [data-movie-card-id]:has([data-card-more]) [data-movie-code-link] {
    max-width: calc(100% - 2.5rem);
  }
}
</style>
