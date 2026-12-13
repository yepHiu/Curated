<script setup lang="ts">
import { onBeforeUnmount, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"

const props = defineProps<{ movie: LocalMovie, disabled: boolean }>()
const emit = defineEmits<{ updated: [movie: LocalMovie] }>()
const service = useLocalLibraryService()
const { t, locale } = useI18n()
const entity = ref(props.movie.wikidataId ?? "")
const busy = ref(false)
const failed = ref(false)
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())

async function update(remove: boolean) {
  if (busy.value || props.disabled) return
  busy.value = true
  failed.value = false
  try {
    const language = locale.value.startsWith("zh") ? "zh-CN" : locale.value.startsWith("ja") ? "ja" : "en"
    const result = remove ? await service.clearWikidata(props.movie)
      : await service.wikidata(props.movie, entity.value.trim().toUpperCase(), language, controller.signal)
    if (!controller.signal.aborted) {
      entity.value = result.wikidataId ?? ""
      emit("updated", result)
    }
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-2 text-sm" data-local-source>
    <p v-if="movie.wikidataId" class="break-words text-muted-foreground">
      {{ ['Wikidata', movie.wikidataId, movie.wikidataTitle, movie.wikidataDescription].filter(Boolean).join(' · ') }}
    </p>
    <details>
      <summary class="cursor-pointer font-medium">{{ t('localLibrary.lookup') }}</summary>
      <form class="mt-2 space-y-2" :aria-busy="busy" @submit.prevent="update(false)">
        <p class="text-muted-foreground">{{ t('localLibrary.onlineHint') }}</p>
        <div class="flex flex-wrap items-end gap-2">
          <label class="grid min-w-0 flex-1 basis-36 gap-1">{{ t('localLibrary.entity') }}
            <Input v-model="entity" required pattern="[Qq][1-9][0-9]{0,11}" maxlength="13" placeholder="Q25188" :disabled="disabled || busy" />
          </label>
          <Button type="submit" class="max-sm:min-h-11" :disabled="disabled || busy">{{ t(busy ? 'localLibrary.loading' : 'localLibrary.fetch') }}</Button>
          <Button v-if="movie.wikidataId" type="button" variant="outline" :disabled="disabled || busy" @click="update(true)">{{ t('localLibrary.unlink') }}</Button>
        </div>
        <p v-if="failed" role="alert" class="text-destructive">{{ t('localLibrary.lookupFailed') }}</p>
      </form>
    </details>
  </div>
</template>
