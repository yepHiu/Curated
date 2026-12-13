<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Library, Plus } from "lucide-vue-next"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { HttpClientError } from "@/api/http-client"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog"
import { localLibraryRevision, useLocalLibraryService, type LocalLibrary, type LocalLibraryInput } from "@/services/local-library-service"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import LocalRootRelocate from "./LocalRootRelocate.vue"
import LocalLibraryBrowser from "./LocalLibraryBrowser.vue"

const { t } = useI18n()
const service = useLocalLibraryService()
const libraries = ref<LocalLibrary[]>([])
const editing = ref<string | null>(null)
const moving = ref<LocalLibrary | null>(null)
const current = ref<LocalLibrary | null>(null)
const draft = ref<LocalLibraryInput>({ name: "", profile: "filename", roots: [""], autoScan: false, readNfo: false, readSidecars: false, allowWikidata: false })
const busy = ref(false)
const partial = ref(false)
const scanning = ref("")
const error = ref("")
let disposed = false
onBeforeUnmount(() => { disposed = true })

function edit(lib?: LocalLibrary) {
  editing.value = lib?.id ?? ""
  draft.value = { name: lib?.name ?? "", roots: lib ? [...lib.roots] : [""], profile: lib?.profile ?? "filename", autoScan: !!lib?.autoScan, readNfo: !!lib?.readNfo, readSidecars: !!lib?.readSidecars, allowWikidata: !!lib?.allowWikidata }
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
  <Card class="gap-2 rounded-xl border border-border bg-card shadow-sm" data-local-libraries>
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2.5 pb-0">
      <span class="flex size-9 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary">
        <Library class="size-5" aria-hidden="true" />
      </span>
      <CardTitle class="flex flex-wrap items-center gap-2 text-lg tracking-tight">
        {{ t('localLibrary.title') }} <SettingsScopeBadge scope="server" />
      </CardTitle>
      <Button size="sm" variant="outline" :disabled="busy || editing !== null" @click="edit()">
        <Plus aria-hidden="true" />{{ t('localLibrary.add') }}
      </Button>
    </CardHeader>
    <CardContent class="space-y-3 pt-0 text-sm" :aria-busy="busy">
      <p v-if="error" role="alert" class="text-destructive">{{ t(`localLibrary.${error}`) }}</p>
      <p v-if="partial" role="status" class="text-muted-foreground">{{ t('localLibrary.partial') }}</p>
      <form v-if="editing !== null" class="space-y-3 rounded-2xl border border-border/50 p-4" @submit.prevent="save">
        <label class="grid gap-1.5">{{ t('localLibrary.name') }}<Input v-model="draft.name" required maxlength="80" /></label>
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
          <Button type="submit" :disabled="busy || !draft.name.trim() || draft.roots.some(p => !p.trim())">{{ t('localLibrary.save') }}</Button>
        </div>
      </form>
      <p v-else-if="!libraries.length && !busy && !error" class="py-3 text-muted-foreground">{{ t('localLibrary.empty') }}</p>
      <div v-for="lib in libraries" :key="lib.id" class="flex flex-wrap items-center gap-2 rounded-2xl border border-border/50 p-4">
        <div class="min-w-0 flex-1 basis-44">
          <p class="truncate font-semibold">{{ lib.name }}</p>
          <p class="text-xs text-muted-foreground">{{ t(`localLibrary.${lib.profile}`) }}<span v-if="lib.readNfo"> · NFO</span><span v-if="lib.allowWikidata"> · Wikidata</span> · {{ t('localLibrary.count', { n: lib.total }) }}</p>
        </div>
        <Button variant="ghost" size="sm" :disabled="busy || editing !== null" @click="edit(lib)">{{ t('localLibrary.edit') }}</Button>
        <Button v-if="lib.total" variant="ghost" size="sm" :disabled="busy || editing !== null" @click="moving = lib">{{ t('localLibrary.relocate') }}</Button>
        <Button v-if="!lib.total" variant="ghost" size="sm" :disabled="busy || editing !== null" @click="refresh(() => service.remove(lib.id))">{{ t('localLibrary.deleteEmpty') }}</Button>
        <Button variant="outline" size="sm" :disabled="busy || editing !== null" @click="scan(lib.id)">{{ t(scanning === lib.id ? 'localLibrary.scanning' : 'localLibrary.scan') }}</Button>
        <Button size="sm" :disabled="busy || editing !== null" @click="current = lib">{{ t('localLibrary.open') }}</Button>
      </div>
    </CardContent>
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
  </Card>
</template>
