<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Link2, Tags, X } from "lucide-vue-next"
import type { CurationAction, CurationHistory, CurationSubject, CurationValue } from "@/api/actor-curation"
import type { ActorListItemDTO } from "@/api/types"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{ subject: CurationSubject }>()
const emit = defineEmits<{ saved: [value: CurationValue] }>()
const { t } = useI18n()
const service = useLibraryService()
const open = ref(false)
const busy = ref(false)
const error = ref("")
const log = ref<CurationHistory>()
const more = ref(false)
const input = ref("")
const tags = ref<string[]>([])
const options = ref<string[]>([])
const actors = ref<ActorListItemDTO[]>([])
const searching = ref(false)
const isLink = computed(() => "model" in props.subject)
const title = computed(() => t(isLink.value ? "actors.curation.link" : "actors.curation.tags"))
const label = computed(() => "model" in props.subject ? props.subject.model : props.subject.name)
const pending = ref<{ action: CurationAction; value: CurationValue }>()
const sides = ["before", "after"] as const
const suggestions = computed(() => options.value.filter(tag => !tags.value.includes(tag) &&
  tag.toLowerCase().includes(input.value.trim().toLowerCase())).slice(0, 10))
const dirty = computed(() => JSON.stringify(tags.value) !== JSON.stringify(log.value?.current.tags ?? []))

