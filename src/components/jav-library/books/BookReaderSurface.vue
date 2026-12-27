<script setup lang="ts">
import { usePhotoStitch, usePhotoStitchPreference } from "@/composables/use-photo-stitch"
import { computed, inject, nextTick, ref, watch } from "vue"
import { useEventListener } from "@vueuse/core"
import { onBeforeRouteLeave, RouterLink, routerKey, type RouteLocationRaw } from "vue-router"
import { useI18n } from "vue-i18n"
import { LayoutDashboard, LoaderCircle, RotateCcw, Sparkles } from "lucide-vue-next"
import type { ComicBook, ComicReaderSettings } from "@/domain/comic/types"
import type { PhotoBook } from "@/domain/photo/types"
import { clampComicPageIndex, resolveReaderKeyStep, resolveStitchPairDisplayOrder } from "@/lib/comic-reader-controls"
import { collectAdjacentBookPageUrls, prefetchBookPageUrls } from "@/lib/book-page-prefetch"
import { Button } from "@/components/ui/button"
import BookReaderChrome from "./BookReaderChrome.vue"
import BookStitchPicker from "./BookStitchPicker.vue"

const props = defineProps<{
  kind: "comics" | "photos"
  book: ComicBook | PhotoBook
  initialPageIndex: number
  preferences: ComicReaderSettings
  backTo?: RouteLocationRaw | string
  backLabel?: string
}>()
const emit = defineEmits<{ turn: [index: number]; preferences: [value: ComicReaderSettings] }>()
const { t } = useI18n()
const router = inject(routerKey, null)
const photo = props.kind === "photos"
const pages = computed(() => props.book.pages ?? [])
const index = ref(clampComicPageIndex(props.initialPageIndex, props.book.pageCount))
const adjacent = ref<number>()
const swapped = ref(false)
const picking = ref(false)
const visible = ref(true)
const menu = ref(false)
const surface = ref<HTMLElement>()
const port = ref<HTMLElement>()
const attempts = ref(new Map<number, number>())
const failed = ref(new Set<number>())
const ratios = ref(new Map<number, number>())
let priorScroll = 0
const rtl = computed(() => props.preferences.direction === "rtl")
const scrolling = computed(() => adjacent.value == null && props.preferences.mode === "scroll")
const wide = computed(() => scrolling.value && props.preferences.fit === "width")
const autoStitch = photo ? usePhotoStitchPreference() : ref(false)
const detecting = computed(() => autoStitch.value && props.preferences.mode === 'page' && pages.value.length > 1)
const stitch = usePhotoStitch({ enabled: detecting, pages, index, adjacent, visible, failed,
  blocked: computed(() => picking.value || menu.value) })
const shown = computed(() => {
  if (adjacent.value == null) return [index.value]
  const order = stitch.order.value?.slice() ?? resolveStitchPairDisplayOrder(index.value, adjacent.value, props.preferences.direction)
  return swapped.value ? order.reverse() : order
})
const sides = computed(() => {
  const prev = { step: -1, label: t(photo ? 'photos.viewerPrevious' : 'comics.readerPrevious'), disabled: Math.min(...shown.value) <= 0 }
  const next = { step: 1, label: t(photo ? 'photos.viewerNext' : 'comics.readerNext'), disabled: Math.max(...shown.value) >= props.book.pageCount - 1 }
  return rtl.value ? [next, prev] : [prev, next]
})

/** 保留两种阅读面的自动化标记。 */
function mark(name: string, value = "") {
  return { [(photo ? "data-photo-viewer-" : "data-reader-") + name]: value }
}

/** 让不同宽高比的两张图按各自比例分配宽度，等高贴合。 */
function ratio(n: number) {
  const item = pages.value[n]
  return ratios.value.get(n) ?? (item?.width && item.height ? item.width / item.height : 1)
}

/** 用原图尺寸纠正缩略图和缺失的元数据。 */
function loaded(n: number, event: Event) {
  const image = event.target as HTMLImageElement
  if (image.naturalHeight) ratios.value.set(n, image.naturalWidth / image.naturalHeight)
  stitch.display(n, image)
}

function imageFailed(n: number) {
  failed.value.add(n)
  stitch.reset()
}

/** 只重载失败的图片，保留另一页。 */
function retry(n: number) {
  failed.value.delete(n)
  attempts.value.set(n, (attempts.value.get(n) ?? 0) + 1)
}

/** 选页、改拼和交换不写入进度，拆分回到发起页。 */
function select(n?: number) {
  if (n != null && (Math.abs(n - index.value) !== 1 || !pages.value[n])) return
  if (n != null && adjacent.value == null) priorScroll = port.value?.scrollTop ?? 0
  if (n !== adjacent.value) swapped.value = false
  stitch.manual()
  adjacent.value = n
  picking.value = false
  void nextTick(() => {
    if (port.value) port.value.scrollTop = n == null ? priorScroll : 0
    focusPicker()
  })
}

