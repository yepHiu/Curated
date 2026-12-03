<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CollageLayout } from '@/lib/user-cover-collage'
import type { UserCoverArrangementItem } from '@/lib/user-cover'

const props = defineProps<{ layouts: CollageLayout[]; label: string; sources: Record<string, string>; disabled: boolean }>()
const index = defineModel<number>('index', { required: true })
const layout = computed(() => props.layouts[index.value])
const { t } = useI18n()

function tileStyle(item: UserCoverArrangementItem, canvas: CollageLayout) {
  return {
    left: `${100 * item.x / canvas.canvasWidth}%`,
    top: `${100 * item.y / canvas.canvasHeight}%`,
    width: `${100 * item.width / canvas.canvasWidth}%`,
    height: `${100 * item.height / canvas.canvasHeight}%`,
  }
}
</script>

<template>
  <figure v-if="layout" class="flex min-w-0 flex-col gap-2">
    <figcaption class="text-sm font-medium">{{ label }}</figcaption>
    <div class="relative overflow-hidden rounded-xl bg-[#141826]" :style="{ aspectRatio: `${layout.canvasWidth}/${layout.canvasHeight}` }">
      <img v-for="item in layout.items" :key="item.frameId" :src="sources[item.frameId]" alt="" class="absolute object-cover" :style="tileStyle(item, layout)" />
    </div>
    <div class="flex flex-wrap gap-1" role="group" :aria-label="label">
      <button v-for="(option, i) in layouts" :key="i" type="button" :disabled="disabled" :aria-pressed="i === index"
        :aria-label="t('userCover.layoutOption', { label, n: i + 1 })" class="grid size-11 place-items-center rounded-lg border focus-visible:ring-2 focus-visible:ring-ring"
        :class="i === index ? 'border-primary bg-primary/10 text-primary' : 'border-border text-muted-foreground'" @click="index = i">
        <span class="relative block" :class="option.canvasWidth > option.canvasHeight ? 'w-7' : 'h-7'" :style="{ aspectRatio: `${option.canvasWidth}/${option.canvasHeight}` }" aria-hidden="true">
          <span v-for="item in option.items" :key="item.frameId" class="absolute rounded-[2px] border border-background bg-current" :style="tileStyle(item, option)" />
        </span>
      </button>
    </div>
  </figure>
</template>
