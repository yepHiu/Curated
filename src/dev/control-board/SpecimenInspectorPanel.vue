<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { Check, Copy, Play, RotateCcw, Square, X } from "lucide-vue-next"
import { BOARD_SPECIMENS } from "./registry"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { copyTextToClipboard } from "@/lib/clipboard"
import { formatSpecimenReference, formatStateLabel } from "./reference-format"
import type {
  BoardLocale,
  BoardThemeMode,
  BoardWidthPreset,
  ControlSpecimen,
  SpecimenStateId,
} from "./types"

const props = defineProps<{
  specimen: ControlSpecimen | null
  state: SpecimenStateId
  theme: BoardThemeMode
  locale: BoardLocale
  containerWidth: BoardWidthPreset
  interactive: boolean
  failedMessage?: string
  measuredWidth?: number
}>()

const emit = defineEmits<{
  related: [item: ControlSpecimen]
  close: []
  "update:state": [state: SpecimenStateId]
  "update:theme": [theme: BoardThemeMode]
  "update:locale": [locale: BoardLocale]
  "update:containerWidth": [width: BoardWidthPreset]
  "update:interactive": [interactive: boolean]
  reset: []
}>()

const copyStatus = ref<"idle" | "copied" | "failed">("idle")
const showManualCopy = ref(false)

const widthOptions: Array<{ label: string; value: BoardWidthPreset }> = [
  { label: "自动", value: "auto" },
  { label: "320", value: 320 },
  { label: "375", value: 375 },
  { label: "448", value: 448 },
  { label: "640", value: 640 },
  { label: "768", value: 768 },
  { label: "1024", value: 1024 },
]

const referenceText = computed(() => {
  if (!props.specimen) return ""
  return formatSpecimenReference(props.specimen, {
    state: props.state,
    theme: props.theme,
    locale: props.locale,
    containerWidth: props.containerWidth,
    measuredWidthPx: props.measuredWidth,
  })
})

watch(
  referenceText,
  () => {
    copyStatus.value = "idle"
    showManualCopy.value = false
  },
)

async function copyRef() {
  if (!referenceText.value) return
  try {
    await copyTextToClipboard(referenceText.value)
    copyStatus.value = "copied"
    showManualCopy.value = false
  } catch {
    copyStatus.value = "failed"
    showManualCopy.value = true
  }
}

defineExpose({ copyRef })

const related = computed(() => {
  const ids = ["movie.delete-dialog.cancel", "ui.button.outline.default", "movie.delete-dialog.trash", "movie.delete-dialog.permanent"]
  const current = props.specimen?.id
  if (!current || !ids.includes(current)) return []
  return BOARD_SPECIMENS.filter(item => item.id !== current && ids.includes(item.id))
})

const specLabel = computed(() => {
  if (!props.specimen) return ""
  if (props.specimen.specCompliance === "compliant") return "符合 UI 规范"
  if (props.specimen.specCompliance === "diff-pending") return "存在规范差异"
  return "待规范评估"
})
</script>

