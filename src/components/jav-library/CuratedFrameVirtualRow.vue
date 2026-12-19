<script setup lang="ts">
import { ref, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
defineProps<{ columns: number }>()
const host = ref<HTMLElement | null>(null)
const visible = ref(true)
const focused = ref(false)
let observer: IntersectionObserver | undefined
async function revealRow() {
  visible.value = true
  await nextTick()
  host.value?.querySelector<HTMLElement>('button, a[href], [tabindex="0"]')?.focus()
}
onMounted(() => {
  if (typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver(([entry]) => { visible.value = Boolean(entry?.isIntersecting) }, { rootMargin: '600px 0px' })
  if (host.value) observer.observe(host.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>
<template>
  <div
    ref="host"
    :style="{ '--columns': columns }"
    class="frame-row grid gap-4"
    @focusin="focused = true"
    @focusout="focused = Boolean(host?.contains($event.relatedTarget as Node))"
  >
    <slot v-if="visible || focused" />
    <button v-else type="button" class="col-span-full min-h-11 text-sm text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring" @focus="revealRow" @click="revealRow">{{ t('curated.showFrameRow') }}</button>
  </div>
</template>

<style scoped>
.frame-row {
  grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
  /* Match the 16:9 thumbnail inside the 1px border and the h-11 metadata strip. */
  --cell-width: calc((100cqi - (var(--columns) - 1) * var(--spacing) * 4) / var(--columns));
  min-height: calc((var(--cell-width) - 2px) * 9 / 16 + var(--spacing) * 11 + 2px);
}
</style>
