<script setup lang="ts">
import { ref, watch } from "vue"
import { useIntersectionObserver } from "@vueuse/core"
import { ImageOff, RotateCcw } from "lucide-vue-next"
import { Skeleton } from "@/components/ui/skeleton"
const props = defineProps<{ src?: string; label: string; pageNumber: number; current?: boolean; ratio?: number; retryLabel: string }>()
const emit = defineEmits<{ open: []; measure: [ratio: number] }>()
const target = ref<HTMLElement | null>(null)
const visible = ref(typeof IntersectionObserver === "undefined")
const loaded = ref(false)
const failed = ref(false)
const attempt = ref(0)
const aspectRatio = ref(props.ratio ?? 2 / 3)
useIntersectionObserver(target, ([entry]) => { if (entry?.isIntersecting) visible.value = true }, { rootMargin: "160px" })
watch(() => props.src, () => { loaded.value = false; failed.value = false; attempt.value = 0; aspectRatio.value = props.ratio ?? 2 / 3 })
function onImageLoad(event: Event) {
  const image = event.target as HTMLImageElement
  if (image.naturalWidth > 0 && image.naturalHeight > 0) {
    aspectRatio.value = image.naturalWidth / image.naturalHeight
    emit("measure", aspectRatio.value)
  }
  loaded.value = true
}
function activate() { if (failed.value) { failed.value = false; attempt.value++ } else emit("open") }
</script>
<template>
  <button ref="target" type="button" data-book-preview-tile
    :data-aspect-ratio="String(aspectRatio)"
    class="group relative max-w-full min-w-0 shrink-0 cursor-pointer overflow-hidden rounded-[1rem] border border-border/70 bg-muted/30 p-0 text-left transition-[border-color,box-shadow] hover:border-primary/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    :style="{ width: `calc(var(--preview-height, 10rem) * ${aspectRatio})`, aspectRatio: String(aspectRatio) }"
    :class="current ? 'border-primary' : ''" :aria-current="current ? 'page' : undefined" :aria-label="failed ? retryLabel : label" @click="activate">
    <Skeleton v-if="src && !loaded && !failed" class="absolute inset-0 rounded-none" />
    <img v-if="visible && src && !failed" :key="attempt" :src="src" :alt="label" loading="lazy" decoding="async" fetchpriority="low"
      class="absolute inset-0 size-full object-contain transition-opacity motion-reduce:transition-none" :class="loaded ? 'opacity-100' : 'opacity-0'" @load="onImageLoad" @error="failed = true" />
    <span v-if="failed || !src" class="absolute inset-0 flex items-center justify-center text-muted-foreground"><RotateCcw v-if="failed" class="size-6" /><ImageOff v-else class="size-6" /></span>
    <span v-if="current" class="pointer-events-none absolute inset-0 rounded-[inherit] inset-ring-2 inset-ring-primary" />
    <span class="absolute bottom-2 right-2 rounded-md bg-background/90 px-1.5 py-0.5 text-xs tabular-nums text-foreground shadow-sm">{{ pageNumber }}</span>
  </button>
</template>
