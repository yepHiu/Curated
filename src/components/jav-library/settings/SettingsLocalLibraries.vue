<script setup lang="ts">
import { nextTick, onMounted, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { MoreVertical } from "lucide-vue-next"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { mediaTypeLabels, defaultScanPolicy } from "@/lib/media-directories"
import SettingsDirectoryRow from "./SettingsDirectoryRow.vue"
import SettingsLocalScanPolicy from "./SettingsLocalScanPolicy.vue"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { HttpClientError } from "@/api/http-client"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "@/components/ui/dialog"
import { localLibraryRevision, useLocalLibraryService, type LocalLibrary, type LocalLibraryInput, type LocalSourceCategory } from "@/services/local-library-service"
import LocalRootRelocate from "./LocalRootRelocate.vue"
import LocalLibraryBrowser from "./LocalLibraryBrowser.vue"

const types: LocalSourceCategory[] = ["video", "anime", "series"]
const { t } = useI18n()
const service = useLocalLibraryService()
const libraries = ref<LocalLibrary[]>([])
const form = ref<HTMLFormElement | null>(null)
const editing = ref<string | null>(null)
const moving = ref<LocalLibrary | null>(null)
const current = ref<LocalLibrary | null>(null)
const draft = ref<LocalLibraryInput>({ name: "", category: "video", roots: [], ...defaultScanPolicy() })
const rootTypes = ref<LocalSourceCategory[]>([])
const busy = ref(false)
const partial = ref(false)
const scanning = ref("")
const error = ref("")
let disposed = false
let loadGeneration = 0
onBeforeUnmount(() => { disposed = true })

function edit(lib: LocalLibrary) {
  editing.value = lib.id
  const { name, roots, category = "video", profile, autoScan, readNfo, readSidecars, allowWikidata } = lib
  draft.value = { name, roots: [...roots], category, profile, autoScan, readNfo, readSidecars, allowWikidata }
  rootTypes.value = roots.map(path => lib.rootCategories?.[path] ?? category)
  error.value = ""
  void nextTick(() => form.value?.scrollIntoView({ block: "nearest" }))
}
watch(localLibraryRevision, () => {
  if (!busy.value) void loadRows()
})
async function loadRows() {
  const request = ++loadGeneration
  try {
    const { items } = await service.list()
    if (request === loadGeneration) libraries.value = items
  } catch {
    if (request === loadGeneration) error.value = "failed"
  }
}
async function refresh(action?: () => Promise<unknown>) {
  partial.value = false
  busy.value = true
  error.value = ""
  try {
    await action?.()
    if (action) localLibraryRevision.value++
    editing.value = null
    await loadRows()
  } catch (e) {
    error.value = e instanceof HttpClientError && e.status === 409 ? "conflict" : "failed"
  } finally {
    busy.value = false
  }
}
function save() {
  const id = editing.value
  if (id === null || busy.value) return
  const roots = draft.value.roots.map(p => p.trim())
  const rootCategories = Object.fromEntries(roots.map((path, i) => [path, rootTypes.value[i]!]))
  const category = roots.length === 1 ? rootTypes.value[0]! : draft.value.category
  void refresh(() => service.save(id, { ...draft.value, category, name: draft.value.name.trim(), roots, rootCategories }))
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
  <div data-local-libraries :aria-busy="busy" class="flex min-w-0 flex-col gap-3 text-sm empty:hidden">
    <p v-if="error" role="alert" class="text-destructive">{{ t(`localLibrary.${error}`) }}</p>
    <p v-if="partial" role="status" class="text-muted-foreground">{{ t('localLibrary.partial') }}</p>
    <form v-if="editing !== null" ref="form" class="min-w-0 space-y-3 rounded-2xl border border-border/50 p-4" @submit.prevent="save">
      <label class="grid gap-1.5">{{ t('localLibrary.name') }}<Input v-model="draft.name" required maxlength="80" /></label>
      <p v-if="draft.roots.length > 1" class="text-xs text-muted-foreground">{{ t('settings.sharedPolicy') }}</p>
      <div v-for="(_, i) in draft.roots" :key="i" class="flex flex-wrap items-end gap-2">
        <label class="grid min-w-0 flex-1 basis-48 gap-1.5">{{ t('localLibrary.path') }} {{ i+1 }}<Input v-model="draft.roots[i]" required /></label>
        <label class="grid gap-1.5">{{ t('settings.mediaType') }}
          <select v-model="rootTypes[i]" class="h-8 rounded-2xl border border-border bg-background px-3 max-sm:min-h-11">
            <option v-for="type in types" :key="type" :value="type">{{ t(mediaTypeLabels[type]) }}</option>
          </select>
        </label>
        <Button v-if="draft.roots.length > 1" type="button" variant="ghost" @click="draft.roots.splice(i, 1); rootTypes.splice(i, 1)">{{ t('localLibrary.remove') }}</Button>
      </div>
      <Button type="button" variant="outline" size="sm" :disabled="draft.roots.length >= 64" @click="draft.roots.push(''); rootTypes.push(draft.category)">{{ t('localLibrary.addRoot') }}</Button>
      <SettingsLocalScanPolicy v-model="draft" />
      <div class="flex justify-end gap-2">
        <Button type="button" variant="ghost" :disabled="busy" @click="editing = null; error = ''">{{ t('localLibrary.cancel') }}</Button>
        <Button type="submit" data-settings-comfortable-control class="h-8 rounded-2xl max-sm:min-h-11" :disabled="busy || !draft.name.trim() || draft.roots.some(p => !p.trim())">{{ t('localLibrary.save') }}</Button>
      </div>
    </form>
    <template v-for="lib in libraries" :key="lib.id">
      <SettingsDirectoryRow v-for="path in lib.roots" :key="path" :title="lib.name" :path="path"
        :kind="lib.rootCategories?.[path] ?? lib.category ?? 'video'" :data-library-path="lib.id"
        class="rounded-2xl border border-border/50 bg-muted/5 px-4 py-3">
        <template #status>
          <span class="text-xs text-muted-foreground">{{ lib.roots.length > 1 ? t('settings.sharedSource') : t('settings.indexedFiles', { n: lib.total }) }}</span>
        </template>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon" data-settings-comfortable-control class="shrink-0 text-muted-foreground max-sm:min-h-11 max-sm:min-w-11"
              :aria-label="t('settings.moreActions')" :disabled="busy || editing !== null"><MoreVertical /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="max-sm:[&_[role=menuitem]]:min-h-11">
            <p v-if="lib.roots.length > 1" class="max-w-48 px-2 py-1.5 text-xs text-muted-foreground">{{ t('settings.sharedPolicy') }}</p>
            <DropdownMenuItem @select="edit(lib)">{{ t('localLibrary.edit') }}</DropdownMenuItem>
            <DropdownMenuItem @select="scan(lib.id)">{{ t('localLibrary.scan') }}</DropdownMenuItem>
            <DropdownMenuItem @select="current = lib">{{ t('localLibrary.open') }}</DropdownMenuItem>
            <DropdownMenuItem v-if="lib.total" @select="moving = lib">{{ t('localLibrary.relocate') }}</DropdownMenuItem>
            <DropdownMenuItem v-else variant="destructive" @select="refresh(() => service.remove(lib.id))">{{ t('localLibrary.deleteEmpty') }}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SettingsDirectoryRow>
    </template>
    <p v-if="scanning" role="status" class="text-muted-foreground">{{ t('localLibrary.scanning') }}</p>
    <LocalRootRelocate v-if="moving" :library="moving" @close="moving = null" @moved="moving = null; localLibraryRevision++" />
    <Dialog v-if="current" :open="true" @update:open="open => { if (!open) current = null }">
      <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle class="break-words pr-6">{{ current.name }}</DialogTitle>
          <DialogDescription>{{ t('localLibrary.private') }}</DialogDescription>
        </DialogHeader>
        <LocalLibraryBrowser :library-id="current.id" :libraries="libraries" @relinked="refresh()" />
      </DialogContent>
    </Dialog>
  </div>
</template>