<template>
  <aside
    v-if="specimen"
    data-board-inspector
    aria-label="控件样例详情"
    class="flex w-80 max-md:h-[43%] max-md:w-full max-md:border-t shrink-0 flex-col border-l border-border bg-surface text-xs"
    @pointerdown.stop
  >
    <div class="flex items-start justify-between gap-2 border-b border-border px-3 py-2.5">
      <div class="min-w-0 flex-1 space-y-1">
        <h3 class="font-semibold text-foreground leading-snug">
          {{ specimen.title }}
        </h3>
        <div class="font-mono text-[11px] text-muted-foreground break-all">
          {{ specimen.id }}
        </div>
      </div>
      <Button
        size="icon-sm"
        variant="ghost"
        aria-label="关闭详情"
        @click="emit('close')"
      >
        <X class="size-3.5" />
      </Button>
    </div>

    <div class="flex-1 space-y-3 overflow-y-auto px-3 py-3">
      <div class="space-y-1.5">
        <div class="text-[11px] font-medium text-muted-foreground">
          样例状态
        </div>
        <div class="flex flex-wrap gap-1">
          <Button
            v-for="st in specimen.states"
            :key="st"
            size="sm"
            :variant="state === st ? 'default' : 'outline'"
            class="h-6 px-2 text-[11px]"
            @click="emit('update:state', st)"
          >
            {{ formatStateLabel(st) }}
          </Button>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="text-[11px] font-medium text-muted-foreground">
          局部预览主题（不影响全局）
        </div>
        <div class="flex gap-1">
          <Button
            size="sm"
            :variant="theme === 'light' ? 'default' : 'outline'"
            class="h-6 flex-1 text-[11px]"
            @click="emit('update:theme', 'light')"
          >
            浅色
          </Button>
          <Button
            size="sm"
            :variant="theme === 'dark' ? 'default' : 'outline'"
            class="h-6 flex-1 text-[11px]"
            @click="emit('update:theme', 'dark')"
          >
            深色
          </Button>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="text-[11px] font-medium text-muted-foreground">
          局部预览语言（不影响全局）
        </div>
        <div class="flex gap-1">
          <Button
            size="sm"
            :variant="locale === 'zh-CN' ? 'default' : 'outline'"
            class="h-6 flex-1 text-[11px]"
            @click="emit('update:locale', 'zh-CN')"
          >
            中文
          </Button>
          <Button
            size="sm"
            :variant="locale === 'en' ? 'default' : 'outline'"
            class="h-6 flex-1 text-[11px]"
            @click="emit('update:locale', 'en')"
          >
            EN
          </Button>
          <Button
            size="sm"
            :variant="locale === 'ja' ? 'default' : 'outline'"
            class="h-6 flex-1 text-[11px]"
            @click="emit('update:locale', 'ja')"
          >
            日本語
          </Button>
        </div>
      </div>

      <div class="space-y-1.5">
        <div class="text-[11px] font-medium text-muted-foreground">
          容器宽度（CSS px）
        </div>
        <div class="flex flex-wrap gap-1">
          <Button
            v-for="opt in widthOptions"
            :key="String(opt.value)"
            size="sm"
            :variant="containerWidth === opt.value ? 'default' : 'outline'"
            class="h-6 px-2 text-[11px]"
            @click="emit('update:containerWidth', opt.value)"
          >
            {{ opt.label }}
          </Button>
        </div>
      </div>

      <div class="flex flex-wrap gap-1.5 ">
        <Button
          v-if="specimen.isOverlay"
          data-board-try
          size="sm"
          :variant="interactive ? 'destructive' : 'secondary'"
          @click="emit('update:interactive', !interactive)"
        >
          <component
            :is="interactive ? Square : Play"
            class="size-3.5"
          />
          {{ interactive ? "退出试用" : "试用" }}
        </Button>
        <Button
          size="sm"
          variant="outline"
          @click="emit('reset')"
        >
          <RotateCcw class="size-3.5" />
          重置样例
        </Button>
      </div>

      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2">
          <span class="text-[11px] font-medium text-muted-foreground">Agent 稳定引用</span>
          <Button
            size="sm"
            variant="default"
            data-board-copy-ref
            @click="copyRef"
          >
            <component
              :is="copyStatus === 'copied' ? Check : Copy"
              class="size-3.5"
            />
            {{ copyStatus === "copied" ? "已复制" : "复制引用" }}
          </Button>
        </div>
        <pre
          v-if="!showManualCopy"
          class="break-all overflow-x-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/60 p-2 font-mono text-[10px] text-foreground leading-relaxed"
        >{{ referenceText }}</pre>
        <div
          v-else
          class="space-y-1"
        >
          <p class="text-[11px] text-amber-700 dark:text-amber-300">
            剪贴板不可用，请手动全选复制：
          </p>
          <textarea
            data-board-manual-copy
            readonly
            :value="referenceText"
            rows="4"
            class="w-full rounded-lg border border-border bg-background p-2 font-mono text-[10px] text-foreground"
            @focus="($event.target as HTMLTextAreaElement).select()"
          />
        </div>
      </div>
      <div class="flex flex-wrap gap-1.5">
        <Badge :variant="specimen.reuseScope === 'local-exception' ? 'warning' : 'secondary'">
          {{ specimen.reuseScope === "local-exception" ? "局部例外" : "通用实现" }}
        </Badge>
        <Badge :variant="specimen.specCompliance === 'compliant' ? 'success' : specimen.specCompliance === 'diff-pending' ? 'warning' : 'outline'">
          {{ specLabel }}
        </Badge>
        <Badge
          v-if="specimen.verificationStatus === 'pending-env'"
          variant="info"
        >
          待指定环境实测
        </Badge>
      </div>

      <p v-if="specimen.specNote" class="text-xs leading-relaxed text-muted-foreground">{{ specimen.specNote }}</p>

      <div
        v-if="failedMessage"
        role="alert"
        class="rounded-lg border border-amber-500/50 bg-amber-500/10 p-2 text-[11px] text-amber-900 dark:text-amber-200"
      >
        工具故障：{{ failedMessage }}
      </div>

      <div v-if="related.length" class="flex flex-wrap gap-1">
        <Button v-for="item in related" :key="item.id" size="sm" variant="link" class="h-7 px-0 text-xs" @click="emit('related', item)">
          对照 · {{ item.title }}
        </Button>
      </div>
      <dl class="grid grid-cols-[auto_1fr] gap-x-2.5 gap-y-1.5 text-[11px]">
        <dt class="text-muted-foreground">
          组件/样式
        </dt>
        <dd class="font-mono text-foreground break-all">
          {{ specimen.symbolName }}
        </dd>
        <dt class="text-muted-foreground">
          变体
        </dt>
        <dd class="text-foreground break-all">
          {{ specimen.variantLabel }}
        </dd>
        <dt
          v-if="specimen.sizeLabel"
          class="text-muted-foreground"
        >
          尺寸
        </dt>
        <dd
          v-if="specimen.sizeLabel"
          class="text-foreground"
        >
          {{ specimen.sizeLabel }}
        </dd>
        <dt class="text-muted-foreground">
          复用说明
        </dt>
        <dd class="text-foreground">
          {{ specimen.reuseNote }}
        </dd>
        <dt class="text-muted-foreground">
          平台
        </dt>
        <dd class="text-foreground">
          {{ specimen.platform === "all" ? "全端" : specimen.platform === "desktop" ? "Desktop 专用" : "Web" }}
          <span
            v-if="specimen.platformNote"
            class="text-muted-foreground"
          > · {{ specimen.platformNote }}</span>
        </dd>
        <dt class="text-muted-foreground">
          来源文件
        </dt>
        <dd class="font-mono text-foreground break-all">
          {{ specimen.sourceFile }}
        </dd>
      </dl>

      <div
        v-if="specimen.usedIn.length > 0"
        class="space-y-1"
      >
        <div class="text-[11px] font-medium text-muted-foreground">
          使用位置
        </div>
        <ul class="space-y-0.5 font-mono text-[10px] text-foreground/90">
          <li
            v-for="usage in specimen.usedIn"
            :key="usage"
            class="break-all"
          >
            {{ usage }}
          </li>
        </ul>
      </div>

    </div>
  </aside>
</template>
