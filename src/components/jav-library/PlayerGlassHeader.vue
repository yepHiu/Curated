<script setup lang="ts">
import { computed } from "vue"
import type { MovieFile } from "@/domain/movie/types"
import MoviePartSelect from "./MoviePartSelect.vue"

const props = defineProps<{
  title?: string
  code?: string
  files?: Pick<MovieFile, "id" | "fileName" | "partIndex" | "ltxAuto" | "ltxManual">[]
  fileId?: string
  fileName?: string
  portalTo?: HTMLElement
  disabled?: boolean
  diagnostics?: boolean
  visible: boolean
  macChrome?: boolean
}>()
const emit = defineEmits<{ select: [fileId: string] }>()
const heading = computed(() => props.title || props.code || "Curated")
const details = computed(() => {
  const fileName = (props.files?.length ?? 0) > 1 ? undefined : props.files?.[0]?.fileName || props.fileName
  const file = props.files?.[0]
  const version = fileName && (file?.ltxAuto || file?.ltxManual) && !/ltx/i.test(fileName) ? "LTX" : undefined
  return [props.code, version, fileName].filter(value => value && value !== heading.value).join(" · ")
})
</script>

<template>
  <header
    class="pointer-events-none absolute inset-x-0 top-0 flex items-center justify-between gap-3 px-3 transition-opacity motion-reduce:transition-none sm:px-5"
    :class="[
      visible ? 'opacity-100' : 'opacity-0 has-[:focus-visible]:opacity-100',
      macChrome ? 'pt-12' : 'bg-gradient-to-b from-black/55 via-black/20 to-transparent pb-4 pt-[calc(var(--app-header-min-height)+0.25rem)] sm:bg-none sm:pb-0 sm:pt-5',
    ]"
  >
    <div class="player-glass glass-media min-w-0 rounded-3xl border border-white/15 px-4 py-2 text-white" :class="{ invisible: diagnostics }">
      <p data-player-heading-title class="truncate font-medium" :title="heading">{{ heading }}</p>
      <p v-if="details" data-player-heading-code class="truncate text-xs leading-5 text-white/80">{{ details }}</p>
    </div>
    <div
      v-if="files && files.length > 1"
      class="player-glass glass-media w-64 max-w-[45%] shrink-0 rounded-full border border-white/15 text-white"
      :class="visible ? 'pointer-events-auto' : 'has-[:focus-visible]:pointer-events-auto'"
    >
      <MoviePartSelect :files="files" :model-value="fileId" :portal-to="portalTo" :disabled="disabled" @update:model-value="emit('select', $event)" />
    </div>
  </header>
</template>

<style scoped>
header :deep([data-movie-part-select]) {
  width: 100%;
  border-color: transparent;
  background-color: transparent;
  box-shadow: none;
}
header :deep([data-movie-part-select] svg) { color: inherit; opacity: 0.8; }
header :deep([data-movie-part-select]:hover) { background-color: var(--border-strong); }
header :deep([data-movie-part-select]:focus-visible) { outline: 2px solid var(--primary); }
</style>
