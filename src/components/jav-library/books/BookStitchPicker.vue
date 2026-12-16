<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Columns2, Plus, RotateCcw } from "lucide-vue-next"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Button } from "@/components/ui/button"
import type { ComicPage } from "@/domain/comic/types"

const props = defineProps<{
  kind: "photos" | "comics"
  pages: readonly Pick<ComicPage, "thumbUrl" | "imageUrl">[]
  index: number
  count: number
  adjacent?: number
  rtl: boolean
}>()
const emit = defineEmits<{ select: [index: number]; cancel: [] }>()
const { t } = useI18n()
const failed = ref(new Set<number>())
const candidates = computed(() => {
  const step = props.rtl ? -1 : 1
  return [props.index - step, props.index, props.index + step]
})

/** 页码表示作品顺序，左右位置由阅读方向决定。 */
function label(index: number) {
  if (props.index === index) return t("bookBrowser.current")
  if (props.adjacent === index) return t("bookBrowser.joined")
  if (props.kind === "photos") return t(index < props.index ? "photos.viewerPrevious" : "photos.viewerNext")
  return t(index < props.index ? "comics.readerPrevious" : "comics.readerNext")
}

/** 缩略图失败时可重试，不阻塞另外一侧。 */
function choose(index: number) {
  if (failed.value.delete(index)) return
  if (index !== props.index) emit("select", index)
}

/** 将焦点移到实际按下的方向，不让方向键穿透到画布。 */
function focusSide(event: KeyboardEvent, position: number) {
  const dialog = event.currentTarget as HTMLElement
  dialog.querySelector<HTMLButtonElement>('[data-stitch-position="' + position + '"]')?.focus()
}
</script>

<template>
  <Dialog open @update:open="!$event && emit('cancel')">
    <DialogContent
      data-stitch-picker
      :show-close-button="false"
      :aria-describedby="undefined"
      class="max-h-[96dvh] max-w-[calc(100%-12px)] gap-3 overflow-auto border-0 p-3 sm:max-w-4xl sm:gap-5 sm:p-6"
      @keydown.left.stop.prevent="focusSide($event, 0)"
      @keydown.right.stop.prevent="focusSide($event, 2)"
      @click.self="emit('cancel')"
    >
      <DialogTitle class="flex items-center justify-center gap-2 text-center text-base">
        <Columns2 class="size-5 shrink-0" aria-hidden="true" />
        {{ t(kind === 'photos' ? 'bookBrowser.joinPhoto' : 'bookBrowser.joinComic', { n: index + 1 }) }}
      </DialogTitle>
      <div class="grid grid-cols-3 gap-2 sm:gap-4" @click.self="emit('cancel')">
        <template v-for="(n, position) in candidates" :key="n">
          <div v-if="n < 0 || n >= count" class="flex items-center justify-center text-center text-xs text-muted-foreground">
            {{ t(n < 0 ? 'bookBrowser.first' : 'bookBrowser.last') }}
          </div>
          <button
            v-else
            type="button"
            :data-stitch-position="position"
            :data-stitch-index="n"
            :aria-current="n === index ? 'page' : undefined"
            :disabled="!pages[n] || (!pages[n]?.thumbUrl && !pages[n]?.imageUrl) || (n === index && !failed.has(n))"
            class="group flex min-w-0 flex-col items-center gap-2 rounded-xl focus-visible:ring-2 focus-visible:ring-ring enabled:cursor-pointer"
            @click="choose(n)"
          >
            <span
              class="flex aspect-[5/7] max-h-[max(76px,calc(90dvh-170px))] w-full items-center justify-center overflow-hidden rounded-xl bg-muted/60 shadow-card"
              :class="n === index ? 'ring-2 ring-primary' : 'group-enabled:group-hover:ring-2 group-enabled:group-hover:ring-primary/70'"
            >
              <RotateCcw v-if="failed.has(n)" class="size-6" :aria-label="t('bookBrowser.retryImage')" />
              <img v-else-if="pages[n]?.thumbUrl || pages[n]?.imageUrl" :src="pages[n]?.thumbUrl || pages[n]?.imageUrl" alt="" class="size-full object-contain" @error="failed.add(n)" />
              <span v-else>—</span>
            </span>
            <span class="flex min-h-11 w-full items-center justify-center gap-1 rounded-full px-0.5 text-xs font-medium sm:text-sm" :class="n === index ? 'glass-selected' : 'glass-control group-enabled:group-hover:bg-primary group-enabled:group-hover:text-primary-foreground'">
              <Plus v-if="n !== index && n !== adjacent" class="hidden size-4 sm:block" aria-hidden="true" />
              {{ label(n) }} · {{ n + 1 }}
            </span>
          </button>
        </template>
      </div>
      <Button variant="ghost" class="min-h-11 justify-self-center" data-stitch-cancel @click="emit('cancel')">{{ t('common.cancel') }}</Button>
    </DialogContent>
  </Dialog>
</template>
