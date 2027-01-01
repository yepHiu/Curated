<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import {
  BookOpen,
  Images,
  Info,
  MoreVertical,
  Sparkles,
} from "lucide-vue-next"
import type { PhotoBook } from "@/domain/photo/types"
import ActorCurationDialog from "../ActorCurationDialog.vue"
import PhotoModelCard from "./PhotoModelCard.vue"
import DetailTagAddControl from "../DetailTagAddControl.vue"
import BookOrganizationConfirmDialog from "@/components/jav-library/books/BookOrganizationConfirmDialog.vue"
import BookMetadataFacts from "@/components/jav-library/books/BookMetadataFacts.vue"
import BookDetailFacts from "@/components/jav-library/books/BookDetailFacts.vue"
import BookMediaInfoDialog from "@/components/jav-library/books/BookMediaInfoDialog.vue"
import BookRatingCard from "@/components/jav-library/books/BookRatingCard.vue"
import { Badge } from "@/components/ui/badge"
import { Send } from "lucide-vue-next"
import { copyForAgent } from "@/composables/use-agent-selection"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardTitle,
} from "@/components/ui/card"
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"


const props = defineProps<{
  photo: PhotoBook
  busy?: boolean
}>()

const emit = defineEmits<{
  startBrowsing: [pageIndex: number]
  browseByTag: [payload: { tag: string }]
  addTag: [tag: string, done: (error?: unknown) => void]
  updateRating: [value: number | null]
  saveTitle: [title: string, done: (err?: unknown) => void]
  reload: []
}>()

const bookAI = ref<InstanceType<typeof BookOrganizationConfirmDialog>>()
const { t } = useI18n()
const mediaInfoOpen = ref(false)
watch(() => props.photo.id, () => { mediaInfoOpen.value = false })

/** 把详情页新增标签交给写真详情页写入。 */
function addTag(tag: string, done: (error?: unknown) => void) {
  emit("addTag", tag, done)
}

const coverSrc = computed(() => props.photo.coverUrl ?? props.photo.pages?.[0]?.thumbUrl ?? "")

const models = computed(() => {
  const names = new Set(props.photo.metadata?.models?.map(model => model.name.trim()).filter(Boolean))
  return Array.from(names, name => {
    const match = props.photo.modelActorMatches?.[name]
    return { name, actorName: typeof match === "string" ? match.trim() : undefined }
  })
})

/** 把详情评分卡的选择交给写真详情页写入。 */
function commitRating(value: number | null) {
  emit("updateRating", value)
}

/** 把媒体信息弹窗里的展示标题交给详情页写入。 */
function saveMediaTitle(title: string, done: (err?: unknown) => void) {
  emit("saveTitle", title, done)
}

/** 点击标签后按精确标签回到写真库。 */
function browseByTag(tag: string) {
  const value = tag.trim()
  if (!value) return
  emit("browseByTag", { tag: value })
}

</script>

