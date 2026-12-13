<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import MoviePartSelect from "@/components/jav-library/MoviePartSelect.vue"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"

const props = defineProps<{ movie: LocalMovie, disabled: boolean }>()
const emit = defineEmits<{ change: [id: string] }>()
const service = useLocalLibraryService()
const { t } = useI18n()
const failed = ref(false)
const retry = ref(0)
const items = ref<Awaited<ReturnType<typeof service.sequence>>["items"]>([])
const parts = computed(() => items.value.flatMap(item => item.partIndex ? [{ ...item, partIndex: item.partIndex }] : []))
watch([() => props.movie.id, retry], async (_, __, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  items.value = []
  failed.value = false
  try {
    const result = await service.sequence(props.movie, controller.signal)
    if (!controller.signal.aborted) items.value = result.items
  } catch {
    if (!controller.signal.aborted) failed.value = true
  }
}, { immediate: true })
function change(id: unknown) {
  if (typeof id === "string" && items.value.some(item => item.id === id)) emit("change", id)
}
</script>

<template>
  <Button v-if="failed" variant="outline" @click="retry++">{{ t('localLibrary.retrySequence') }}</Button>
  <MoviePartSelect v-else-if="parts.length" :files="parts" :model-value="movie.id" :disabled="disabled" wrap-file-name @update:model-value="change" />
  <Select v-else-if="items.length" :model-value="movie.id" :disabled="disabled" @update:model-value="change">
    <SelectTrigger class="w-full min-w-0 max-sm:min-h-11" :aria-label="t('localLibrary.episodes')"><SelectValue class="min-w-0 truncate" /></SelectTrigger>
    <SelectContent class="max-w-[calc(100vw-2rem)]">
      <SelectItem v-for="item in items" :key="item.id" :value="item.id">
        <span class="break-all whitespace-normal">{{ t('localLibrary.episode', { season: item.season ?? 0, episode: item.episode }) }} · {{ item.fileName }}</span>
      </SelectItem>
    </SelectContent>
  </Select>
</template>
