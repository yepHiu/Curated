<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { ArrowLeft, Ban, BookOpen, Camera, ChevronRight, Clapperboard, Clock3, Copy, Heart, Images, Send, UserRound } from "lucide-vue-next"
import { useIntervalFn, useEventListener } from "@vueuse/core"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog"
import { pushAppToast } from "@/composables/use-app-toast"
import { creatingSelection, selectionRequest } from "@/composables/use-agent-selection"
import { copyTextToClipboard } from "@/lib/clipboard"
import { HttpClientError } from "@/api/http-client"
import { draftFor, kinds, readRecent, saveRecent, selectionService, type LocalReference, type SelectionPage, type SelectionKind, type SelectionDraft } from "@/services/agent-selections"

const icons = { movie: Clapperboard, frame: Camera, actor: UserRound, comic: BookOpen, photo: Images, wishlist: Heart }
const { t, locale } = useI18n()
const mode = ref<"recent" | "detail" | "confirm" | "revoke" | "manual" | "retry" | "closed">("closed")
const current = shallowRef<LocalReference>()
const recent = shallowRef<LocalReference[]>([])
const detail = shallowRef<SelectionPage>()
const pending = shallowRef<SelectionDraft>()
const hidden = ref(0)
const filter = ref<SelectionKind | "all">("all")
const filtered = computed(() => recent.value.filter(r => filter.value === "all" || filter.value === r.kind))
const problem = ref("")
const scope = ref("")
const loading = ref(false)
let revision = 0
const title = computed(() => t(`references.${mode.value}`))
const label = (r: LocalReference) => t(`references.count.${r.kind}`, { n: r.count })
const reference = (r: LocalReference) => t("references.text", { group: t(`references.kind.${r.kind}`), code: r.code, count: label(r) })
const time = (v: string) => new Date(v).toLocaleString(locale.value, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })
function close() {
  revision++
  mode.value = "closed"
  problem.value = ""
  current.value = detail.value = pending.value = undefined
  loading.value = false
}
function reason(err: unknown) {
  if (err instanceof HttpClientError) {
    if (err.status === 403) return t("references.disabled")
    if (err.status === 404) return t("references.expired")
    if (err.status === 400) return t("references.invalid")
    if (err.status === 429) return t("references.rate")
  }
  return t("references.failed")
}
async function refreshScope() {
  const rev = revision
  if (import.meta.env.VITE_USE_WEB_API !== "true") throw new Error(t("references.mock"))
  const cap = await selectionService.capabilities().catch(() => { throw new Error(t("references.unsupported")) })
  if (rev !== revision) throw new Error(t("references.failed"))
  if (scope.value !== cap.scope) recent.value = []
  scope.value = cap.scope
  if (!cap.enabled) throw new Error(t("references.disabled"))
  recent.value = readRecent(cap.scope).filter(r => cap.kinds.includes(r.kind))
  return cap
}
async function showRecent() {
  close()
  const rev = revision
  filter.value = "all"
  recent.value = []
  mode.value = "recent"
  loading.value = true
  try { await refreshScope() }
  catch (e) { if (rev === revision) problem.value = (e as Error).message }
  finally { if (rev === revision) loading.value = false }
}
async function showDetail(r: LocalReference, expectedScope: string) {
  if (creatingSelection.value) return
  const rev = ++revision
  mode.value = "detail"
  current.value = r
  detail.value = undefined
  problem.value = ""
  loading.value = true
  try {
    const cap = await selectionService.capabilities()
    if (rev !== revision) return
    if (!cap.enabled || cap.scope !== expectedScope || !cap.kinds.includes(r.kind)) {
      current.value = undefined
      problem.value = t("references.disabled")
      return
    }
    scope.value = expectedScope
    const page = await selectionService.resolve(r)
    if (rev === revision) detail.value = page
  } catch (e) { if (rev === revision) problem.value = reason(e) }
  finally { if (rev === revision) loading.value = false }
}
async function copy(r: LocalReference) {
  const origin = scope.value
  if (Date.parse(r.expiresAt) <= Date.now()) {
    pushAppToast(t("references.expired"), { variant: "warning" })
    return
  }
  try {
    await copyTextToClipboard(reference(r))
    close()
    pushAppToast(t("references.copied", { count: label(r), resource: t(`references.tabs.${r.kind}`), time: time(r.expiresAt) }), {
      variant: "success", action: { label: t("references.view"), onClick: () => void showDetail(r, origin) },
    })
  } catch {
    current.value = r
    mode.value = "manual"
  }
}
async function create() {
  const draft = pending.value
  if (!draft || creatingSelection.value) return
  creatingSelection.value = true
  mode.value = "closed"
  try {
    const r = await selectionService.create(draft)
    problem.value = ""
    const saved = saveRecent(scope.value, [r, ...readRecent(scope.value).filter(x => x.code !== r.code)])
    if (!saved) pushAppToast(t("references.storage"), { variant: "warning" })
    await copy(r)
  } catch (e) {
    problem.value = reason(e)
    if (!(e instanceof HttpClientError) || e.retryable) mode.value = "retry"
    else pushAppToast(problem.value, { variant: "destructive" })
  } finally { creatingSelection.value = false }
}
async function revoke(r: LocalReference) {
  const rev = revision, origin = scope.value
  loading.value = true
  try {
    await selectionService.revoke(r)
    saveRecent(origin, readRecent(origin).filter(x => x.code !== r.code))
    if (rev !== revision) return
    pushAppToast(t("references.revoked"), { variant: "success" })
    await showRecent()
  } catch (e) { if (rev === revision) problem.value = reason(e) }
  finally { if (rev === revision) loading.value = false }
}
watch(selectionRequest, async request => {
  if (!request) return
  selectionRequest.value = undefined
  if ("recent" in request) return showRecent()
  close()
  const max = request.kind === "frame" ? 20 : 100
  if (request.ids.length > max) return pushAppToast(t("references.max", { max }), { variant: "warning" })
  creatingSelection.value = true
  try {
    const cap = await refreshScope()
    if (!cap.kinds.includes(request.kind)) throw new Error(t("references.disabled"))
    pending.value = draftFor(request.kind, request.ids)
    hidden.value = request.hidden
  } catch (e) {
    pushAppToast((e as Error).message, { variant: "warning" })
    return
  } finally { creatingSelection.value = false }
  if (hidden.value) mode.value = "confirm"
  else await create()
})
function checkOpen() {
  if (mode.value === "closed" || loading.value) return
  recent.value = recent.value.filter(r => Date.parse(r.expiresAt) > Date.now())
  if (current.value && Date.parse(current.value.expiresAt) <= Date.now()) {
    detail.value = undefined
    mode.value = "detail"
    problem.value = t("references.expired")
  }
}
useIntervalFn(checkOpen, 1000)
useEventListener(window, "focus", () => {
  if (mode.value === "detail" && current.value) void showDetail(current.value, scope.value)
  if (mode.value === "recent") void showRecent()
})
</script>

