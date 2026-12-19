<script setup lang="ts">
import { useI18n } from "vue-i18n"
defineProps<{ kind: "comics" | "photos"; pageCount: number; addedAt: string }>()
const { t } = useI18n()
function dateLabel(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? '—' : date.toISOString().slice(0, 10) }
</script>
<template>
  <dl class="mt-2 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm tabular-nums text-muted-foreground">
    <div>
      <dt class="sr-only">{{ t(kind === 'photos' ? 'photos.previewTitle' : 'bookBrowser.pages') }}</dt>
      <dd>{{ t(kind + '.pageCount', { count: pageCount }) }}</dd>
    </div>
    <div class="flex flex-wrap gap-x-1.5">
      <dt>{{ t('bookBrowser.addedAt') }}</dt>
      <dd>{{ dateLabel(addedAt) }}</dd>
    </div>
  </dl>
</template>