/** 弹窗关闭或拆分后恢复键盘焦点。 */
function focusPicker() {
  surface.value?.querySelector<HTMLElement>("[data-reader-stitch]")?.focus({ preventScroll: true })
}

/** 翻过整个跨页，越界时原样保留。 */
function turn(step: number) {
  if (!step || menu.value || picking.value) return
  const next = (step > 0 ? Math.max(...shown.value) : Math.min(...shown.value)) + step
  if (next < 0 || next >= props.book.pageCount) return
  index.value = next
  adjacent.value = undefined
  swapped.value = false
  stitch.enter(step)
  if (port.value) port.value.scrollTop = 0
  emit("turn", next)
}

const WHEEL_IDLE_MS = 100
const WHEEL_THRESHOLD_PX = 16
let lastWheelTime = 0
let wheelDistance = 0

/** 同向连续事件视作一次手势，过滤触控板微动和翻页后的惯性。 */
function onWheel(event: WheelEvent) {
  if (scrolling.value || picking.value || menu.value || event.defaultPrevented) return
  if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
  const { deltaMode, deltaY, deltaX } = event
  if (Math.abs(deltaY) <= Math.abs(deltaX)) return

  event.preventDefault()
  const now = performance.now()
  if (now - lastWheelTime >= WHEEL_IDLE_MS || wheelDistance * deltaY < 0) wheelDistance = 0
  lastWheelTime = now
  if (Math.abs(wheelDistance) >= WHEEL_THRESHOLD_PX) return

  wheelDistance += deltaMode === WheelEvent.DOM_DELTA_PIXEL ? deltaY : Math.sign(deltaY) * WHEEL_THRESHOLD_PX
  if (Math.abs(wheelDistance) >= WHEEL_THRESHOLD_PX) turn(Math.sign(deltaY))
}

/** 只在明确变更查看模式时退出拼页。 */
function update(patch: Partial<ComicReaderSettings>) {
  if (patch.mode && patch.mode !== props.preferences.mode && adjacent.value != null) select()
  if (patch.direction) swapped.value = false
  emit("preferences", { ...props.preferences, ...patch })
}

/** 隐藏时焦点和指针都从浮层移回画布。 */
function toggle() {
  if (menu.value || picking.value) return
  visible.value = !visible.value
  surface.value?.focus({ preventScroll: true })
}

if (router) {
  onBeforeRouteLeave((to) => {
    if (!picking.value || to.name === "lock") return
    picking.value = false
    void nextTick(focusPicker)
    return false
  })
}

useEventListener(window, "keydown", (event) => {
  if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.isComposing || picking.value || menu.value) return
  const target = event.target
  if (target instanceof HTMLElement && (target.isContentEditable || target.closest('input, textarea, select, [role="dialog"], [role="menu"]'))) return
  if (event.key === "Escape" && !document.fullscreenElement) {
    event.preventDefault()
    if (!visible.value) toggle()
    else if (adjacent.value != null) select()
    else if (props.backTo) void router?.push(props.backTo)
    return
  }
  if (event.key === " " && target instanceof HTMLElement && target.closest("button, a")) return
  const step = event.key === "PageDown" ? 1 : event.key === "PageUp" ? -1 : resolveReaderKeyStep(event.key, props.preferences.direction)
  if (step) {
    event.preventDefault()
    turn(step)
  }
})

watch([pages, shown, detecting], ([items, current, active], _, cleanup) => {
  if (active) return
  cleanup(prefetchBookPageUrls(collectAdjacentBookPageUrls(items, current)))
}, { immediate: true })
</script>

