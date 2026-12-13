<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { useLocalLibraryService, type LocalSeries } from "@/services/local-library-service"

const props = defineProps<{ series: LocalSeries, source?: string, disabled: boolean }>()
const emit = defineEmits<{ play: [id: string] }>()
const { t } = useI18n()
const service = useLocalLibraryService()
const open = ref(false)
const failed = ref(false)
const retry = ref(0)
type Episode = Awaited<ReturnType<typeof service.sequence>>["items"][number]
const episodes = ref<Episode[]>([])
const finished = (episode: Episode) => episode.durationSec > 0 && episode.positionSec >= episode.durationSec
const seasons = computed(() => {
  const result = new Map<number, Episode[]>()
  for (const episode of episodes.value) {
    const season = episode.season ?? 0
    if (!result.has(season)) result.set(season, [])
    result.get(season)?.push(episode)
  }
  return result
})
watch([open, () => props.series, retry], async (_, __, onCleanup) => {
  if (!open.value) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  episodes.value = []
  failed.value = false
  try {
    const result = await service.sequence(props.series, controller.signal)
    if (controller.signal.aborted) return
    episodes.value = result.items.filter(row => row.episode)
    failed.value = !episodes.value.length
  } catch {
    if (!controller.signal.aborted) failed.value = true
  }
})
</script>

<template>
  <details @toggle="open = ($event.target as HTMLDetailsElement).open">
    <summary class="min-h-11 cursor-pointer break-all text-sm font-semibold">
      {{ series.title }} {{ source }}
      <span class="block text-xs font-normal text-muted-foreground">{{ t('localLibrary.seriesInfo', { seasons: series.seasons, n: series.completed, total: series.total }) }}</span>
    </summary>
    <Button v-if="failed" variant="outline" @click="retry++">{{ t('localLibrary.retrySequence') }}</Button>
    <p v-else-if="!episodes.length" role="status">{{ t('localLibrary.loading') }}</p>
    <template v-else>
      <Button v-if="series.resumeId" variant="outline" :disabled="disabled" @click="emit('play', series.resumeId)">{{ t('localLibrary.continue') }}</Button>
      <section v-for="[season, rows] in seasons" :key="season" class="mt-3 space-y-1">
        <h3 class="text-sm font-medium">{{ t('localLibrary.seasonInfo', { season, n: rows.filter(finished).length, total: rows.length }) }}</h3>
        <Button v-for="episode in rows" :key="episode.id" variant="ghost" :disabled="disabled" class="h-auto min-h-11 w-full justify-start" @click="emit('play', episode.id)">
          <span class="min-w-0 flex-1 text-left">
            <span class="block truncate">{{ t('localLibrary.episode', { season, episode: episode.episode }) }} · {{ episode.title }}</span>
            <progress v-if="episode.durationSec > 0" class="mt-1 block h-1 w-full max-w-36 accent-primary" :aria-label="episode.title" :value="episode.positionSec" :max="episode.durationSec" />
          </span>
        </Button>
      </section>
    </template>
  </details>
</template>
