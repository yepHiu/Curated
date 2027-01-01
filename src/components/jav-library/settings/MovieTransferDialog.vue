<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue"
import { useI18n } from "vue-i18n"
import {
  ArrowDown,
  ArrowRight,
  Check,
  ChevronRight,
  Film,
  FolderInput,
  HardDrive,
  History,
  LoaderCircle,
  ShieldCheck,
  TriangleAlert,
} from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Progress } from "@/components/ui/progress"
import { HttpClientError } from "@/api/http-client"
import type { LibraryPathDTO } from "@/api/types"
import type { TransferReport, TransferRequest } from "@/api/movie-transfer"
import { useLibraryService } from "@/services/library-service"
import { formatImportBytes as bytes } from "@/lib/media-import"

const props = defineProps<{ paths?: readonly LibraryPathDTO[] }>()
const service = useLibraryService()
const { t } = useI18n()
const visible = ref(false),
  busy = ref(false),
  merge = ref(false),
  confirm = ref(false),
  stopping = ref(false)
const source = ref(""),
  target = ref(""),
  error = ref("")
const report = ref<TransferReport>(),
  history = ref<TransferReport[]>([])
const page = ref<"choose" | "preview" | "run" | "report" | "history" | "clean">("history")
const steps = ["choose", "preview", "run", "report"]
/** 清理是报告之后的独立确认，不把删除列入默认步骤。 */
const step = computed(() => steps.indexOf(page.value))
/** 只显示来源以外的已登记目录。 */
const targets = computed(
  () =>
    props.paths?.filter(
      // 不允许选中同一个库根。
      (path) => path.id !== source.value,
    ) ?? [],
)
/** 按字节显示复制进度，校验及切换完成前不显示 100%。 */
const percent = computed(() => {
  const r = report.value
  if (!r?.planned) return 0
  if (r.operation === "copy" && r.bytes > 0) return Math.min(99, Math.floor((100 * r.copied) / r.bytes))
  return Math.floor((100 * r.processed) / r.planned)
})
/** 清理和清理中断后不再提示所有原件仍保留。 */
const safetyHint = computed(() => {
  const r = report.value
  return page.value === "clean" || r?.operation === "clean" || r?.cleaned
    ? "transfer.keepAssets"
    : "transfer.safe"
})
let timer: ReturnType<typeof setTimeout> | undefined
let sequence = 0
/** 停止客户端轮询，忽略上次对话框关闭后到达的响应。 */
function reset() {
  sequence++
  clearTimeout(timer)
  busy.value = confirm.value = stopping.value = false
  error.value = ""
}
/** 隐藏界面不会取消服务器任务。 */
function close() {
  reset()
  visible.value = false
}
onBeforeUnmount(reset)
/** 选择来源后优先使用另一个可选的目录。 */
function changeSource(id: unknown) {
  source.value = String(id)
  if (!target.value || source.value === target.value) target.value = targets.value[0]?.id ?? ""
}
/** 从目录行进入选择页，从任务中心进入历史列表。 */
function open(id?: string) {
  reset()
  visible.value = true
  report.value = undefined
  history.value = []
  merge.value = false
  target.value = ""
  if (id) {
    changeSource(id)
    page.value = "choose"
  } else {
    page.value = "history"
    void request({ action: "status" })
  }
}
defineExpose({ open })
/** 传输完成时刷新资料库，避免详情仍展示旧路径。 */
async function refreshMovies() {
  try {
    await service.reloadMoviesFromApi()
  } catch {
    /* 报告仍可用，下次打开资料库重新读取。 */
  }
}
/** 操作和轮询使用同一个版本号，避免迟到的运行中响应覆盖终态。 */
async function request(q: TransferRequest, poll = false) {
  if (busy.value) return
  const seq = ++sequence
  clearTimeout(timer)
  if (!poll) {
    busy.value = true
    stopping.value = false
    confirm.value = false
  }
  error.value = ""
  try {
    const rows = await service.movieTransfer(q)
    if (seq !== sequence) return
    if (q.action === "status" && !q.jobId) {
      history.value = rows
      page.value = "history"
      return
    }
    const r = rows[0]
    if (!r) throw new Error("Empty transfer response")
    report.value = r
    if (r.state === "running") {
      page.value = "run"
      // 只在窗口可见时请求当前任务，不反复读取全部历史。
      timer = setTimeout(() => {
        void request({ action: "status", jobId: r.id }, true)
      }, 1000)
    } else {
      stopping.value = false
      page.value =
        r.state === "preview"
          ? "preview"
          : r.state === "reviewed" && r.token && r.eligible
            ? "clean"
            : "report"
      if (r.done > 0) void refreshMovies()
    }
  } catch (e) {
    if (seq === sequence)
      error.value = e instanceof HttpClientError && e.status === 409 ? "stale" : "unavailable"
  } finally {
    if (seq === sequence) busy.value = false
  }
}
/** 启动请求绑定预览时的完整清单，服务端会重新计算。 */
function plan(start: boolean) {
  if (!source.value || !target.value || (start && !report.value?.token)) return
  void request({
    action: start ? "start" : "preview",
    sourceId: source.value,
    targetId: target.value,
    merge: merge.value,
    token: start ? report.value?.token : undefined,
  })
}
/** 清理只接受本轮复核签发的令牌和用户的显式确认。 */
function clean() {
  const r = report.value
  if (r?.state === "reviewed" && confirm.value === true && r.eligible && r.token && r.originals?.length) {
    void request({ action: "clean", jobId: r.id, token: r.token, confirm: true })
  }
}
/** 返回选择页使旧的预览失效。 */
function back() {
  reset()
  report.value = undefined
  page.value = "choose"
}
/** 返回报告时撤销界面上的删除确认。 */
function showReport() {
  confirm.value = false
  page.value = "report"
}
</script>

