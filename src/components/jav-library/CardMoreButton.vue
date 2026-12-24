<script setup lang="ts">
import { Ellipsis } from "lucide-vue-next"
import { useI18n } from "vue-i18n"

defineProps<{ title?: string }>()
const emit = defineEmits<{ open: [event: MouseEvent] }>()
const { t } = useI18n()
</script>

<template>
  <button
    type="button"
    data-card-more
    class="absolute top-2 right-2 z-10 hidden size-11 items-center justify-center rounded-full text-foreground focus-visible:ring-2 focus-visible:ring-ring"
    :aria-label="title ? t('shell.moreActions') + ' · ' + title : t('shell.moreActions')"
    @click.stop="emit('open', $event)"
  >
    <span class="grid size-8 place-items-center rounded-full border border-border/50 bg-background/90 shadow-sm">
      <Ellipsis class="size-5" aria-hidden="true" />
    </span>
  </button>
</template>

<style scoped>
@media (max-width: 767px), (pointer: coarse) {
  [data-card-more] { display: inline-flex; }
}
</style>
