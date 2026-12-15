<script setup lang="ts">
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
  toggleSelection: [id: string, sectionActor?: string]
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
</script>

<template>
  <div
    class="group relative min-w-0 overflow-hidden rounded-2xl border glass-card transition hover:border-primary/40 hover:shadow-lg"
    :class="[
      nearDuplicate ? 'border-warning/70' : 'border-border/70',
      batchMode && selected && 'ring-2 ring-primary',
    ]"
    @mouseenter="setMotionActive(true)"
    @mouseleave="setMotionActive(false)"
  >
    <label
      v-if="batchMode"
      class="absolute top-0 left-0 z-10 flex size-11 cursor-pointer items-center justify-center rounded-full focus-within:ring-2 focus-within:ring-inset focus-within:ring-ring"
      :title="t('curated.exportToggleAria')"
      @click.stop
    >
      <input
        type="checkbox"
        class="size-5 cursor-pointer rounded accent-primary lg:size-4"
        :checked="selected"
        :aria-label="t('curated.exportToggleAria')"
        @change="emit('toggleSelection', row.id, sectionActor || undefined)"
      />
    </label>
    <span
      v-if="nearDuplicate"
      class="absolute top-2 right-2 z-10 rounded-full bg-warning px-2 py-0.5 text-[11px] font-medium text-warning-foreground shadow-sm"
    >
      {{ t("curated.duplicateReviewBadge") }}
    </span>
    <span
      v-if="row.motion"
      class="absolute bottom-12 right-2 z-10 inline-flex items-center gap-1 rounded-full bg-background/90 px-2 py-1 text-[11px] font-medium text-foreground shadow-sm"
      :title="row.motion.status === 'ready' ? t('curated.motionAvailable') : t('curated.motionProcessing')"
    >
      <Film class="size-3" aria-hidden="true" />
      <span class="sr-only">{{ row.motion.status === "ready" ? t("curated.motionAvailable") : t("curated.motionProcessing") }}</span>
    </span>
    <button
      type="button"
      class="block w-full text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      @contextmenu.prevent="emit('contextmenu', $event, row, sectionActor || undefined)"
      @click="emit('open', row, sectionActor || undefined)"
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
      <div class="p-3">
        <p class="flex gap-1 text-xs text-muted-foreground">
          <span class="truncate" :title="row.code">{{ row.code }}</span>
          <span class="shrink-0 whitespace-nowrap"> · {{ positionLabel }}</span>
        </p>
      </div>
    </button>
  </div>
</template>
