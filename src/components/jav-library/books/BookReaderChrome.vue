<script setup lang="ts">
import { computed, ref } from "vue"
import { Sparkles, ArrowLeftRight, ChevronLeft, ChevronRight, Columns2 } from "lucide-vue-next"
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
  notice?: boolean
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
const menu = ref(false)
const start = computed(() => Math.min(props.pageIndex, props.adjacent ?? props.pageIndex) + 1)
const end = computed(() => Math.max(props.pageIndex, props.adjacent ?? props.pageIndex) + 1)
const progress = computed(() => start.value === end.value ? String(end.value) : start.value + "–" + end.value)
const turns = computed(() => {
  const photos = props.kind === "photos"
  const prev = { action: "previous", label: t(photos ? "photos.viewerPrevious" : "comics.readerPrevious"), disabled: start.value <= 1 }
  const next = { action: "next", label: t(photos ? "photos.viewerNext" : "comics.readerNext"), disabled: end.value >= props.pageCount }
  return props.direction === "rtl" ? [next, prev] : [prev, next]
})

/** 设置与拼页辅助操作共用底栏上方的空间。 */
function toggleMenu(open: boolean) {
  menu.value = open
  emit("menu", open)
}
</script>

<template>
  <div ref="bar" data-book-reader-chrome :data-reader-chrome="kind === 'comics' ? '' : undefined"
    :data-photo-viewer-chrome="kind === 'photos' ? '' : undefined"
    class="glass-media pointer-events-auto relative flex max-w-full flex-col gap-1 rounded-3xl p-1.5 pt-2 text-white">
    <Transition leave-active-class="motion-safe:transition-opacity motion-safe:duration-150" leave-to-class="opacity-0">
      <span v-if="notice && !menu && adjacent != null" data-reader-auto-notice role="status"
        class="pointer-events-none absolute bottom-[calc(100%+4.25rem)] left-1/2 flex w-max max-w-[calc(100vw-1rem)] -translate-x-1/2 items-center gap-1.5 rounded-full bg-primary px-3 py-1.5 text-center text-xs font-medium text-primary-foreground shadow-sm">
        <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />{{ t('bookBrowser.autoStitched') }}
      </span>
    </Transition>
    <div v-if="adjacent != null && !menu" class="glass-media absolute bottom-[calc(100%+8px)] left-1/2 flex max-w-full -translate-x-1/2 items-center rounded-full p-1">
      <Button variant="ghost" class="min-h-11 rounded-full text-xs hover:bg-white/15 hover:text-white sm:text-sm" data-reader-swap @click="emit('swap')">
        <ArrowLeftRight aria-hidden="true" />{{ t('bookBrowser.swap') }}
      </Button>
      <span class="h-5 w-px bg-white/30" />
      <Button variant="ghost" class="min-h-11 rounded-full text-xs hover:bg-white/15 hover:text-white sm:text-sm" data-reader-clear-stitch @click="emit('clearStitch')">{{ t('bookBrowser.split') }}</Button>
    </div>
    <div data-reader-progress class="mx-3 h-0.5 overflow-hidden rounded-full bg-white/30" role="progressbar"
      :aria-label="t('bookBrowser.readerProgress')" :aria-valuemin="1" :aria-valuemax="Math.max(1, pageCount)" :aria-valuenow="end" :aria-valuetext="progress">
      <div class="h-full bg-primary transition-[width] motion-reduce:transition-none" :style="{ width: end * 100 / Math.max(1, pageCount) + '%' }" />
    </div>
    <div class="flex flex-wrap items-center justify-center gap-0.5 sm:gap-1">
      <template v-for="(turn, i) in turns" :key="turn.action">
        <span v-if="i === 1" class="min-w-14 text-center text-xs tabular-nums sm:px-2 sm:text-sm" aria-live="polite">{{ progress }} / {{ pageCount }}</span>
        <Button v-bind="{ ['data-reader-' + turn.action]: '', ['data-photo-viewer-' + turn.action]: kind === 'photos' ? '' : undefined }"
          variant="ghost" size="icon" class="size-11 rounded-full hover:bg-white/15 hover:text-white" :aria-label="turn.label" :title="turn.label" :disabled="turn.disabled"
          @click="turn.action === 'next' ? emit('next') : emit('previous')">
          <ChevronLeft v-if="i === 0" /><ChevronRight v-else />
        </Button>
      </template>
      <span class="mx-0.5 h-5 w-px bg-white/30" />
      <Button v-if="pageCount > 1" data-reader-stitch variant="ghost" class="min-h-11 gap-1 rounded-full px-2 text-xs hover:bg-white/15 hover:text-white sm:text-sm"
        :class="adjacent != null && 'bg-white/15'" aria-haspopup="dialog" @click="emit('pick')">
        <Columns2 aria-hidden="true" />{{ t(adjacent == null ? 'bookBrowser.join' : 'bookBrowser.rejoin') }}
      </Button>
      <BookReaderSettingsMenu v-model:auto-stitch="autoStitch" :kind="kind" :mode="mode" :fit="fit" :direction="direction" :anchor="bar"
        @menu="toggleMenu" @update:mode="emit('update:mode', $event)" @update:fit="emit('update:fit', $event)" @update:direction="emit('update:direction', $event)" />
    </div>
  </div>
</template>