<template>
  <Dialog :open="mode !== 'closed'" @update:open="!$event && close()">
    <DialogContent data-agent-reference class="[&_button]:max-lg:min-h-11 flex max-h-[86dvh] flex-col gap-0 overflow-hidden rounded-3xl p-0" :class="mode === 'detail' || mode === 'recent' ? 'sm:max-w-2xl' : 'sm:max-w-md'">
      <header class="flex items-center gap-3 px-5 pt-5 pb-4 pr-12">
        <Button v-if="mode === 'detail'" variant="ghost" size="icon" class="rounded-full" :aria-label="t('references.recent')" @click="showRecent"><ArrowLeft /></Button>
        <div v-else class="grid size-10 shrink-0 place-items-center rounded-2xl bg-primary/10 text-primary"><Send class="size-5" /></div>
        <div class="min-w-0">
          <DialogTitle class="flex flex-wrap items-center gap-2">{{ mode === 'detail' && current ? t('references.kind.' + current.kind) : title }}
            <span v-if="mode === 'detail' && current" class="rounded-lg bg-muted px-2 py-1 font-mono text-xs tracking-wide">{{ current.code }}</span>
          </DialogTitle>
          <DialogDescription class="mt-1 text-xs">
            <template v-if="current && mode === 'detail'">{{ label(current) }} · {{ t('references.until', { time: time(current.expiresAt) }) }}</template>
            <template v-else-if="mode === 'confirm'">{{ t('references.hidden', { total: pending?.ids.length, hidden }) }}</template>
            <template v-else-if="mode !== 'retry' && mode !== 'detail' && mode !== 'closed'">{{ t('references.hint.' + mode) }}</template>
            <template v-else>{{ problem }}</template>
          </DialogDescription>
        </div>
      </header>
      <div v-if="mode === 'manual' && current" class="mx-5 rounded-xl bg-muted p-3 font-mono text-sm select-all">{{ reference(current) }}</div>
      <p v-if="problem && mode !== 'retry'" role="alert" class="px-5 pb-4 text-sm text-destructive">{{ problem }}</p>
      <p v-else-if="loading" role="status" class="p-5 text-sm text-muted-foreground">{{ t('common.loading') }}</p>
      <template v-else-if="mode === 'recent'">
        <div class="flex flex-wrap gap-1 px-5 pb-3">
          <Button v-for="k in (['all', ...kinds] as const)" :key="k" size="sm" :variant="filter === k ? 'secondary' : 'ghost'" class="rounded-full px-3 text-xs" :aria-pressed="filter === k" @click="filter = k">{{ t('references.tabs.' + k) }}</Button>
        </div>
        <div class="overflow-y-auto border-t px-3 py-2">
          <p v-if="!filtered.length" class="px-3 py-10 text-center text-sm text-muted-foreground">{{ t('references.empty') }}</p>
          <button v-for="r in filtered" :key="r.code" class="flex w-full items-center gap-3 rounded-2xl p-3 text-left hover:bg-muted" @click="showDetail(r, scope)">
            <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-muted"><component :is="icons[r.kind]" class="size-5" /></span>
            <span class="min-w-0 flex-1"><span class="flex flex-wrap items-center gap-2 text-sm font-medium">{{ t('references.kind.' + r.kind) }} · {{ label(r) }} <span class="font-mono text-xs text-muted-foreground">{{ r.code }}</span></span>
              <span class="mt-1 flex items-center gap-1 text-xs text-muted-foreground"><Clock3 class="size-3" />{{ t('references.until', { time: time(r.expiresAt) }) }}</span></span><ChevronRight class="size-4 text-muted-foreground" />
          </button>
        </div>
      </template>
      <div v-else-if="mode === 'detail' && detail" class="grid grid-cols-2 gap-3 overflow-y-auto border-y bg-muted/30 p-4 sm:grid-cols-3">
        <div v-for="item in detail.items" :key="item.index" data-reference-item class="overflow-hidden rounded-2xl border bg-card shadow-sm">
          <div class="relative grid aspect-[8/5] place-items-center overflow-hidden bg-muted">
            <component :is="icons[detail.kind]" class="size-7 text-muted-foreground/60" />
            <img v-if="item.thumbnail" loading="lazy" :src="item.thumbnail" alt="" class="absolute inset-0 size-full bg-muted object-contain" @error="($event.target as HTMLImageElement).hidden = true">
            <span class="glass-panel absolute top-2 left-2 rounded-lg px-2 py-1 text-xs font-semibold tabular-nums">{{ String(item.index).padStart(2, '0') }}</span>
          </div>
          <div class="p-3 text-sm"><p class="truncate font-semibold" :title="item.label">{{ item.status === 'available' ? item.label : t('references.' + item.status) }}</p>
            <p v-if="item.caption" class="mt-0.5 truncate text-xs text-muted-foreground">{{ detail.kind === 'wishlist' ? t('wishlist.filters.' + item.caption) : item.caption }}</p></div>
        </div>
      </div>
      <footer v-if="mode !== 'recent'" class="flex flex-wrap items-center justify-end gap-2 p-4">
        <Button v-if="mode === 'detail' && current && detail" variant="ghost" class="mr-auto rounded-full text-destructive" :disabled="loading" @click="mode = 'revoke'"><Ban />{{ t('references.revoke') }}</Button>
        <Button v-if="mode === 'confirm' || mode === 'retry' || mode === 'revoke'" variant="ghost" class="rounded-full" @click="close">{{ t('common.cancel') }}</Button>
        <Button v-if="mode === 'confirm' || mode === 'retry'" class="rounded-full" @click="create">{{ mode === 'retry' ? t('references.retryAction') : t('references.include', { n: pending?.ids.length }) }}</Button>
        <Button v-if="mode === 'revoke' && current" variant="destructive" class="rounded-full" :disabled="loading" @click="revoke(current)">{{ t('references.revoke') }}</Button>
        <Button v-if="current && (mode === 'manual' || (mode === 'detail' && detail))" class="rounded-full" @click="copy(current)"><Copy />{{ t('references.again') }}</Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>
