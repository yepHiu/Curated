<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useLocalLibraryService, type LocalLibrary } from "@/services/local-library-service"

const props = defineProps<{ library: LocalLibrary }>()
const emit = defineEmits<{ close: [], moved: [] }>()
const service = useLocalLibraryService()
const { t } = useI18n()
const paths = ref<string[]>(props.library.roots.map(() => ""))
const moves = computed(() => props.library.roots.flatMap((from, i) => {
  const to = paths.value[i]?.trim()
  return to ? [{ from, to }] : []
}))
const preview = ref<Awaited<ReturnType<typeof service.relocate>>>()
const busy = ref(false)
const failed = ref(false)
async function submit() {
  if (busy.value || !moves.value.length) return
  busy.value = true
  failed.value = false
  try {
    const roots = Object.fromEntries(moves.value.map(({ from, to }) => [from, to]))
    const result = await service.relocate(props.library.id, roots, preview.value?.confirmation)
    if (preview.value) emit("moved")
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
  <Dialog :open="true" @update:open="open => { if (!open && !busy) emit('close') }">
    <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-xl">
      <DialogHeader class="min-w-0">
        <DialogTitle class="break-all pr-6">{{ t('localLibrary.relocate') }} · {{ library.name }}</DialogTitle>
        <DialogDescription>{{ t('localLibrary.moveHint') }}</DialogDescription>
      </DialogHeader>
      <form class="min-w-0 space-y-3 text-sm" :aria-busy="busy" @submit.prevent="submit">
        <template v-if="preview">
          <p v-for="move in moves" :key="move.from" class="break-all">{{ move.from }} → {{ move.to }}</p>
          <p role="status">{{ t('localLibrary.moveCount', { n: preview.total }) }}</p>
        </template>
        <template v-else>
          <label v-for="(root, i) in library.roots" :key="root" class="grid min-w-0 gap-1.5 break-all">
            {{ root }}
            <Input v-model="paths[i]" :disabled="busy" :placeholder="t('localLibrary.newRoot')" />
          </label>
        </template>
        <p v-if="failed" role="alert" class="text-destructive">{{ t('localLibrary.moveFailed') }}</p>
        <div class="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" type="button" :disabled="busy" @click="preview ? preview = undefined : emit('close')">{{ t('localLibrary.cancel') }}</Button>
          <Button type="submit" class="max-sm:min-h-11" :disabled="busy || !moves.length">{{ t(busy ? 'localLibrary.loading' : preview ? 'localLibrary.confirmMove' : 'localLibrary.previewMove') }}</Button>
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
