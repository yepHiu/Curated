<script setup lang="ts">
import { ref } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useLocalLibraryService, type LocalMovie } from "@/services/local-library-service"

const props = defineProps<{ movie: LocalMovie }>()
const emit = defineEmits<{ linked: [] }>()
const { t } = useI18n()
const service = useLocalLibraryService()
const path = ref("")
const preview = ref<Awaited<ReturnType<typeof service.relink>>>()
const failed = ref(false)
const busy = ref(false)
async function submit() {
  if (busy.value || !path.value.trim()) return
  busy.value = true
  failed.value = false
  try {
    const result = await service.relink(props.movie, path.value.trim(), preview.value?.confirmation)
    if (preview.value) emit("linked")
    else preview.value = result
  } catch {
    preview.value = undefined
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <details class="rounded-lg border p-3 text-sm">
    <summary class="cursor-pointer font-medium">{{ t('localLibrary.relink') }}</summary>
    <form class="mt-3 space-y-3" :aria-busy="busy" @submit.prevent="submit">
      <template v-if="preview">
        <p class="break-all">{{ preview.from }} → {{ preview.to }}</p>
        <p>{{ t('localLibrary.mergeHint') }}</p>
      </template>
      <template v-else>
        <p class="text-muted-foreground">{{ t('localLibrary.relinkHint') }}</p>
        <label class="grid min-w-0 gap-1">{{ t('localLibrary.newPath') }}<Input v-model="path" :disabled="busy" required /></label>
      </template>
      <p v-if="failed" role="alert" class="text-destructive">{{ t('localLibrary.relinkFailed') }}</p>
      <div class="flex flex-wrap gap-2">
        <Button v-if="preview" type="button" variant="outline" :disabled="busy" @click="preview = undefined">{{ t('localLibrary.cancel') }}</Button>
        <Button type="submit" class="max-sm:min-h-11" :disabled="busy || !path.trim()">{{ t(preview ? 'localLibrary.confirmRelink' : 'localLibrary.previewRelink') }}</Button>
      </div>
    </form>
  </details>
</template>
