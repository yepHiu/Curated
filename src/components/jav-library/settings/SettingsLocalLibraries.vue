<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Plus } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { HttpClientError } from "@/api/http-client"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog"
import { localLibraryRevision, useLocalLibraryService, type LocalLibrary, type LocalLibraryInput, type LocalSourceCategory } from "@/services/local-library-service"
import SettingsHint from "./SettingsHint.vue"
import LocalRootRelocate from "./LocalRootRelocate.vue"
import LocalLibraryBrowser from "./LocalLibraryBrowser.vue"

const props = withDefaults(defineProps<{ category?: LocalSourceCategory }>(), { category: "video" })
const categoryLabels = { video: "settings.navLibrary", anime: "settings.navAnime", series: "settings.navSeries" }
const sourceActionClass = "h-auto min-h-11 whitespace-normal rounded-2xl py-1 sm:h-8 sm:min-h-8"
const { t } = useI18n()
const service = useLocalLibraryService()
const libraries = ref<LocalLibrary[]>([])
const visibleLibraries = computed(() => libraries.value.filter(lib => (lib.category ?? "video") === props.category))
const editing = ref<string | null>(null)
const moving = ref<LocalLibrary | null>(null)
const current = ref<LocalLibrary | null>(null)
const draft = ref<LocalLibraryInput>({ category: props.category, name: "", profile: "filename", roots: [""], autoScan: false, readNfo: false, readSidecars: false, allowWikidata: false })
const busy = ref(false)
const partial = ref(false)
const scanning = ref("")
const error = ref("")
let disposed = false
onBeforeUnmount(() => { disposed = true })

function edit(lib?: LocalLibrary) {
  editing.value = lib?.id ?? ""
  draft.value = { category: props.category, name: lib?.name ?? "", roots: lib ? [...lib.roots] : [""], profile: lib?.profile ?? "filename", autoScan: !!lib?.autoScan, readNfo: !!lib?.readNfo, readSidecars: !!lib?.readSidecars, allowWikidata: !!lib?.allowWikidata }
  error.value = ""
}
async function refresh(action?: () => Promise<unknown>) {
  partial.value = false
  busy.value = true
  error.value = ""
  try {
    await action?.()
    if (action) localLibraryRevision.value++
    editing.value = null
    libraries.value = (await service.list()).items
  } catch (e) {
    error.value = e instanceof HttpClientError && e.status === 409 ? "conflict" : "failed"
  } finally {
    busy.value = false
  }
}
function save() {
  const id = editing.value
  if (id === null || busy.value) return
  void refresh(() => service.save(id, { ...draft.value, name: draft.value.name.trim(), roots: draft.value.roots.map(p => p.trim()) }))
}
function scan(id: string) {
  scanning.value = id
  void refresh(async () => {
    let task = await service.scan(id)
    while (!disposed && (task.status === "pending" || task.status === "running")) {
      await new Promise(resolve => setTimeout(resolve, 500))
      if (disposed) throw new Error("unmounted")
      task = await service.task(id, task.taskId)
    }
    if (task.status === "partial_failed") partial.value = true
    else if (task.status !== "completed") throw new Error(task.status)
  }).finally(() => { scanning.value = "" })
}
onMounted(() => { void refresh() })
</script>

