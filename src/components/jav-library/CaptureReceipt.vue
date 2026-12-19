<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from "@/components/jav-library/PlayerButton.vue"
import { Loader2, Check, AlertTriangle, X } from 'lucide-vue-next'
import type { CaptureJob } from '@/composables/use-curated-capture-queue'
const props = defineProps<{ job: Pick<CaptureJob, 'positionSec' | 'phase' | 'preview' | 'error' | 'committed'> & Partial<Pick<CaptureJob, 'exporting' | 'candidate'>> & { movie: { code: string } }; pending: number; savedCount?: number; retryable?: boolean }>()
defineEmits<{ retry: []; retryExport: []; view: []; dismiss: []; download: []; compress: [] }>()
const { t } = useI18n()
const busy = computed(() => ['capturing', 'queued', 'saving'].includes(props.job.phase))
const time = computed(() => {
  const seconds = Math.max(0, Math.floor(props.job.positionSec))
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60].map(n => String(n).padStart(2, '0')).join(':')
})
</script>
<template>
  <div class="absolute bottom-[max(11rem,var(--player-clearance,0px))] left-3 z-20 flex max-w-[calc(100%-1.5rem)] items-center gap-2 glass-panel rounded-2xl border border-border p-2 text-foreground sm:bottom-[max(6rem,var(--player-clearance,0px))] sm:left-5 sm:gap-3 max-sm:[&_button]:min-h-11 max-sm:[&_button]:min-w-11" @click.stop @pointerdown.stop @keydown.stop>
    <Button unstyled v-if="job.preview" type="button" class="shrink-0 rounded focus-visible:ring-2 focus-visible:ring-ring" :aria-label="t('curated.captureView')" @click="$emit('view')">
      <img :src="job.preview" :alt="job.movie.code" class="h-9 w-16 rounded object-contain sm:h-[54px] sm:w-24" />
    </Button>
    <div class="flex min-w-0 flex-col gap-1">
      <div class="flex flex-wrap items-center gap-1 text-sm sm:gap-2">
        <Loader2 v-if="busy" class="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
        <AlertTriangle v-else-if="job.error" class="size-4 text-destructive" aria-hidden="true" />
        <Check v-else class="size-4" aria-hidden="true" />
        <span class="font-mono tabular-nums">{{ time }}</span>
        <span>{{ t(busy ? 'curated.captureSaving' : job.committed ? 'curated.captureSaved' : 'curated.captureFailed') }}</span>
      </div>
      <span v-if="pending > 1" class="text-xs text-muted-foreground">{{ t('curated.capturePending', { n: pending }) }}</span>
      <span v-if="savedCount && savedCount > 1" class="text-xs text-muted-foreground">{{ t('curated.captureBatchSaved', { n:savedCount }) }}</span>
      <span v-if="job.error" class="max-w-64 text-xs text-destructive">{{ job.error }}</span>
      <div v-if="(job.phase === 'error' && (job.candidate || retryable)) || job.phase === 'export-error'" class="flex flex-wrap gap-1">
        <Button v-if="job.phase === 'error' && job.candidate" size="sm" variant="ghost" @click="$emit('download')" :tooltip="t('curated.captureDownloadOriginal')">{{ t('curated.captureDownloadOriginal') }}</Button>
        <Button v-if="job.phase === 'error' && job.candidate && job.candidate.blob.size > 12 * 1024 * 1024" size="sm" variant="outline" @click="$emit('compress')" :tooltip="t('curated.captureCompress')">{{ t('curated.captureCompress') }}</Button>
        <Button v-if="job.phase === 'error' && (job.candidate || retryable)" size="sm" variant="outline" @click="$emit('retry')" :tooltip="t('curated.captureRetry')">{{ t('curated.captureRetry') }}</Button>
        <Button v-if="job.phase === 'export-error'" size="sm" variant="outline" :disabled="job.exporting" @click="$emit('retryExport')" :tooltip="t('curated.captureRetryExport')">{{ t('curated.captureRetryExport') }}</Button>
      </div>
    </div>
    <Button v-if="!busy" size="icon-sm" variant="ghost" :aria-label="t('common.close')" :disabled="job.exporting" @click="$emit('dismiss')"><X /></Button>
  </div>
</template>
