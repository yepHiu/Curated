<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Aperture, CalendarDays, Film, ScanLine } from "lucide-vue-next"
import type { CaptureInsights, PersonalInsightsRange } from "@/api/types"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Progress } from "@/components/ui/progress"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { curatedFramesRevision } from "@/lib/curated-frames/revision"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{ range: PersonalInsightsRange; timezone: string }>()
const service = useLibraryService()
const { t, locale } = useI18n()
const data = ref<CaptureInsights>()
const failed = ref(false)
const saving = ref(false)
const saveError = ref(false)
const groups = ["movies", "actors", "tags"] as const
const metrics = [
  ["frames", Aperture], ["movies", Film], ["positions", ScanLine], ["days", CalendarDays],
] as const
const expanded = ref<Record<string, boolean>>({})
const number = computed(() => new Intl.NumberFormat(locale.value))
let sequence = 0
async function load() {
  const id = ++sequence
  data.value = undefined
  expanded.value = {}
  failed.value = false
  try {
    const next = await service.getCaptureInsights({ range: props.range, timezone: props.timezone })
    if (id === sequence) data.value = next
  } catch {
    if (id === sequence) failed.value = true
  }
}
watch([() => props.range, () => props.timezone, curatedFramesRevision], load, { immediate: true })
onBeforeUnmount(() => sequence++)
async function changeEnabled(enabled: boolean) {
  if (saving.value || !data.value?.canEdit) return
  saving.value = true
  saveError.value = false
  try {
    const result = await service.setCaptureRecommendations(enabled)
    if (data.value) data.value.enabled = result.enabled
    else await load()
  } catch {
    saveError.value = true
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="failed" role="alert" class="flex items-center gap-3 text-sm">
    {{ t("captures.loadError") }}
    <Button variant="outline" @click="load">{{ t("insights.retry") }}</Button>
  </div>
  <Skeleton v-else-if="!data" class="h-48 rounded-2xl" role="status" :aria-label="t('captures.title')" />
  <template v-else>
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4" data-capture-metrics>
      <Card v-for="[key, icon] in metrics" :key="key" class="gap-2 py-4">
        <CardContent class="px-4">
          <div class="flex items-center gap-2 text-sm text-muted-foreground">
            <component :is="icon" class="size-4" aria-hidden="true" />{{ t('captures.' + key) }}
          </div>
          <p class="mt-2 text-2xl font-semibold tabular-nums">{{ number.format(data.total[key]) }}</p>
        </CardContent>
      </Card>
    </div>
    <div v-if="!data.total.frames" class="rounded-2xl border border-dashed p-8 text-center text-muted-foreground">
      {{ t("captures.empty") }}
    </div>
    <div v-else class="grid items-start gap-4 lg:grid-cols-3">
      <Card v-for="key in groups" :key="key" class="min-w-0 gap-4">
        <CardHeader><CardTitle class="text-base">{{ t('captures.rank_' + key) }}</CardTitle></CardHeader>
        <CardContent class="space-y-4">
          <p v-if="!data[key].length" class="text-sm text-muted-foreground">{{ t('captures.noCredits') }}</p>
          <div v-for="(row, index) in data[key].slice(0, expanded[key] ? 25 : 5)" :key="index" class="space-y-1.5">
            <div class="flex items-baseline justify-between gap-2 text-sm">
              <span class="truncate font-medium" :title="row.name">{{ row.name }}</span>
              <span class="shrink-0 tabular-nums">{{ t('captures.count', { n: number.format(row.frames) }) }}</span>
            </div>
            <Progress :model-value="100 * (key === 'movies' ? row.frames / data[key][0]!.frames : row.movies / data[key][0]!.movies)" class="h-1.5" :aria-label="row.name" />
            <p class="text-xs leading-relaxed text-muted-foreground">
              {{ key === 'movies' ? t('captures.locations', { n: row.positions, d: row.days }) : t('captures.titles', { n: row.movies }) }}
              <span v-if="key !== 'movies' && row.watched"> · {{ t('captures.coverage', { n: row.covered, total: row.watched }) }}</span>
            </p>
          </div>
          <Button v-if="data[key].length > 5" variant="ghost" class="w-full" :aria-expanded="!!expanded[key]" @click="expanded[key] = !expanded[key]">
            {{ expanded[key] ? t('insights.showLess') : t('captures.more') }}
          </Button>
        </CardContent>
      </Card>
    </div>
    <p class="text-sm leading-relaxed text-muted-foreground">{{ t("captures.method") }}</p>
    <div class="flex items-center justify-between gap-4 rounded-2xl border border-border/70 glass-card p-4">
      <div class="space-y-1">
        <label for="capture-recommendations" class="text-sm font-medium">{{ t("captures.switch") }}</label>
        <p class="text-xs leading-relaxed text-muted-foreground">{{ t("captures.privacy") }}</p>
        <p v-if="!data.canEdit" class="text-xs text-muted-foreground">{{ t("captures.readonly") }}</p>
        <p v-if="saveError" role="alert" class="text-sm text-destructive">{{ t("captures.saveError") }}</p>
      </div>
      <Switch id="capture-recommendations" :aria-label="t('captures.switch')" :model-value="data.enabled" :disabled="saving || !data.canEdit" @update:model-value="changeEnabled" />
    </div>
  </template>
</template>