function describe(value: CurationValue) {
  return isLink.value ? value.actorName || t("actors.curation.unlinked") : value.tags?.join(" · ") || t("actors.curation.noTags")
}
function isCurrent(value: CurationValue) {
  const current = log.value?.current
  if (isLink.value) return value.actorId === current?.actorId
  return JSON.stringify([...(value.tags ?? [])].sort()) === JSON.stringify([...(current?.tags ?? [])].sort())
}
function add(tag: string) {
  tag = tag.trim()
  if (tag && !tags.value.includes(tag)) tags.value.push(tag)
  input.value = ""
}
async function load(cursor?: number) {
  busy.value = true
  error.value = ""
  try {
    const result = await service.curationHistory(props.subject, cursor)
    more.value = result.changes.length === 50
    if (cursor && log.value) {
      if (result.head !== log.value.head) throw new Error("Stale history")
      log.value.changes.push(...result.changes)
    } else {
      log.value = result
      tags.value = [...(result.current.tags ?? [])]
      if (!isLink.value) options.value = (await service.actorTagOptions()).map(o => o.name)
    }
  } catch {
    error.value = t("actors.curation.error")
  } finally {
    busy.value = false
  }
}
watch(open, visible => {
  if (!visible) return
  log.value = undefined
  input.value = ""
  pending.value = undefined
  void load()
})
watch([input, open], ([q, visible], _, cleanup) => {
  actors.value = []
  searching.value = false
  if (!visible || !isLink.value || !q.trim()) return
  searching.value = true
  let stale = false
  const timer = setTimeout(async () => {
    try {
      const page = await service.listActors({ q: q.trim(), limit: 30 })
      if (!stale) actors.value = page.actors
    } catch {
      if (!stale) error.value = t("actors.loadError")
    } finally {
      if (!stale) searching.value = false
    }
  }, 200)
  cleanup(() => { stale = true; clearTimeout(timer) })
})
async function save() {
  if (!log.value || busy.value) return
  if (!pending.value && input.value.trim()) add(input.value)
  const edit = pending.value ?? { action: { tags: tags.value }, value: { tags: tags.value } }
  busy.value = true
  try {
    await service.editCuration({ ...props.subject, head: log.value.head, ...edit.action })
    emit("saved", edit.value)
    open.value = false
  } catch {
    error.value = t("actors.curation.error")
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="!busy && (open = $event)">
    <DialogTrigger as-child>
      <Button type="button" variant="ghost" :size="isLink ? 'icon' : 'sm'" class="rounded-full text-muted-foreground" :title="title" :aria-label="title + ' · ' + label" data-actor-curation>
        <Link2 v-if="isLink" class="size-4" />
        <template v-else><Tags class="size-4" />{{ title }}</template>
      </Button>
    </DialogTrigger>
    <DialogContent v-if="open" class="flex max-h-[85dvh] flex-col overflow-hidden sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
        <DialogDescription class="break-all">{{ label }}</DialogDescription>
      </DialogHeader>
      <div v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</div>
      <p v-if="busy && !log" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
      <div v-if="log" class="min-h-0 space-y-4 overflow-y-auto px-1 text-sm">
        <div v-if="pending" class="space-y-2 break-all rounded-xl bg-muted/50 p-4">
          <p class="text-muted-foreground">{{ describe(log.current) }}</p>
          <p class="font-medium">→ {{ describe(pending.value) }}</p>
        </div>
        <template v-else>
          <template v-if="isLink">
            <div class="flex items-center justify-between gap-2">
              <span class="break-all">{{ describe(log.current) }}</span>
              <Button v-if="log.current.actorId" variant="outline" size="sm" @click="pending = { action: { actorId: '' }, value: {} }">{{ t('actors.curation.unlink') }}</Button>
            </div>
            <Input v-model="input" :placeholder="t('actors.searchPlaceholder')" :aria-label="t('actors.searchLabel')" />
            <div class="max-h-44 overflow-y-auto">
              <p v-if="!searching && input.trim() && !actors.length" class="text-muted-foreground">{{ t('actors.empty') }}</p>
              <Button v-for="actor in actors" :key="actor.name" variant="ghost" class="w-full justify-start" :disabled="!actor.actorId || actor.actorId === log.current.actorId"
                @click="actor.actorId && (pending = { action: { actorId: actor.actorId }, value: { actorName: actor.name, actorId: actor.actorId } })">
                <span class="truncate">{{ actor.name }}</span><span class="text-muted-foreground">{{ t('actors.movieCount', { n: actor.movieCount }) }}</span>
              </Button>
            </div>
          </template>
          <template v-else>
            <div class="flex flex-wrap gap-1.5">
              <Button v-for="tag in tags" :key="tag" size="sm" variant="secondary" class="max-w-full rounded-full" :aria-label="t('common.remove') + ' ' + tag" @click="tags = tags.filter(v => v !== tag)">
                <span class="truncate">{{ tag }}</span><X class="size-3" />
              </Button>
            </div>
            <form class="flex items-center gap-2" @submit.prevent="add(input)">
              <Input v-model="input" maxlength="64" :placeholder="t('common.addTag')" :aria-label="t('common.addTag')" />
              <Button variant="outline" type="submit" :disabled="!input.trim()">{{ t('common.add') }}</Button>
            </form>
            <div v-if="suggestions.length" class="flex flex-wrap gap-1">
              <Button v-for="tag in suggestions" :key="tag" variant="ghost" size="sm" class="max-w-full text-muted-foreground" @click="add(tag)"><span class="truncate">{{ tag }}</span></Button>
            </div>
          </template>
          <section class="space-y-2 border-t pt-3">
            <h3 class="font-medium">{{ t('actors.curation.history') }}</h3>
            <p v-if="!log.changes.length" class="text-muted-foreground">{{ t('actors.curation.noHistory') }}</p>
            <article v-for="change in log.changes" :key="change.id" class="space-y-1 rounded-xl bg-muted/40 p-3">
              <p class="text-xs text-muted-foreground">{{ t('actors.curation.' + change.source) }} · {{ new Date(change.createdAt).toLocaleString() }}</p>
              <div v-for="side in sides" :key="side" class="flex items-center justify-between gap-2">
                <span class="break-all"><span class="mr-2 text-muted-foreground">{{ t('actors.curation.' + side) }}</span>{{ describe(change[side]) }}</span>
                <Button size="sm" variant="ghost" :disabled="isCurrent(change[side])" @click="pending = { action: { restoreId: change.id, side }, value: change[side] }">{{ t('actors.curation.restore') }}</Button>
              </div>
            </article>
            <Button v-if="more" variant="ghost" :disabled="busy" @click="load(log.changes.at(-1)?.id)">{{ t('actors.loadMore') }}</Button>
          </section>
        </template>
      </div>
      <DialogFooter>
        <Button variant="outline" :disabled="busy" @click="pending ? pending = undefined : open = false">{{ t(pending ? 'common.cancel' : 'common.close') }}</Button>
        <Button v-if="error" @click="pending = undefined; load()">{{ t('common.reload') }}</Button>
        <Button v-else-if="pending || !isLink" :disabled="busy || (!pending && !dirty && !input.trim())" @click="save">{{ t('common.save') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
