<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"
import type { BoardLocale, BoardThemeMode, BoardWidthPreset, ControlSpecimen } from "./types"

const props = defineProps<{
  specimen: ControlSpecimen
  theme: BoardThemeMode
  locale: BoardLocale
  width: BoardWidthPreset
  interactive: boolean
}>()
const emit = defineEmits<{ exit: []; loading: [value: boolean] }>()
onMounted(() => emit("loading", true))
const ready = ref(false)
const failed = ref(false)
const timer = window.setTimeout(() => { failed.value = !ready.value }, 20000)
onBeforeUnmount(() => window.clearTimeout(timer))
const params = new URLSearchParams({ id: props.specimen.id, theme: props.theme, locale: props.locale })
if (props.interactive) params.set("try", "1")
function frameStyle() {
  if (failed.value) throw new Error("浮层预览未能加载")
  return {
    width: (props.width === "auto" ? props.specimen.stageMinWidth : props.width) + "px",
    height: props.specimen.stageMinHeight + "px",
    colorScheme: props.theme,
  }
}
</script>

<template>
  <div data-board-content :data-board-theme="theme" :class="{ dark: theme === 'dark' }" class="relative" :style="frameStyle()">
    <span v-if="!ready" class="absolute inset-4 text-xs text-muted-foreground">正在加载…</span>
    <iframe
      data-board-preview
      :title="specimen.title"
      :src="'/src/dev/control-board/preview.html#' + params"
      :inert="!interactive"
      :tabindex="interactive ? 0 : -1"
      :class="[!interactive && 'pointer-events-none', !ready && 'invisible']"
      class="block size-full border-0"
      @preview-ready="ready = true; emit('loading', false)"
      @preview-failed="failed = true"
      @preview-exit="emit('exit')"
    />
  </div>
</template>
