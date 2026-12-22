<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { useRouter } from "vue-router"
import { LibraryBig, Pencil, Plus, Trash2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useLocalLibraries } from "@/composables/use-local-libraries"
import { useLibraryViews } from "@/composables/use-library-views"
import { activeLibraryView, libraryViews, type LibraryView } from "@/services/library-views"
import SettingsLibraryCard from "./SettingsLibraryCard.vue"

const { t } = useI18n()
const router = useRouter()
const { catalog, failed, loading, refresh } = useLibraryViews()
const { libraries } = useLocalLibraries()
onMounted(() => { void refresh() })
const mode = ref<"create" | "edit" | "remove" | null>(null)
const target = ref("")
const name = ref("")
const sources = ref<string[]>([])
const busy = ref(false)
const error = ref(false)
const groups = computed(() => {
  const categories = new Map(libraries.value.map(lib => [lib.id, lib.category]))
  const labels = {
    video: "settings.navLibrary",
    anime: "settings.navAnime",
    series: "settings.navSeries",
    comic: "settings.navComics",
    photo: "settings.navPhotos",
  }
  return Object.entries(labels).map(([kind, label]) => ({
    label,
    paths: catalog.value.paths.filter(path => {
      if (path.owner) return (categories.get(path.owner) ?? "video") === kind
      return path.key.startsWith(kind === "video" ? "movie:" : kind + ":")
    }),
  })).filter(group => group.paths.length)
})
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
      if (activeLibraryView.value?.id === target.value) activeLibraryView.value = null
    } else {
      await libraryViews.save(target.value, { name: name.value.trim(), sources: sources.value })
    }
    mode.value = null
    await refresh()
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
  <SettingsLibraryCard :icon="LibraryBig" :title="t('libraryView.manage')">
    <template #action>
      <Button variant="outline" data-settings-comfortable-control class="h-8 rounded-2xl max-sm:min-h-11" :disabled="failed || loading || busy" @click="open('create')">
        <Plus data-icon="inline-start" />{{ t('libraryView.create') }}
      </Button>
    </template>
    <div class="divide-y divide-border/50 rounded-2xl border border-border/50 bg-muted/5 px-4 text-sm shadow-sm shadow-black/5" :aria-busy="loading">
      <div class="py-3">
        <div class="flex flex-wrap items-center gap-2 font-medium">
          All library <Badge v-if="!activeLibraryView" variant="secondary">{{ t('libraryView.current') }}</Badge>
        </div>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('libraryView.all') }}</p>
      </div>
      <div v-if="failed" class="py-3">
        <Button variant="outline" data-settings-comfortable-control class="max-sm:min-h-11" @click="refresh()">{{ t('libraryView.retry') }}</Button>
      </div>
      <div v-for="item in catalog.items" v-else :key="item.id" class="flex min-w-0 items-center gap-1 py-3">
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2 font-medium">
            <span class="truncate" :title="item.name">{{ item.name }}</span>
            <Badge v-if="activeLibraryView?.id === item.id" variant="secondary">{{ t('libraryView.current') }}</Badge>
          </div>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('libraryView.count', { n: item.sources.length }) }}</p>
        </div>
        <Button
          size="icon" variant="ghost" data-settings-comfortable-control class="max-sm:min-h-11 max-sm:min-w-11"
          :disabled="loading || busy" :title="t('libraryView.edit')" :aria-label="t('libraryView.edit') + ' ' + item.name"
          @click="open('edit', item)"
        ><Pencil /></Button>
        <Button
          size="icon" variant="ghost" data-settings-comfortable-control class="max-sm:min-h-11 max-sm:min-w-11 text-destructive"
          :disabled="loading || busy" :title="t('libraryView.remove')" :aria-label="t('libraryView.remove') + ' ' + item.name"
          @click="open('remove', item)"
        ><Trash2 /></Button>
      </div>
    </div>
  </SettingsLibraryCard>
  <Dialog :open="mode !== null" @update:open="value => { if (!value) open(null) }">
    <DialogContent class="max-h-[90dvh] grid-rows-[auto_minmax(0,1fr)] overflow-hidden max-sm:p-4" data-library-editor>
      <DialogHeader>
        <DialogTitle>{{ mode && t('libraryView.' + mode) }}</DialogTitle>
        <DialogDescription class="break-all">{{ mode === 'remove' ? t('libraryView.confirm', { name }) : t('libraryView.hint') }}</DialogDescription>
      </DialogHeader>
      <form class="flex min-h-0 min-w-0 flex-col gap-3 overflow-y-auto text-sm" @submit.prevent="submit">
        <template v-if="mode !== 'remove'">
          <label class="grid gap-2 font-medium">{{ t('libraryView.name') }}<Input v-model="name" required maxlength="80" :disabled="busy" /></label>
          <p v-if="duplicate" role="alert" class="text-destructive">{{ t('libraryView.duplicate') }}</p>
          <div v-if="!groups.length" class="space-y-2">
            <p>{{ t('libraryView.empty') }}</p>
            <Button type="button" variant="outline" @click="addPaths">{{ t('libraryView.settings') }}</Button>
          </div>
          <div v-else class="min-h-24 space-y-4 overflow-y-auto overscroll-contain pr-1">
            <fieldset v-for="group in groups" :key="group.label" class="min-w-0 space-y-1" :disabled="busy">
              <legend class="mb-1 font-medium">{{ t(group.label) }}</legend>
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
          <Button type="button" variant="outline" :disabled="busy" @click="open(null)">{{ t('libraryView.cancel') }}</Button>
          <Button v-if="mode === 'remove'" type="submit" variant="destructive" :disabled="busy">{{ t('libraryView.remove') }}</Button>
          <Button v-else type="submit" :disabled="busy || duplicate || !name.trim() || !sources.length">{{ t('libraryView.save') }}</Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
