<script setup lang="ts">
import type { CuratedFrameSelectionToggle } from "@/lib/curated-frames/selection"
import { computed, ref } from "vue"
import { usePreferredReducedMotion } from "@vueuse/core"
import { useI18n } from "vue-i18n"
import { Film } from "lucide-vue-next"
import type { CuratedFrameDbRow } from "@/lib/curated-frames/db"

const props = defineProps<{
  row: CuratedFrameDbRow
  imageUrl: string
  positionLabel: string
  batchMode: boolean
  selected: boolean
  nearDuplicate: boolean
  sectionActor?: string | null
}>()

const emit = defineEmits<{
  toggleSelection: [payload: CuratedFrameSelectionToggle]
  open: [row: CuratedFrameDbRow, sectionActor?: string]
  contextmenu: [event: MouseEvent, row: CuratedFrameDbRow, sectionActor?: string]
}>()

const { t } = useI18n()
const motionActive = ref(false)
const motionFailed = ref(false)
const reducedMotion = usePreferredReducedMotion()
const hasMotion = computed(() => props.row.motion?.status === "ready" && Boolean(props.row.motion.artifactUrl))

function setMotionActive(active: boolean) {
  if (hasMotion.value) motionActive.value = active && reducedMotion.value !== 'reduce' && !motionFailed.value
}

function toggleSelection(event: MouseEvent) {
  emit("toggleSelection", { id: props.row.id, sectionActor: props.sectionActor || undefined, shiftKey: event.shiftKey })
}

function onImageClick(event: MouseEvent) {
  if (props.batchMode && event.shiftKey) {
    toggleSelection(event)
    return
  }
  emit("open", props.row, props.sectionActor || undefined)
}
</script>

<template>
  <div
    class="@container relative min-w-0 overflow-hidden rounded-2xl glass-card transition-[box-shadow,border-color] duration-150 motion-reduce:transition-none"
    :class="batchMode && selected
      ? 'border-2 border-primary shadow-lg shadow-primary/20'
      : ['border hover:border-primary/40 hover:shadow-lg', nearDuplicate ? 'border-warning/70' : 'border-border/70']"
    @mouseenter="setMotionActive(true)"
    @mouseleave="setMotionActive(false)"
    @contextmenu.prevent="emit('contextmenu', $event, row, sectionActor || undefined)"
  >
    <span
      v-if="nearDuplicate"
      class="pointer-events-none absolute top-2 right-2 z-10 rounded-full bg-warning px-2 py-0.5 text-[11px] font-medium text-warning-foreground shadow-sm"
    >
      {{ t("curated.duplicateReviewBadge") }}
    </span>
    <span
      v-if="row.motion"
      class="pointer-events-none absolute bottom-12 right-2 z-10 inline-flex items-center gap-1 rounded-full bg-background/90 px-2 py-1 text-[11px] font-medium text-foreground shadow-sm"
      :title="row.motion.status === 'ready' ? t('curated.motionAvailable') : t('curated.motionProcessing')"
    >
      <Film class="size-3" aria-hidden="true" />
      <span class="sr-only">{{ row.motion.status === "ready" ? t("curated.motionAvailable") : t("curated.motionProcessing") }}</span>
    </span>
    <button
      type="button"
      class="block w-full cursor-pointer text-left select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      :aria-label="`${t('curated.viewFrameDetails')} · ${row.code} · ${positionLabel}`"
      @click="onImageClick"
      @focusin="setMotionActive(true)"
      @focusout="setMotionActive(false)"
    >
      <div class="relative aspect-video w-full bg-black/80">
        <img
          v-if="motionActive && hasMotion && row.motion?.contentType === 'image/gif'"
          :src="row.motion.artifactUrl"
          :alt="t('curated.motionAvailable')"
          class="h-full w-full object-contain"
          @error="motionFailed = true; motionActive = false"
        />
        <video
          v-else-if="motionActive && hasMotion"
          :src="row.motion?.artifactUrl"
          :poster="imageUrl"
          class="h-full w-full object-contain"
          autoplay
          muted
          loop
          playsinline
          preload="metadata"
          :aria-label="t('curated.motionAvailable')"
          @error="motionFailed = true; motionActive = false"
        />
        <img
          v-else
          :src="imageUrl"
          :alt="row.code"
          class="h-full w-full object-contain"
          loading="lazy"
          decoding="async"
        />
      </div>
      <div v-if="!batchMode" class="p-3">
        <p class="flex gap-1 text-xs text-muted-foreground">
          <span class="truncate" :title="row.code">{{ row.code }}</span>
          <span class="shrink-0 whitespace-nowrap"> · {{ positionLabel }}</span>
        </p>
      </div>
    </button>
    <button
      v-if="batchMode"
      type="button"
      data-frame-batch-toggle
      class="flex h-11 w-full cursor-pointer items-center gap-1 px-2 text-xs text-muted-foreground select-none hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring aria-pressed:bg-primary/10 aria-pressed:text-primary sm:px-3"
      :aria-pressed="selected"
      :aria-label="`${t('curated.batchSelectFrame')} · ${row.code} · ${positionLabel}`"
      :title="t('curated.multiSelectHint')"
      @click="toggleSelection"
    >
      <span class="flex min-w-0 gap-1 text-left @max-[11rem]:flex-col @max-[11rem]:gap-0">
        <span class="truncate" :title="row.code">{{ row.code }}</span>
        <span class="shrink-0 whitespace-nowrap"><span class="@max-[11rem]:hidden"> · </span>{{ positionLabel }}</span>
      </span>
      <span class="ml-auto shrink-0 font-medium text-primary">{{ t(selected ? 'curated.batchSelectedFrame' : 'curated.batchSelectFrame') }}</span>
    </button>
  </div>
</template>
