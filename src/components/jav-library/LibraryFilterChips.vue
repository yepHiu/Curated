<script setup lang="ts">
import { ref } from "vue"
import { useResizeObserver } from "@vueuse/core"
import { X } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Badge } from "@/components/ui/badge"

export type FilterChip = { key: string; label: string; clear: () => void }

defineProps<{ chips: readonly FilterChip[] }>()

const { t } = useI18n()
const chipStrip = ref<HTMLElement | null>(null)
const chipButtons = ref<HTMLButtonElement[]>([])
const leftFade = ref(0)
const rightFade = ref(0)

/** 只在筛选条两侧有被遮挡的条件时显示渐隐。 */
function updateChipFades() {
  const strip = chipStrip.value
  if (!strip) return
  const { scrollLeft, scrollWidth, clientWidth } = strip
  // 窄屏时缩短渐隐区域，保留条件文字。
  const limit = Math.min(24, clientWidth * 0.15)
  /** 按当前侧溢出的实际宽度收起渐隐。 */
  const fade = (hidden: number) => hidden <= 1 ? 0 : Math.min(limit, hidden)
  leftFade.value = fade(scrollLeft)
  rightFade.value = fade(scrollWidth - clientWidth - scrollLeft)
}

useResizeObserver(/* 条件数量或宽度变化后重新测量。 */ () => [chipStrip.value, ...chipButtons.value], updateChipFades)
</script>

<template>
  <div
    ref="chipStrip"
    data-library-filter-chips
    class="flex min-w-0 flex-1 flex-nowrap items-center justify-end gap-1.5 overflow-x-auto"
    :class="{ 'fade-edges': leftFade || rightFade }"
    :style="{ '--fade-left': `${leftFade}px`, '--fade-right': `${rightFade}px` }"
    @scroll.passive="updateChipFades"
  >
    <Badge
      v-for="chip in chips"
      :key="chip.key"
      as-child
      variant="secondary"
    >
      <button
        ref="chipButtons"
        type="button"
        class="min-h-11 max-w-[10rem] lg:min-h-8"
        :title="chip.label"
        :data-library-filter-chip="chip.key"
        :aria-label="t('library.savedViewClearChipAria', { label: chip.label })"
        @click="chip.clear"
      >
        <span class="min-w-0 truncate">{{ chip.label }}</span>
        <X data-icon="inline-end" aria-hidden="true" />
      </button>
    </Badge>
  </div>
</template>

<style scoped>
@media (forced-colors: none) and (prefers-contrast: no-preference) {
  .fade-edges {
    mask-image: linear-gradient(to right, transparent, black var(--fade-left), black calc(100% - var(--fade-right)), transparent);
    scroll-padding-inline: min(24px, 15%);
  }
}
</style>