<template>
  <Button
    variant="outline"
    class="min-h-11 rounded-full sm:min-h-8 sm:h-8"
    data-transfer-history
    @click="open()"
  >
    <History aria-hidden="true" />
    {{ t("transfer.history") }}
  </Button>
  <Dialog :open="visible" @update:open="!$event && close()">
    <DialogContent class="max-h-[92dvh] overflow-y-auto p-4 sm:max-w-3xl sm:p-6" data-movie-transfer>
      <DialogHeader class="gap-3 pr-7 text-left">
        <DialogTitle>
          {{
            t(
              page === "history"
                ? "transfer.history"
                : page === "clean"
                  ? "transfer.clean"
                  : "transfer.title",
            )
          }}
        </DialogTitle>
        <DialogDescription class="sr-only">{{ t(safetyHint) }}</DialogDescription>
        <ol v-if="step >= 0" class="flex flex-wrap gap-x-4 gap-y-2 text-xs">
          <li
            v-for="(name, i) of steps"
            :key="name"
            class="flex items-center gap-1.5"
            :aria-current="i === step ? 'step' : undefined"
            :class="i === step ? 'font-semibold' : 'text-muted-foreground'"
          >
            <span
              class="grid size-5 place-items-center rounded-full"
              :class="i === step ? 'bg-primary text-primary-foreground' : 'bg-muted'"
            >
              <Check v-if="i < step" class="size-3.5" />
              <template v-else>{{ i + 1 }}</template>
            </span>
            {{ t("transfer." + name) }}
          </li>
        </ol>
      </DialogHeader>
      <p v-if="error" class="text-sm text-destructive" role="alert">{{ t("transfer." + error) }}</p>
      <div v-if="busy" role="status" class="flex items-center gap-2 text-sm text-muted-foreground">
        <LoaderCircle class="size-4 animate-spin" />
        {{ t("transfer.checking") }}
      </div>
      <div v-if="page === 'history'" class="grid min-w-0 gap-2">
        <p v-if="!busy && !error && !history.length" class="py-5 text-center text-sm text-muted-foreground">
          {{ t("transfer.empty") }}
        </p>
        <Button
          v-for="r in history"
          :key="r.id"
          variant="outline"
          class="h-auto min-w-0 w-full justify-start gap-3 rounded-2xl p-4 text-left"
          :disabled="busy"
          @click="request({ action: 'status', jobId: r.id })"
        >
          <FolderInput class="text-primary" />
          <span class="grid min-w-0 flex-1 grid-cols-1 gap-1">
            <span class="truncate" :title="r.source + ' → ' + r.target">{{ r.source }} → {{ r.target }}</span>
            <span class="text-xs text-muted-foreground">
              {{ t("transfer." + r.state) }} · {{ r.done }} / {{ r.movies }} · {{ bytes(r.bytes) }}
            </span>
          </span>
          <ChevronRight />
        </Button>
      </div>
      <div v-else-if="page === 'choose'" class="grid gap-4">
        <div class="grid items-end gap-3 sm:grid-cols-[1fr_auto_1fr]">
          <div
            v-for="side in ['source', 'target']"
            :key="side"
            class="relative min-w-0 space-y-2 text-sm sm:last:col-start-3"
          >
            <span>{{ t("transfer." + side) }}</span>
            <Select
              :model-value="side === 'source' ? source : target"
              :disabled="busy"
              @update:model-value="side === 'source' ? changeSource($event) : (target = String($event))"
            >
              <SelectTrigger class="w-full min-w-0" :aria-label="t('transfer.' + side)">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="p in side === 'source' ? paths : targets" :key="p.id" :value="p.id">
                  {{ p.title }} · {{ p.path }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>
          <ArrowRight class="col-start-2 row-start-1 mb-2 hidden size-5 text-primary sm:block" />
        </div>
        <div class="grid gap-3 rounded-2xl border bg-card/60 p-4 text-sm">
          <label class="flex min-h-11 items-center gap-3 sm:min-h-8">
            <Checkbox v-model="merge" :disabled="busy" />
            {{ t("transfer.merge") }}
          </label>
          <p class="text-xs text-muted-foreground">
            {{ t(merge ? "transfer.mergeHint" : "transfer.preserve") }}
          </p>
        </div>
        <p v-if="!targets.length" role="alert" class="text-sm text-muted-foreground">
          {{ t("transfer.need") }}
        </p>
      </div>
      <template v-else-if="report">
        <section class="min-w-0 rounded-2xl border bg-card/70 p-4">
          <div class="grid gap-3 sm:grid-cols-[1fr_auto_1fr] sm:items-center">
            <template v-for="side in ['source', 'target'] as const" :key="side">
              <template v-if="side === 'target'">
                <ArrowRight class="hidden size-5 text-primary sm:block" />
                <ArrowDown class="ml-3 size-4 text-primary sm:hidden" />
              </template>
              <div class="flex min-w-0 items-center gap-3">
                <span
                  class="grid size-11 shrink-0 place-items-center rounded-xl"
                  :class="side === 'source' ? 'bg-muted text-muted-foreground' : 'bg-primary/10 text-primary'"
                >
                  <HardDrive class="size-6" />
                </span>
                <div class="min-w-0">
                  <p class="text-xs text-muted-foreground">{{ t("transfer." + side) }}</p>
                  <p class="mt-1 break-all font-mono text-sm font-medium">{{ report[side] }}</p>
                </div>
              </div>
            </template>
          </div>
          <div v-if="page === 'preview'" class="mt-4 grid gap-2 border-t pt-4 text-xs">
            <div class="flex flex-wrap justify-between gap-2">
              <strong>{{ t("transfer.capacity") }} · {{ bytes(report.total) }}</strong>
              <span v-if="!report.problem" class="text-success">{{ t("transfer.enough") }}</span>
            </div>
            <div class="flex h-2.5 overflow-hidden rounded-full bg-muted">
              <span
                class="bg-muted-foreground/60"
                :style="{ width: 100 * (1 - report.free / report.total) + '%' }"
              />
              <span
                class="bg-primary"
                :style="{ width: (100 * Math.min(report.free, report.bytes)) / report.total + '%' }"
              />
            </div>
            <div class="flex flex-wrap gap-x-5 gap-y-1 text-muted-foreground">
              <span>{{ t("transfer.used") }} {{ bytes(report.total - report.free) }}</span>
              <span class="inline-flex items-center gap-1.5">
                <span class="size-2 rounded-sm bg-primary" />
                {{ t("transfer.incoming") }} {{ bytes(report.bytes) }}
              </span>
              <span>{{ t("transfer.left") }} {{ bytes(Math.max(0, report.free - report.bytes)) }}</span>
            </div>
          </div>
        </section>
        <p v-if="report.problem" class="text-sm text-destructive" role="alert">
          {{ t("transfer." + report.problem) }}
        </p>
        <section class="min-w-0 divide-y rounded-2xl border bg-card/70 px-4 text-sm">
          <div v-if="page === 'run'" class="grid gap-3 py-4" role="status">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <strong>{{ t("transfer.phase." + report.phase) }}</strong>
              <span>{{ report.processed }} / {{ report.planned }}</span>
            </div>
            <Progress :model-value="percent" :aria-label="t('transfer.run')" />
            <div class="flex flex-wrap justify-between gap-1 text-xs text-muted-foreground">
              <span class="break-all">{{ report.current }}</span>
              <span v-if="report.operation === 'copy'">
                {{ bytes(report.copied) }} / {{ bytes(report.bytes) }}
              </span>
            </div>
          </div>
          <div v-else-if="page === 'clean'" class="grid gap-2 py-4">
            <strong>{{ t("transfer.scope", { n: report.eligible, size: bytes(report.cleanBytes) }) }}</strong>
            <ul class="max-h-40 space-y-1 overflow-y-auto rounded-xl bg-muted/50 p-3 font-mono text-xs">
              <li v-for="path in report.originals" :key="path" class="break-all">{{ path }}</li>
            </ul>
            <p class="text-muted-foreground">{{ t("transfer.keepAssets") }}</p>
            <p class="text-destructive">{{ t("transfer.irreversible") }}</p>
            <label class="mt-1 flex min-h-11 items-center gap-3">
              <Checkbox v-model="confirm" :disabled="busy" />
              {{ t("transfer.confirm") }}
            </label>
          </div>
          <div v-else class="flex items-start gap-3 py-4">
            <Film class="mt-0.5 size-5 shrink-0 text-muted-foreground" />
            <div class="min-w-0 flex-1">
              <strong>
                {{
                  page === "preview"
                    ? t("transfer.ready", { n: report.movies })
                    : t("transfer." + report.state) + " · " + report.done + " / " + report.movies
                }}
              </strong>
              <p class="mt-1 text-xs text-muted-foreground">
                {{ t("transfer.files", { v: report.videos, a: report.assets }) }} · {{ bytes(report.bytes) }}
              </p>
              <p v-if="report.cleaned" class="mt-1 text-xs">
                {{ t("transfer.cleaned", { n: report.cleaned }) }}
              </p>
              <p v-if="report.backup" class="mt-1 break-all text-xs text-muted-foreground">
                {{ t("transfer.backupPath") }} · {{ report.backup }}
              </p>
            </div>
          </div>
          <details v-if="report.issues.length" class="group py-4">
            <summary class="flex min-h-9 cursor-pointer items-center gap-3">
              <TriangleAlert class="size-5 shrink-0 text-warning" />
              <strong>{{ t("transfer.issues", { n: report.issues.length }) }}</strong>
              <ChevronRight class="ml-auto size-4 group-open:rotate-90" />
            </summary>
            <ul class="mt-2 grid max-h-52 gap-3 overflow-y-auto rounded-xl bg-muted/50 p-3 text-xs">
              <li v-for="(issue, i) in report.issues" :key="i">
                <strong>{{ issue.code }} · {{ t("transfer.reason." + issue.reason) }}</strong>
                <p class="mt-1 break-all font-mono text-muted-foreground">{{ issue.path }}</p>
              </li>
            </ul>
          </details>
          <div v-if="page !== 'clean'" class="flex items-start gap-3 py-4">
            <ShieldCheck class="size-5 shrink-0 text-success" />
            <div>
              <strong>{{ t(safetyHint) }}</strong>
              <p class="mt-1 text-xs text-muted-foreground">
                {{
                  t(
                    page === "preview"
                      ? "transfer.policy"
                      : page === "run"
                        ? "transfer.background"
                        : "transfer.try",
                  )
                }}
              </p>
            </div>
          </div>
        </section>
        <p v-if="stopping" role="alert" class="text-sm text-destructive">{{ t("transfer.stopHint") }}</p>
      </template>
      <DialogFooter class="flex-wrap gap-2 [&_button]:min-h-11 sm:[&_button]:min-h-9">
        <template v-if="page === 'history'">
          <Button variant="outline" :disabled="busy" @click="open()">{{ t("transfer.refresh") }}</Button>
          <Button @click="close">{{ t("transfer.close") }}</Button>
        </template>
        <template v-if="page === 'choose'">
          <Button variant="outline" @click="close">{{ t("transfer.close") }}</Button>
          <Button :disabled="busy || !target || !source" @click="plan(false)">
            {{ t("transfer.preview") }}
            <ArrowRight />
          </Button>
        </template>
        <template v-if="page === 'preview' && report">
          <Button variant="outline" :disabled="busy" @click="back">{{ t("transfer.back") }}</Button>
          <Button :disabled="busy || !report.movies || !!report.problem || !!error" @click="plan(true)">
            {{ t("transfer.start", { n: report.movies }) }}
            <ArrowRight />
          </Button>
        </template>
        <template v-if="page === 'run' && report">
          <Button v-if="error" variant="outline" @click="open()">{{ t("transfer.refresh") }}</Button>
          <template v-else-if="stopping">
            <Button variant="outline" @click="stopping = false">{{ t("transfer.back") }}</Button>
            <Button
              variant="destructive"
              :disabled="busy"
              @click="request({ action: 'cancel', jobId: report.id })"
            >
              {{ t("transfer.stop") }}
            </Button>
          </template>
          <template v-else>
            <Button variant="ghost" :disabled="busy" @click="stopping = true">
              {{ t("transfer.cancel") }}
            </Button>
            <Button
              variant="outline"
              :disabled="busy"
              @click="request({ action: 'pause', jobId: report.id })"
            >
              {{ t("transfer.pause") }}
            </Button>
            <Button @click="close">{{ t("transfer.backgroundBtn") }}</Button>
          </template>
        </template>
        <template v-if="page === 'report' && report">
          <Button
            v-if="report.done > report.cleaned"
            variant="outline"
            :disabled="busy"
            @click="request({ action: 'review', jobId: report.id })"
          >
            {{ t("transfer.review") }}
          </Button>
          <Button
            v-if="report.done < report.movies"
            :disabled="busy"
            @click="request({ action: 'resume', jobId: report.id })"
          >
            {{ t("transfer.resume") }}
          </Button>
          <Button :variant="report.done < report.movies ? 'outline' : 'default'" @click="close">
            {{ t("transfer.close") }}
          </Button>
        </template>
        <template v-if="page === 'clean'">
          <Button variant="outline" :disabled="busy" @click="showReport">
            {{ t("transfer.report") }}
          </Button>
          <Button
            variant="destructive"
            :disabled="busy || confirm !== true || !!error || !report?.originals?.length"
            @click="clean"
          >
            {{ t("transfer.erase") }}
          </Button>
        </template>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