<template>
  <section
    data-local-libraries
    :aria-labelledby="'local-source-title-' + category"
    :aria-busy="busy"
    class="flex min-w-0 flex-col gap-3 rounded-2xl border border-border/50 bg-muted/5 p-4 text-sm shadow-sm shadow-black/5"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <SettingsHint :text="t(category === 'video' ? 'localLibrary.sourceHint' : 'localLibrary.seriesHint')">
        <h3 :id="'local-source-title-' + category" class="text-sm font-semibold text-foreground">{{ t(category === 'video' ? 'localLibrary.videoSources' : categoryLabels[category]) }}</h3>
      </SettingsHint>
      <Button
        v-if="editing === null" type="button" variant="outline" data-settings-comfortable-control
        class="h-8 min-w-28 rounded-2xl px-3 max-sm:min-h-11" :disabled="busy" @click="edit()"
      >
        <Plus data-icon="inline-start" aria-hidden="true" />{{ t('localLibrary.add') }}
      </Button>
    </div>
    <p v-if="error" role="alert" class="text-destructive">{{ t(`localLibrary.${error}`) }}</p>
    <p v-if="partial" role="status" class="text-muted-foreground">{{ t('localLibrary.partial') }}</p>
    <form v-if="editing !== null" class="min-w-0 space-y-3 border-t border-border/50 pt-3" @submit.prevent="save">
      <label class="grid gap-1.5">{{ t('localLibrary.name') }}<Input v-model="draft.name" required maxlength="80" /></label>
      <label v-if="editing" class="grid gap-1.5">{{ t('localLibrary.category') }}
        <select v-model="draft.category" class="h-8 rounded-2xl border border-border bg-background px-3 text-sm max-sm:min-h-11">
          <option v-for="(label, key) in categoryLabels" :key="key" :value="key">{{ t(label) }}</option>
        </select>
      </label>
      <div v-for="(_, i) in draft.roots" :key="i" class="flex items-end gap-2">
        <label class="grid min-w-0 flex-1 gap-1.5">{{ t('localLibrary.path') }} {{ i+1 }}<Input v-model="draft.roots[i]" required /></label>
        <Button v-if="draft.roots.length > 1" type="button" variant="ghost" @click="draft.roots.splice(i, 1)">{{ t('localLibrary.remove') }}</Button>
      </div>
      <Button type="button" variant="outline" size="sm" :disabled="draft.roots.length >= 64" @click="draft.roots.push('')">{{ t('localLibrary.addRoot') }}</Button>
      <fieldset class="flex flex-wrap gap-4">
        <legend class="mb-2 font-semibold">{{ t('localLibrary.policy') }}</legend>
        <label v-for="profile in ['filename', 'title-year']" :key="profile" class="flex items-center gap-2">
          <input v-model="draft.profile" type="radio" name="local-profile" :value="profile" />{{ t(`localLibrary.${profile}`) }}
        </label>
      </fieldset>
      <div class="space-y-1.5">
        <label class="flex items-center gap-2"><Switch v-model="draft.readNfo" />{{ t('localLibrary.readNfo') }}</label>
        <p class="text-xs text-muted-foreground">{{ t('localLibrary.nfoHint') }}</p>
      </div>
      <label class="flex items-center gap-2"><Switch v-model="draft.readSidecars" />{{ t('localLibrary.readSidecars') }}</label>
      <div class="space-y-1.5">
        <label class="flex items-center gap-2"><Switch v-model="draft.allowWikidata" />{{ t('localLibrary.allowWikidata') }}</label>
        <p class="text-xs text-muted-foreground">{{ t('localLibrary.onlineHint') }}</p>
      </div>
      <label class="flex items-center gap-2"><Switch v-model="draft.autoScan" />{{ t('localLibrary.watch') }}</label>
      <div class="flex justify-end gap-2">
        <Button type="button" variant="ghost" :disabled="busy" @click="editing = null; error = ''">{{ t('localLibrary.cancel') }}</Button>
        <Button type="submit" data-settings-comfortable-control class="h-8 rounded-2xl max-sm:min-h-11" :disabled="busy || !draft.name.trim() || draft.roots.some(p => !p.trim())">{{ t('localLibrary.save') }}</Button>
      </div>
    </form>
    <div v-for="lib in visibleLibraries" :key="lib.id" class="flex min-w-0 flex-wrap items-center gap-2 border-t border-border/50 pt-3">
      <div class="min-w-0 flex-1 basis-44">
        <p class="truncate font-medium" :title="lib.name">{{ lib.name }}</p>
        <p v-for="path in lib.roots" :key="path" class="truncate text-sm text-muted-foreground" :title="path">{{ path }}</p>
        <p class="text-xs text-muted-foreground">{{ t(`localLibrary.${lib.profile}`) }}<span v-if="lib.readNfo"> · NFO</span><span v-if="lib.allowWikidata"> · Wikidata</span> · {{ t('localLibrary.count', { n: lib.total }) }}</p>
      </div>
      <div class="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:justify-end">
        <Button variant="ghost" size="sm" data-settings-comfortable-control :class="sourceActionClass" :disabled="busy || editing !== null" @click="edit(lib)">{{ t('localLibrary.edit') }}</Button>
        <Button v-if="lib.total" variant="ghost" size="sm" data-settings-comfortable-control :class="sourceActionClass" :disabled="busy || editing !== null" @click="moving = lib">{{ t('localLibrary.relocate') }}</Button>
        <Button v-if="!lib.total" variant="ghost" size="sm" data-settings-comfortable-control :class="sourceActionClass" :disabled="busy || editing !== null" @click="refresh(() => service.remove(lib.id))">{{ t('localLibrary.deleteEmpty') }}</Button>
        <Button variant="outline" size="sm" data-settings-comfortable-control :class="sourceActionClass" :disabled="busy || editing !== null" @click="scan(lib.id)">{{ t(scanning === lib.id ? 'localLibrary.scanning' : 'localLibrary.scan') }}</Button>
        <Button size="sm" data-settings-comfortable-control :class="sourceActionClass" :disabled="busy || editing !== null" @click="current = lib">{{ t('localLibrary.open') }}</Button>
      </div>
    </div>
    <LocalRootRelocate v-if="moving" :library="moving" @close="moving = null" @moved="moving = null; localLibraryRevision++; refresh()" />
    <Dialog v-if="current" :open="true" @update:open="open => { if (!open) current = null }">
      <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle class="break-words pr-6">{{ current.name }}</DialogTitle>
          <DialogDescription>{{ t('localLibrary.private') }}</DialogDescription>
        </DialogHeader>
        <LocalLibraryBrowser :library-id="current.id" :libraries="libraries" @relinked="refresh()" />
      </DialogContent>
    </Dialog>
  </section>
</template>