<template>
  <Card
    data-photo-detail-panel
    class="min-w-0 w-full rounded-3xl py-0"
  >
    <CardContent
      data-photo-detail-content
      class="relative grid w-full min-w-0 items-start justify-items-start gap-4 p-4 sm:gap-6 sm:p-6 lg:justify-start sm:grid-cols-[fit-content(14rem)_minmax(0,1fr)] lg:grid-cols-[fit-content(18rem)_minmax(0,1fr)] xl:grid-cols-[fit-content(20rem)_minmax(0,1fr)]"
    >
      <div
        data-photo-detail-media-column
        class="w-fit min-w-0 max-w-full max-sm:max-w-[calc(100%-3.25rem)]"
      >
        <div
          data-photo-detail-cover-frame
          class="overflow-hidden rounded-[1.5rem] border border-border/60 bg-muted/40"
          :class="coverSrc
            ? 'relative isolate flex w-fit max-h-[min(56vh,24rem)] max-sm:max-h-[35svh] max-w-full'
            : 'relative isolate flex aspect-[358/537] w-56 max-w-full max-sm:max-h-[35svh] lg:w-72 xl:w-80'"
        >
          <button type="button" class="absolute inset-0 z-[2] rounded-[1.5rem] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" :aria-label="t('photos.startBrowsing')" :disabled="busy || photo.pageCount === 0" @click="emit('startBrowsing', 0)" />
          <img
            v-if="coverSrc"
            data-photo-detail-cover
            :src="coverSrc"
            :alt="photo.title"
            class="relative z-0 block h-auto max-h-[min(56vh,24rem)] max-sm:max-h-[35svh] w-auto max-w-full object-contain"
            decoding="async"
            loading="eager"
            fetchpriority="high"
          >
          <div
            v-else
            class="absolute inset-0 z-0 flex items-center justify-center bg-muted text-muted-foreground"
            aria-hidden="true"
          >
            <Images class="size-12" />
          </div>
        </div>
      </div>

      <div
        data-photo-detail-info-column
        class="flex w-full min-w-0 max-w-full flex-col justify-start gap-3 sm:gap-4"
      >
        <div class="min-w-0 max-w-full">
          <CardTitle data-photo-detail-title class="[overflow-wrap:anywhere] text-2xl leading-snug sm:pr-14 sm:text-3xl">
            {{ photo.title }}
          </CardTitle>
          <BookDetailFacts kind="photos" :page-count="photo.pageCount" :added-at="photo.addedAt" />
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            class="h-auto min-h-11 max-w-full rounded-full whitespace-normal sm:pointer-fine:min-h-9"
            data-photo-start-browsing
            :disabled="busy || photo.pageCount === 0"
            @click="emit('startBrowsing', photo.currentPageIndex)"
          >
            <BookOpen data-icon="inline-start" aria-hidden="true" />
            {{ photo.currentPageIndex > 0 ? t('photos.continueAt', { page: Math.min(photo.pageCount, photo.currentPageIndex + 1) }) : t("photos.startBrowsing") }}
          </Button>
        </div>

        <BookMetadataFacts :metadata="photo.metadata" :roles="[]" />

        <section data-photo-detail-models class="flex min-w-0 flex-col gap-2">
          <h2 class="text-sm font-medium">{{ t("bookAI.models") }}</h2>
          <ul v-if="models.length" class="flex flex-wrap gap-2">
            <PhotoModelCard
              v-for="model in models"
              :key="model.name"
              :name="model.name"
              :actor-name="model.actorName"
              @browse-by-tag="browseByTag"
            >
              <ActorCurationDialog :key="photo.id" :subject="{ photoId: photo.id, model: model.name }" @saved="emit('reload')" />
            </PhotoModelCard>
          </ul>
          <p v-else class="text-sm text-muted-foreground">{{ t("photos.noModels") }}</p>
        </section>

        <div data-photo-detail-tags class="flex flex-col gap-2">
          <p class="text-sm font-medium">{{ t("photos.detailTagsLabel") }}</p>
          <div class="flex flex-wrap items-center gap-2">
            <Badge
              v-for="tag in photo.tags"
              :key="tag"
              variant="secondary"
              as-child
              class="h-[29px] max-h-[29px] min-h-[29px] rounded-full border border-border/60 bg-secondary/70 px-2"
            >
              <button
                type="button"
                class="flex h-full max-w-[12rem] cursor-pointer items-center truncate rounded-[inherit] px-1 text-left text-xs font-medium transition hover:bg-secondary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                :aria-label="t('detailPanel.ariaSearchInLibrary', { tag })"
                @click="browseByTag(tag)"
              >
                {{ tag }}
              </button>
            </Badge>
            <DetailTagAddControl
              :key="photo.id"
              :tags="photo.tags"
              :disabled="busy"
              :save-error-message="t('photos.detailSaveError')"
              @add="addTag"
            />
          </div>
        </div>

        <BookRatingCard
          data-photo-detail-rating
          :rating="photo.rating"
          :disabled="busy"
          @commit="commitRating"
        />
      </div>

      <div data-photo-more-actions-zone class="absolute right-4 top-4 sm:right-6 sm:top-6">
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button type="button" variant="ghost" size="icon" class="size-11 shrink-0 rounded-xl" :disabled="busy" data-photo-more-actions :aria-label="t('photos.moreActions')">
              <MoreVertical />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent data-mobile-sheet align="end" class="min-w-[11rem]" @close-auto-focus="bookAI?.isOpen && $event.preventDefault()">
            <DropdownMenuGroup>
              <DropdownMenuItem :disabled="busy" @select="copyForAgent('photo', [photo.id])"><Send aria-hidden="true" />{{ t('references.copy') }}</DropdownMenuItem>
              <DropdownMenuItem v-if="bookAI?.canSubmit" data-book-ai-organize @select="bookAI?.openFor([photo])"><Sparkles aria-hidden="true" />{{ t('topics.action') }}</DropdownMenuItem>
              <DropdownMenuItem data-photo-media-info @click="mediaInfoOpen = true">
                <Info aria-hidden="true" />
                {{ t("bookBrowser.mediaInfo") }}
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <BookOrganizationConfirmDialog ref="bookAI" kind="photo" />
      <BookMediaInfoDialog
        v-model:open="mediaInfoOpen"
        kind="photos"
        :entity-id="photo.id"
        :book="photo"
        :busy="busy"
        @save-title="saveMediaTitle"
        @applied="emit('reload')"
      />
    </CardContent>
  </Card>
</template>
