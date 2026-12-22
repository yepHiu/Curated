<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { useRouter } from "vue-router"
import { Check, ChevronsUpDown, LibraryBig, Pencil, Plus, Settings2, Trash2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { useLibraryViews } from "@/composables/use-library-views"
import { activeLibraryView, libraryViews, type LibraryView } from "@/services/library-views"

defineProps<{ compact: boolean, portal?: string }>()
const { t } = useI18n()
const router = useRouter()
const { catalog, enabled, failed, loading, refresh, select } = useLibraryViews()
const mode = ref<"manage" | "create" | "edit" | "remove" | null>(null)
const target = ref("")
const name = ref("")
const sources = ref<string[]>([])
const busy = ref(false)
const error = ref(false)
const label = computed(() => activeLibraryView.value?.name ?? "All library")
const groups = computed(() => ["movie", "local", "comic", "photo"].map(kind => ({
  kind, paths: catalog.value.paths.filter(p => p.key.startsWith(kind + ":")),
})).filter(group => group.paths.length))
const duplicate = computed(() => {
  const proposed = name.value.trim().toLowerCase()
  return proposed === "all library" || catalog.value.items.some(v => v.id !== target.value && v.name.toLowerCase() === proposed)
})
function open(next: typeof mode.value, view?: LibraryView) {
  if (busy.value) return
  error.value = false
  mode.value = next
  target.value = view?.id ?? ""
  name.value = view?.name ?? ""
  sources.value = [...(view?.sources ?? [])]
}
async function submit() {
  if (busy.value || !mode.value) return
  busy.value = true
  error.value = false
  try {
    const remove = mode.value === "remove"
    if (remove) {
      await libraryViews.remove(target.value)
    } else {
      const saved = await libraryViews.save(target.value, { name: name.value.trim(), sources: sources.value })
      target.value = saved.id
    }
    const selected = activeLibraryView.value?.id === target.value
    mode.value = null
    if (remove && selected) await select("")
    if (await refresh() && !remove) await select(target.value)
  } catch {
    error.value = true
  } finally {
    busy.value = false
  }
}
function addPaths() {
  open(null)
  void router.push({ name: "settings", query: { section: "library" } })
}
</script>

<template>
  <template v-if="enabled">
    <DropdownMenu @update:open="value => { if (value) refresh() }">
      <DropdownMenuTrigger as-child>
        <Button data-library-switcher variant="outline" class="mb-2 min-h-10 w-full min-w-0 rounded-xl max-sm:min-h-11"
          :class="compact ? 'px-0' : 'justify-start px-3'" :title="label" :aria-label="t('libraryView.switch', { name: label })">
          <LibraryBig class="shrink-0 text-primary" />
          <span v-if="!compact" class="flex-1 truncate text-left">{{ label }}</span>
          <ChevronsUpDown v-if="!compact" class="shrink-0 text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent :portal-to="portal" align="start" class="w-60 max-w-[90vw] [&_[role=menuitem]]:min-h-10 max-sm:[&_[role=menuitem]]:min-h-11">
        <DropdownMenuItem @select="select('')"><Check :class="{ invisible: activeLibraryView }" />All library</DropdownMenuItem>
        <DropdownMenuItem v-for="item in catalog.items" :key="item.id" @select="select(item.id)">
          <Check :class="{ invisible: activeLibraryView?.id !== item.id }" /><span class="truncate" :title="item.name">{{ item.name }}</span>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem v-if="failed" @select.prevent="refresh()">{{ t('libraryView.retry') }}</DropdownMenuItem>
        <template v-else>
          <DropdownMenuItem :disabled="loading" @select="open('create')"><Plus />{{ t('libraryView.create') }}</DropdownMenuItem>
          <DropdownMenuItem :disabled="loading" @select="open('manage')"><Settings2 />{{ t('libraryView.manage') }}</DropdownMenuItem>
        </template>
      </DropdownMenuContent>
    </DropdownMenu>
    <Dialog :open="mode !== null" @update:open="value => { if (!value) open(null) }">
      <DialogContent :portal-to="portal" class="max-h-[90dvh] grid-rows-[auto_minmax(0,1fr)] overflow-hidden max-sm:p-4" data-library-editor>
        <DialogHeader>
          <DialogTitle>{{ mode && t('libraryView.' + mode) }}</DialogTitle>
          <DialogDescription class="break-all">{{ mode === 'remove' ? t('libraryView.confirm', { name }) : t('libraryView.hint') }}</DialogDescription>
        </DialogHeader>
        <div v-if="mode === 'manage'" class="min-h-0 min-w-0 space-y-2 overflow-y-auto">
          <div class="rounded-xl bg-muted/60 p-3 text-sm">All library · {{ t('libraryView.all') }}</div>
          <div v-for="item in catalog.items" :key="item.id" class="flex min-w-0 items-center gap-1 border-b py-2 pl-3">
            <div class="min-w-0 flex-1"><p class="truncate font-medium">{{ item.name }}</p><p class="text-xs text-muted-foreground">{{ t('libraryView.count', { n: item.sources.length }) }}</p></div>
            <Button size="icon" variant="ghost" class="size-11" :aria-label="t('libraryView.edit') + ' ' + item.name" @click="open('edit', item)"><Pencil /></Button>
            <Button size="icon" variant="ghost" class="size-11 text-destructive" :aria-label="t('libraryView.remove') + ' ' + item.name" @click="open('remove', item)"><Trash2 /></Button>
          </div>
          <Button variant="outline" class="w-full" @click="open('create')"><Plus />{{ t('libraryView.create') }}</Button>
        </div>
        <form v-else class="flex min-h-0 min-w-0 flex-col gap-3 overflow-y-auto text-sm" @submit.prevent="submit">
          <template v-if="mode !== 'remove'">
            <label class="grid gap-2 font-medium">{{ t('libraryView.name') }}<Input v-model="name" required maxlength="80" :disabled="busy" /></label>
            <p v-if="duplicate" role="alert" class="text-destructive">{{ t('libraryView.duplicate') }}</p>
            <div v-if="!groups.length" class="space-y-2">
              <p>{{ t('libraryView.empty') }}</p>
              <Button type="button" variant="outline" @click="addPaths">{{ t('libraryView.settings') }}</Button>
            </div>
            <div v-else class="min-h-24 space-y-4 overflow-y-auto overscroll-contain pr-1">
              <fieldset v-for="group in groups" :key="group.kind" class="min-w-0 space-y-1" :disabled="busy">
                <legend class="mb-1 font-medium">{{ t('libraryView.' + group.kind) }}</legend>
                <label v-for="p in group.paths" :key="p.key" class="flex min-h-11 cursor-pointer items-center gap-3 rounded-xl border border-border/60 p-3 hover:bg-accent/50 has-checked:border-primary/50 has-checked:bg-primary/5">
                  <input v-model="sources" class="size-4 shrink-0 accent-primary" type="checkbox" :value="p.key" />
                  <span class="min-w-0 break-all"><span v-if="p.title" class="block">{{ p.title }}</span><span :class="p.title && 'text-xs text-muted-foreground'">{{ p.path }}</span></span>
                </label>
              </fieldset>
            </div>
            <p class="text-muted-foreground" aria-live="polite">{{ t('libraryView.count', { n: sources.length }) }}</p>
          </template>
          <p v-if="error" role="alert" class="text-destructive">{{ t('libraryView.failed') }}</p>
          <DialogFooter class="max-sm:[&_button]:min-h-11">
            <Button type="button" variant="outline" :disabled="busy" @click="open(mode === 'create' ? null : 'manage')">{{ t('libraryView.cancel') }}</Button>
            <Button v-if="mode === 'remove'" type="submit" variant="destructive" :disabled="busy">{{ t('libraryView.remove') }}</Button>
            <Button v-else type="submit" :disabled="busy || duplicate || !name.trim() || !sources.length">{{ t('libraryView.save') }}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </template>
</template>
