<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { ArrowLeft, FolderOpen, LoaderCircle } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { pickLibraryDirectory } from "@/lib/pick-directory"
import { useLibraryService } from "@/services/library-service"
import type { MigrationAction, PortableResult, PortableSummary, MigrationReport, PortableProgress } from "@/api/portable-library"

const props = defineProps<{ supported: boolean; openImport?: boolean }>()
const { portableLibrary } = useLibraryService()
const { t, locale } = useI18n()
const page = ref<"home" | "export" | "import">("home")
const status = ref<PortableResult>()
const summary = ref<PortableSummary>()
const report = ref<MigrationReport>()
const bindings = ref<Record<string, string>>({})
const deferred = ref<Record<string, boolean>>({})
const later = ref<Record<string, string>>({})
const path = ref("")
const busy = ref<MigrationAction | "status">()
const error = ref("")
const progress = ref<PortableProgress>()
function onProgress(action: MigrationAction, value: PortableProgress) {
  busy.value = action
  progress.value = value
}
const rollbackConfirm = ref(false)
const candidate = ref("")
const canPick = typeof window.javLibrary?.pickDirectory === "function"
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())
const allChosen = computed(() => summary.value?.roots.every(root => deferred.value[root.key] || bindings.value[root.key]?.trim()))
const disconnected = computed(() => status.value?.receipt?.roots.filter(root => status.value?.receipt?.bindings[root.key] === "") ?? [])
const confirmed = computed(() => Object.fromEntries((summary.value?.roots ?? []).map(r => [r.key, deferred.value[r.key] ? "" : bindings.value[r.key]?.trim()])))

function describe(e: unknown) { return e instanceof Error ? e.message : String(e) }
async function refresh() {
  status.value = await portableLibrary.status()
}
watch(() => props.supported, async enabled => {
  if (!enabled) return
  busy.value = "status"
  try {
    await refresh()
    const resumed = await portableLibrary.resume(controller.signal, onProgress)
    if (resumed) {
      await refresh()
      if (resumed.library?.package && !resumed.candidate) {
        page.value = "export"
        path.value = resumed.library.package
        summary.value = resumed.library
      }
    } else if (props.openImport && !status.value?.state?.pending) open("import")
  } catch (e) {
    error.value = describe(e)
  } finally {
    busy.value = undefined
  }
}, { immediate: true })
// A Server restart can briefly interrupt HTTP. The durable state decides when the switch finished.
watch(() => props.supported && status.value?.state?.pending, (pending, _, onCleanup) => {
  if (!pending) return
  let waiting = false
  const timer = window.setInterval(async () => {
    if (waiting || busy.value) return
    waiting = true
    try { await refresh() } catch { /* Retry after Server restart or unlock. */ } finally { waiting = false }
  }, 4000)
  onCleanup(() => window.clearInterval(timer))
})
function open(next: typeof page.value) {
  page.value = next
  summary.value = undefined
  report.value = undefined
  path.value = ""
  candidate.value = ""
  rollbackConfirm.value = false
  error.value = ""
  if (next === "export") void run("inventory")
}
function setPath(value: string) {
  path.value = value
  if (page.value === "import" || summary.value?.package) summary.value = undefined
  invalidate()
}
function invalidate() {
  report.value = undefined
  candidate.value = ""
  error.value = ""
}
async function pick(assign: (p: string) => void) {
  try {
    const result = await pickLibraryDirectory()
    if (result.status === "ok") assign(result.path)
    if (result.status === "hint") error.value = result.message
  } catch (e) { error.value = describe(e) }
}
async function run(action: MigrationAction, chosen?: Record<string, string>) {
  if (busy.value || !props.supported) return
  if (action === "check") invalidate()
  busy.value = action
  progress.value = undefined
  error.value = ""
  try {
    const data = await portableLibrary.run(action, {
      path: path.value.trim(),
      snapshot: summary.value?.id,
      candidate: action === "reconnect" ? status.value?.state?.active : candidate.value,
      bindings: chosen ?? confirmed.value,
      confirm: ["activate", "cancel", "rollback", "reconnect"].includes(action),
    }, controller.signal, onProgress)
    if (data.library) summary.value = data.library
    if (action === "inspect") {
      bindings.value = { ...data.suggestions }
      deferred.value = {}
      invalidate()
    }
    if (action === "check") report.value = data.report
    if (action === "prepare") {
      candidate.value = data.candidate ?? ""
      await refresh()
    }
    if (data.state || action === "reconnect") {
      open("home")
      await refresh()
    }
  } catch (e) { error.value = describe(e) } finally { busy.value = undefined }
}
function date(value: string) { return new Date(value).toLocaleString(locale.value) }
function bytes(value: number) { return new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }).format(value / 1048576) + " MiB" }
</script>

