<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import type { AIUsageGroup } from "@/services/contracts/ai-governance-service"

const props = defineProps<{ trend: AIUsageGroup[]; days: string; start: Date; end: Date; retentionDays: number }>()
const { t, locale } = useI18n()
const selected = ref(0)
const visible = ref(false)

/** 与服务端的本地日期键一致，避免 UTC 转换把零点移到前一天。 */
function dateKey(day: Date) {
  return [day.getFullYear(), String(day.getMonth() + 1).padStart(2, "0"), String(day.getDate()).padStart(2, "0")].join("-")
}

/** 没有记录的日期保留空位；今天仅显示截至当前小时的时段。 */
const points = computed(() => {
  const byTime = new Map<string, AIUsageGroup>()
  for (const group of props.trend) byTime.set(group.key, group)
  const hourly = props.days === "today"
  // 超过保留期限时从首个可能保留的自然日开始，避免把已清理的历史画成零。
  const skipped = hourly ? 0 : Math.max(0, Number(props.days) - props.retentionDays - 1)
  const count = hourly ? props.end.getHours() + 1 : Number(props.days) - skipped
  const dates = new Intl.DateTimeFormat(locale.value, { month: "numeric", day: "numeric" })
  const result = []
  for (let index = 0; index < count; index++) {
    const date = new Date(props.start)
    if (!hourly) date.setDate(date.getDate() + skipped + index)
    const hour = String(index).padStart(2, "0")
    const key = dateKey(date) + (hourly ? `T${hour}` : "")
    const group = byTime.get(key)
    const total = group?.totalTokens ?? 0
    const split = (group?.promptTokens ?? 0) + (group?.completionTokens ?? 0)
    const label = hourly ? `${hour}:00` : dates.format(date)
    const unknown = group && group.modelCalls > 0 && !group.usageCalls
    const value = unknown ? t("aiSettings.unknown") : total.toLocaleString(locale.value)
    const detail = [label, `${value} Token`]
    if (group?.usageCalls) {
      detail.push(`${t("aiSettings.inputTokens")} ${group.promptTokens.toLocaleString(locale.value)} · ${t("aiSettings.outputTokens")} ${group.completionTokens.toLocaleString(locale.value)}`)
      if (group.usageCalls < group.modelCalls) detail.push(t("aiSettings.partialUsage"))
    }
    result.push({ key, label, total, detail, unknown, split, output: group?.completionTokens ?? 0 })
  }
  return result
})

/** 柱高按真实总量统一缩放，无法拆分的总量单独使用中性色。 */
const peak = computed(() => {
  let max = 1
  for (const point of points.value) max = Math.max(max, point.total)
  return max
})
/** 限制横轴标签数量，为手机上的日期留出空间。 */
const ticks = computed(() => {
  const last = points.value.length - 1
  const labels = []
  const intervals = last <= 4 ? last : last === 6 ? 3 : 4
  for (let i = 0; i <= intervals; i++) {
    const index = Math.round(i * last / (intervals || 1))
    labels.push({ label: points.value[index]?.label, left: (index + 0.5) / points.value.length * 100 })
  }
  return labels
})
/** 悬停或触摸时以整个柱槽为命中区域，空白日期也可查看。 */
function inspect(event: PointerEvent) {
  if (!(event.currentTarget instanceof HTMLElement)) return
  const bounds = event.currentTarget.getBoundingClientRect()
  const count = points.value.length
  selected.value = Math.min(count - 1, Math.max(0, Math.floor((event.clientX - bounds.left) * count / bounds.width)))
  visible.value = true
}
/** 触摸结束后仍保留读数，直到焦点移出图表。 */
function leave(event: PointerEvent) {
  if (event.pointerType === "mouse") visible.value = false
}
/** 键盘左右键逐格浏览，Home 和 End 直接到达首尾。 */
function move(event: KeyboardEvent) {
  const last = points.value.length - 1
  switch (event.key) {
    case "ArrowUp": case "ArrowRight": selected.value = Math.min(last, selected.value + 1); break
    case "ArrowDown": case "ArrowLeft": selected.value = Math.max(0, selected.value - 1); break
    case "Home": selected.value = 0; break
    case "End": selected.value = last; break
    case "Escape": visible.value = false; return
    default: return
  }
  event.preventDefault()
  visible.value = true
}
</script>

<template>
  <div class="min-w-0 space-y-2 pb-1" data-ai-usage-trend>
    <div class="relative flex h-32 touch-pan-y items-end border-y border-border/60 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      role="slider" tabindex="0" :aria-label="t('aiSettings.usageTrend')" :aria-valuemin="0" :aria-valuemax="points.length - 1"
      :aria-valuenow="selected" :aria-valuetext="points[selected]?.detail.join(' · ')"
      @pointermove="inspect" @pointerdown="inspect" @pointerleave="leave" @focus="visible = true" @blur="visible = false" @keydown="move">
      <div class="absolute inset-x-0 top-[calc(50%+0.625rem)] border-t border-dashed border-border/60" />
      <span class="absolute right-0 top-0.5 text-[10px] text-muted-foreground">{{ peak.toLocaleString(locale) }}</span>
      <div v-for="(point, index) in points" :key="point.key" aria-hidden="true" :data-ai-bucket="point.key"
        class="relative flex h-full min-w-0 flex-1 items-end justify-center pt-5" :class="{ 'bg-foreground/10': visible && selected === index }">
        <div v-if="point.total" class="flex min-h-px w-4/5 max-w-14 flex-col overflow-hidden rounded-t-sm bg-muted-foreground/60"
          :style="{ height: `${point.total / peak * 100}%` }">
          <template v-if="point.split === point.total">
            <span class="bg-chart-1" :style="{ height: `${point.output / point.total * 100}%` }" />
            <span class="flex-1 bg-chart-2" />
          </template>
        </div>
        <span v-else-if="point.unknown" class="h-1 w-4/5 max-w-14 rounded-full bg-muted-foreground/50" />
      </div>
      <div v-if="visible" class="pointer-events-none absolute top-0 z-10 flex w-max max-w-full flex-col gap-1 rounded-xl border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md"
        :class="selected < points.length / 2 ? 'right-0' : 'left-0'" aria-hidden="true">
        <span v-for="(line, index) in points[selected]?.detail" :key="index" :class="index === 1 ? 'text-sm font-semibold' : 'text-muted-foreground'">{{ line }}</span>
      </div>
    </div>
    <div class="relative h-4 text-[11px] text-muted-foreground" aria-hidden="true">
      <span v-for="tick in ticks" :key="tick.label" class="absolute -translate-x-1/2 whitespace-nowrap" :style="{ left: 'clamp(1rem, ' + tick.left + '%, 100% - 1rem)' }">{{ tick.label }}</span>
    </div>
  </div>
</template>