<template>
  <div v-bind="mark('root')" class="@container/reader relative h-full min-h-0 min-w-0 overflow-hidden bg-background text-foreground">
    <div class="sr-only" aria-live="polite">
      <span v-bind="mark('page-index')">{{ index }}</span>
      <span v-bind="mark('direction')">{{ preferences.direction }}</span>
      <span v-bind="mark('mode')">{{ preferences.mode }}</span>
      <span v-bind="mark('fit')">{{ preferences.fit }}</span>
      <span v-if="photo">{{ t('photos.viewerBrowse') }}</span>
    </div>
    <div ref="surface" v-bind="mark('surface')" tabindex="-1" class="relative h-full min-h-0 min-w-0 outline-none" @click="toggle" @wheel="onWheel">
      <div ref="port" v-bind="mark('scrollport')" class="h-full min-h-0 w-full" :class="scrolling ? 'overflow-auto overscroll-contain px-3 pt-20 pb-28' : 'overflow-hidden'">
        <div v-bind="mark('page-track')" class="flex min-h-0 w-full items-center justify-center gap-0" :class="wide ? 'min-h-full' : 'h-full max-h-full'">
          <figure v-for="(n, position) in shown" :key="n" v-bind="mark('visible-page')"
            class="grid min-h-0 w-full min-w-0 place-items-center" :class="!wide && 'h-full max-h-full'"
            :style="adjacent == null ? undefined : { flex: ratio(n) + ' 1 0%' }">
            <span v-bind="mark('image-frame')" class="relative flex min-h-0 w-full min-w-0 items-center justify-center" :class="!wide && 'h-full max-h-full'">
              <Button v-if="failed.has(n) || !(pages[n]?.imageUrl || pages[n]?.thumbUrl)" data-reader-retry variant="outline"
                class="relative z-20 h-auto min-h-11 max-w-full whitespace-normal" @click.stop="retry(n)">
                <RotateCcw />{{ t('bookBrowser.retryImage') }}
              </Button>
              <LoaderCircle v-if="!failed.has(n) && !ratios.has(n) && (pages[n]?.imageUrl || pages[n]?.thumbUrl)" aria-hidden="true" class="absolute size-6 animate-spin text-muted-foreground motion-reduce:animate-none" />
              <img v-if="!failed.has(n) && (pages[n]?.imageUrl || pages[n]?.thumbUrl)" :key="attempts.get(n)" v-bind="mark('page-image')" :src="pages[n]?.imageUrl || pages[n]?.thumbUrl"
                :alt="book.title + ' ' + (n + 1)" class="block w-full max-w-full object-contain"
                :class="[stitch.preparing.value && 'invisible', wide ? 'h-auto' : 'h-full max-h-full', adjacent == null ? 'object-center' : position === 0 ? 'object-right' : 'object-left']"
                @load="loaded(n, $event)" @error="imageFailed(n)" />
            </span>
          </figure>
        </div>
      </div>
      <template v-if="!scrolling">
        <button v-for="(side, i) in sides" :key="i" v-bind="mark(i ? 'turn-next' : 'turn-previous')" type="button"
          class="absolute top-0 z-10 w-[18%] cursor-pointer bg-transparent disabled:cursor-default" :class="[i ? 'right-0' : 'left-0', visible ? 'bottom-0' : 'bottom-[max(6rem,calc(env(safe-area-inset-bottom)+5rem))]']"
          :aria-label="side.label" :disabled="side.disabled" @click.stop="turn(side.step)" />
      </template>
      <div v-bind="mark('hud-top')" :inert="!visible"
        class="absolute left-3 top-[max(.75rem,env(safe-area-inset-top))] z-20 flex max-w-[calc(100%-1.5rem)] items-center gap-3 transition motion-reduce:transition-none"
        :class="[!visible && 'pointer-events-none -translate-y-3 opacity-0', stitch.notice.value && '@min-[640px]/reader:max-w-[calc(100%-18rem)]']" @click.stop @wheel.stop>
        <Button v-if="backTo" as-child variant="secondary" class="h-11 rounded-full lg:h-9">
          <RouterLink :to="backTo">
            <LayoutDashboard data-icon="inline-start" aria-hidden="true" />
            <span>{{ backLabel || t('shell.backPrevious') }}</span>
          </RouterLink>
        </Button>
        <h1 v-bind="mark('title')" :title="book.title"
          class="min-w-0 truncate text-base font-medium text-shadow-[0_0_2px_var(--background),0_0_5px_var(--background)]">
          {{ book.title }}
        </h1>
      </div>
      <Transition leave-active-class="motion-safe:transition-opacity motion-safe:duration-150" leave-to-class="opacity-0">
        <span v-if="visible && stitch.notice.value && !menu && !picking" data-reader-auto-notice role="status"
          class="glass-media pointer-events-none absolute top-[calc(max(.75rem,env(safe-area-inset-top))+3.25rem)] right-[max(.75rem,env(safe-area-inset-right))] z-20 flex max-w-[calc(100%-1.5rem)] items-center gap-1.5 rounded-full px-3 py-2 text-xs text-white/90 @min-[640px]/reader:top-[max(1rem,env(safe-area-inset-top))]">
          <Sparkles class="size-3.5 shrink-0" aria-hidden="true" />{{ t('bookBrowser.autoStitched') }}
        </span>
      </Transition>
      <div v-bind="{ ...mark('chrome-overlay'), ...mark('chrome-visible', String(visible)) }" :inert="!visible"
        class="pointer-events-none absolute inset-x-0 bottom-[max(1rem,env(safe-area-inset-bottom))] z-20 flex justify-center px-1 transition motion-reduce:transition-none"
        :class="visible ? 'translate-y-0 opacity-100' : 'translate-y-3 opacity-0'" @click.stop @wheel.stop>
        <BookReaderChrome v-model:auto-stitch="autoStitch" :kind="kind" :page-index="index" :page-count="book.pageCount" :adjacent="adjacent" v-bind="preferences"
          @previous="turn(-1)" @next="turn(1)" @menu="menu = $event" @pick="picking = true" @swap="swapped = !swapped" @clear-stitch="select()"
          @update:mode="update({ mode: $event })" @update:fit="update({ fit: $event })" @update:direction="update({ direction: $event })" />
      </div>
    </div>
    <BookStitchPicker v-if="picking" :kind="kind" :pages="pages" :index="index" :adjacent="adjacent" :count="book.pageCount" :rtl="rtl"
      @select="select" @cancel="picking = false; nextTick(focusPicker)" />
  </div>
</template>
