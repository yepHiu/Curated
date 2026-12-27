<script setup lang="ts">
import { computed, ref } from "vue"
import { UnfoldHorizontal, ArrowLeftRight, ChevronLeft, ChevronRight, Columns2 } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import type { ComicReaderSettings } from "@/domain/comic/types"
import BookReaderSettingsMenu from "./BookReaderSettingsMenu.vue"

const autoStitch = defineModel<boolean>("autoStitch")
const props = defineProps<ComicReaderSettings & {
  kind: "comics" | "photos"
  pageIndex: number
  pageCount: number
  adjacent?: number
}>()
const emit = defineEmits<{
  previous: []
  next: []
  "update:mode": [value: ComicReaderSettings["mode"]]
  "update:fit": [value: ComicReaderSettings["fit"]]
  "update:direction": [value: ComicReaderSettings["direction"]]
  pick: []
  swap: []
  clearStitch: []
  menu: [open: boolean]
}>()
const { t } = useI18n()
const bar = ref<HTMLElement>()
const start = computed(() => Math.min(props.pageIndex, props.adjacent ?? props.pageIndex) + 1)
const end = computed(() => Math.max(props.pageIndex, props.adjacent ?? props.pageIndex) + 1)
const progress = computed(() => start.value === end.value ? String(end.value) : start.value + "–" + end.value)
const turns = computed(() => {
  const photos = props.kind === "photos"
  const prev = { action: "previous", label: t(photos ? "photos.viewerPrevious" : "comics.readerPrevious"), disabled: start.value <= 1 }
  const next = { action: "next", label: t(photos ? "photos.viewerNext" : "comics.readerNext"), disabled: end.value >= props.pageCount }
  return props.direction === "rtl" ? [next, prev] : [prev, next]
})

const stitchActions = [
  { marker: 'data-reader-swap', label: 'bookBrowser.swap', icon: ArrowLeftRight, run: () => emit('swap') },
  { marker: 'data-reader-clear-stitch', label: 'bookBrowser.split', icon: UnfoldHorizontal, run: () => emit('clearStitch') },
]
</script>

<template>
  <div ref="bar" data-book-reader-chrome :data-reader-chrome="kind === 'comics' ? '' : undefined"
    :data-photo-viewer-chrome="kind === 'photos' ? '' : undefined"
    class="glass-media pointer-events-auto relative flex max-w-full flex-col gap-1 rounded-3xl p-1.5 pt-2 text-white">
    <div data-reader-progress class="mx-3 h-0.5 overflow-hidden rounded-full bg-white/30" role="progressbar"
      :aria-label="t('bookBrowser.readerProgress')" :aria-valuemin="1" :aria-valuemax="Math.max(1, pageCount)" :aria-valuenow="end" :aria-valuetext="progress">
      <div class="h-full bg-primary transition-[width] motion-reduce:transition-none" :style="{ width: end * 100 / Math.max(1, pageCount) + '%' }" />
    </div>
    <div class="flex flex-wrap items-center justify-center gap-0.5 sm:gap-1">
      <template v-for="(turn, i) in turns" :key="turn.action">
        <span v-if="i === 1" :class="adjacent != null && '@max-[411px]/reader:order-first @max-[411px]/reader:w-full'" class="min-w-14 text-center text-xs tabular-nums sm:px-2 sm:text-sm" aria-live="polite">{{ progress }} / {{ pageCount }}</span>
        <Button v-bind="{ ['data-reader-' + turn.action]: '', ['data-photo-viewer-' + turn.action]: kind === 'photos' ? '' : undefined }"
          variant="ghost" size="icon" class="size-11 rounded-full hover:bg-white/15 hover:text-white" :aria-label="turn.label" :title="turn.label" :disabled="turn.disabled"
          @click="turn.action === 'next' ? emit('next') : emit('previous')">
          <ChevronLeft v-if="i === 0" /><ChevronRight v-else />
        </Button>
      </template>
      <span class="mx-0.5 h-5 w-px bg-white/30" />
      <Button v-if="pageCount > 1" data-reader-stitch variant="ghost" class="min-h-11 min-w-11 gap-1 rounded-full px-2 text-xs hover:bg-white/15 hover:text-white sm:text-sm"
        :class="adjacent != null && 'bg-white/15'" aria-haspopup="dialog" @click="emit('pick')">
        <Columns2 aria-hidden="true" /><span :class="adjacent != null && '@max-[571px]/reader:sr-only'">{{ t(adjacent == null ? 'bookBrowser.join' : 'bookBrowser.rejoin') }}</span>
      </Button>
      <BookReaderSettingsMenu v-model:auto-stitch="autoStitch" :kind="kind" :mode="mode" :fit="fit" :direction="direction" :anchor="bar"
        @menu="emit('menu', $event)" @update:mode="emit('update:mode', $event)" @update:fit="emit('update:fit', $event)" @update:direction="emit('update:direction', $event)" />
      <div v-if="adjacent != null" data-reader-stitch-actions class="flex shrink-0 items-center @min-[800px]/reader:absolute @min-[800px]/reader:left-[calc(100%+0.5rem)] @min-[800px]/reader:top-1/2 @min-[800px]/reader:-translate-y-1/2 @min-[800px]/reader:rounded-3xl @min-[800px]/reader:bg-(--glass-media) @min-[800px]/reader:p-1.5 @min-[800px]/reader:backdrop-filter-(--glass-blur)">
        <span class="mx-1 h-5 w-px bg-white/30 @min-[800px]/reader:hidden" aria-hidden="true" />
        <Button v-for="action in stitchActions" :key="action.marker" variant="ghost" v-bind="{ [action.marker]: '' }"
          class="min-h-11 min-w-11 gap-1.5 rounded-full text-sm hover:bg-white/15 hover:text-white"
          :aria-label="t(action.label)" :title="t(action.label)" @click="action.run">
          <component :is="action.icon" aria-hidden="true" /><span class="@max-[571px]/reader:sr-only">{{ t(action.label) }}</span>
        </Button>
      </div>
    </div>
  </div>
</template>