<template>
  <section class="min-w-0 space-y-3 rounded-lg border border-border/50 p-4" aria-labelledby="migration-heading">
    <h3 id="migration-heading" class="text-sm font-semibold">{{ t('migration.title') }}</h3>
    <p v-if="!supported" class="text-sm text-muted-foreground">{{ t('migration.local') }}</p>
    <fieldset v-else :disabled="!!busy" class="min-w-0 space-y-3 text-sm">
      <template v-if="page === 'home'">
        <p v-if="status?.state?.failure" role="alert">{{ t('migration.failed') }} {{ status.state.failure }}</p>
        <template v-if="status?.state?.pending">
          <p role="status">{{ t('migration.pending') }}</p>
          <Button variant="outline" @click="run('cancel')">{{ t('migration.cancel') }}</Button>
        </template>
        <template v-else>
          <div class="flex flex-wrap gap-2">
            <Button variant="outline" @click="open('export')">{{ t('migration.export') }}</Button>
            <Button variant="outline" @click="open('import')">{{ t('migration.import') }}</Button>
          </div>
          <div v-if="status?.prepared && status.state?.prepared" class="space-y-2 rounded-md border p-3">
            <p>{{ t('migration.snapshot') }} {{ date(status.prepared.created) }}</p><p>{{ t('migration.counts', { ...status.prepared.report }) }}</p>
            <p class="break-all">{{ t('migration.current', { n: status.movies, path: status.database }) }}</p><p>{{ t('migration.switchHint') }}</p>
            <Button @click="candidate = status.state.prepared; run('activate')">{{ t('migration.activate') }}</Button>
          </div>
          <div v-if="status?.receipt" class="space-y-2 border-t pt-3">
            <p>{{ t('migration.active', { date: date(status.receipt.created) }) }}</p>
            <p>{{ t('migration.counts', { ...status.receipt.report }) }}</p>
            <div v-for="root in disconnected" :key="root.key" class="space-y-1">
              <label :for="'later-' + root.key" class="break-all">{{ root.path }} · {{ t('migration.mount') }}</label>
              <Input :id="'later-' + root.key" v-model="later[root.key]" />
              <Button variant="outline" :disabled="!later[root.key]?.trim()" @click="run('reconnect', { [root.key]: later[root.key]!.trim() })">{{ t('migration.reconnect') }}</Button>
            </div>
          </div>
          <template v-if="status?.state?.previous">
            <Button v-if="!rollbackConfirm" variant="outline" @click="rollbackConfirm = true">{{ t('migration.previous') }}</Button>
            <div v-else class="space-y-2"><p>{{ t('migration.switchHint') }}</p><Button @click="run('rollback')">{{ t('migration.rollback') }}</Button> <Button variant="ghost" @click="rollbackConfirm = false">{{ t('migration.back') }}</Button></div>
          </template>
        </template>
      </template>
      <template v-else>
        <Button variant="ghost" size="sm" @click="open('home')"><ArrowLeft />{{ t('migration.back') }}</Button>
        <h4 class="font-semibold">{{ t(page === 'export' ? 'migration.export' : 'migration.import') }}</h4>
        <p class="text-muted-foreground">{{ t(page === 'export' ? 'migration.exportHint' : 'migration.importHint') }}</p>
        <label for="migration-path" class="block font-medium">{{ t(page === 'export' ? 'migration.destination' : 'migration.source') }}</label>
        <div class="flex gap-2"><Input id="migration-path" :model-value="path" @update:model-value="setPath(String($event))" /><Button v-if="canPick" variant="outline" :aria-label="t('migration.browse')" @click="pick(setPath)"><FolderOpen /></Button></div>
        <Button v-if="page === 'import' && !summary" :disabled="!path.trim()" @click="run('inspect')">{{ t('migration.inspect') }}</Button>
        <template v-if="summary">
          <div class="space-y-1 rounded-md bg-muted/40 p-3">
            <p class="font-medium">{{ t('migration.inventory', { movies: summary.movies, parts: summary.parts }) }}</p>
            <p v-if="summary.created">{{ t('migration.snapshot') }} {{ date(summary.created) }}</p>
            <p>{{ t('migration.bytes', { media: bytes(summary.mediaBytes), extra: bytes(summary.extraBytes) }) }}</p>
            <details v-if="summary.extraFiles"><summary>{{ t('migration.extra', { n: summary.extraFiles }) }}</summary><ul><li v-for="item in summary.extraExamples" :key="item" class="break-all">{{ item }}</li></ul></details>
            <details v-if="summary.missing"><summary>{{ t('migration.missing', { n: summary.missing }) }}</summary><ul><li v-for="(example, i) in summary.missingExamples" :key="i" class="break-all">{{ example }}</li></ul></details>
          </div>
          <template v-if="page === 'export'">
            <p class="text-muted-foreground">{{ t('migration.hostSettings') }}</p>
            <p v-for="r in summary.roots" :key="r.key" class="break-all">{{ r.path }} · {{ t('migration.files', { n: r.files }) }}</p>
            <Button v-if="!summary.package" :disabled="!path.trim()" @click="run('export')">{{ t('migration.generate') }}</Button>
            <p v-else class="break-all" role="status">{{ t('migration.saved') }} {{ summary.package }}</p>
          </template>
          <template v-else>
            <div v-for="r in summary.roots" :key="r.key" class="space-y-2 rounded-md border p-3">
              <p class="break-all font-medium">{{ r.path }} · {{ t('migration.files', { n: r.files }) }}</p>
              <label :for="'mount-' + r.key">{{ t('migration.mount') }}</label>
              <div class="flex gap-2"><Input :id="'mount-' + r.key" v-model="bindings[r.key]" :disabled="deferred[r.key]" @update:model-value="invalidate" /><Button v-if="canPick" :disabled="deferred[r.key]" variant="outline" :aria-label="t('migration.browse')" @click="pick(p => { bindings[r.key] = p; invalidate() })"><FolderOpen /></Button></div>
              <label class="inline-flex min-h-11 items-center gap-2"><input v-model="deferred[r.key]" type="checkbox" @change="invalidate">{{ t('migration.defer') }}</label>
            </div>
            <Button variant="outline" :disabled="!allChosen" @click="run('check')">{{ t('migration.check') }}</Button>
            <div v-if="report" aria-live="polite" class="space-y-2">
              <p>{{ t('migration.counts', { ...report }) }}</p><ul v-if="report.conflicts"><li v-for="(p, i) in report.problems" :key="i" class="break-all">{{ p }}</li></ul>
              <template v-else>
                <p v-if="status" class="break-all">{{ t('migration.current', { n: status.movies, path: status.database }) }}</p>
                <Button v-if="!candidate" @click="run('prepare')">{{ t('migration.prepare') }}</Button>
                <template v-else><p>{{ t('migration.switchHint') }}</p><Button @click="run('activate')">{{ t('migration.activate') }}</Button></template>
              </template>
            </div>
          </template>
        </template>
        <Button v-else-if="page === 'export' && !busy" variant="outline" @click="run('inventory')">{{ t('migration.retry') }}</Button>
      </template>
    </fieldset>
    <p v-if="busy" role="status" class="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle class="size-4 motion-safe:animate-spin" />{{ t('migration.working.' + busy) }} <span v-if="progress?.total">{{ t('migration.phases.' + progress.phase) }} {{ progress.completed }} / {{ progress.total }}</span></p>
    <p v-if="error" class="break-words text-sm text-destructive" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
@media (max-width: 640px) {
  button { min-height: 44px; }
}
</style>
