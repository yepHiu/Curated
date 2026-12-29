<script setup lang="ts">
import { inject, onBeforeUnmount, onMounted, ref, watch } from "vue"
import { previewQueueKey, type PreviewTicket } from "./preview-queue"
import type { BoardLocale, BoardThemeMode, BoardWidthPreset, ControlSpecimen } from "./types"

const props = defineProps<{
  specimen: ControlSpecimen
  theme: BoardThemeMode
  locale: BoardLocale
  width: BoardWidthPreset
  interactive: boolean
  priority: boolean
}>()
const emit = defineEmits<{ exit: []; loading: [value: boolean] }>()
const queue = inject(previewQueueKey)
const stage = ref<HTMLElement>()
const started = ref(false)
const ready = ref(false)
const failed = ref(false)
let timer: number | undefined
let ticket: PreviewTicket | undefined
function start() {
  started.value = true
  timer = window.setTimeout(() => finish(false), 20000)
}
function finish(success: boolean) {
  window.clearTimeout(timer)
  ticket?.finish()
  ready.value = success
  failed.value = !success
  emit("loading", false)
}
onMounted(() => {
  emit("loading", true)
  if (!queue) return start()
  ticket = queue.enqueue({ element: stage.value!, iframe: true, start })
  if (props.priority || props.interactive) ticket.prioritize()
})
watch(() => props.priority, priority => { if (priority) ticket?.prioritize() })
onBeforeUnmount(() => {
  window.clearTimeout(timer)
  ticket?.finish()
})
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
  <div
    ref="stage"
    data-board-content
    :aria-busy="!ready"
    :data-board-theme="theme"
    :class="{ dark: theme === 'dark' }"
    class="relative"
    :style="frameStyle()"
  >
    <span v-if="!ready" class="absolute inset-4 text-xs text-muted-foreground">正在加载…</span>
    <iframe
      v-if="started"
      data-board-preview
      :title="specimen.title"
      :src="'/src/dev/control-board/preview.html#' + params"
      :inert="!interactive"
      :tabindex="interactive ? 0 : -1"
      :class="[!interactive && 'pointer-events-none', !ready && 'invisible']"
      class="block size-full border-0"
      @preview-ready="finish(true)"
      @preview-failed="finish(false)"
      @preview-exit="emit('exit')"
    />
  </div>
</template>
