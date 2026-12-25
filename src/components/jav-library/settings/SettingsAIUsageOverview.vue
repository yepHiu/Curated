<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { AlertCircle } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import type { AISummary, AIUsageBreakdown, AIUsageGroup } from "@/services/contracts/ai-governance-service"
import SettingsHint from "./SettingsHint.vue"
import SettingsAIUsageTrend from "./SettingsAIUsageTrend.vue"

const props = defineProps<{
  summary: AISummary
  breakdown?: AIUsageBreakdown
  start: Date
  end: Date
  days: string
  retentionDays: number
}>()
defineEmits<{ failures: [] }>()
const { t, locale } = useI18n()
const expanded = ref(false)

/** 同日只显示一次日期，跨年时保留两侧年份。 */
const period = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: "medium" }).formatRange(props.start, props.end))

/** 只展示服务端提供的完整分组，旧服务端仍可以阅读原有总计。 */
const sections = computed(() => props.breakdown ? [
  { key: "models", title: t("aiSettings.modelUsage"), rows: props.breakdown.models },
  { key: "channels", title: t("aiSettings.channelUsage"), rows: props.breakdown.channels },
] : [])

/** 未调用时用量为零，未上报的调用保留未知。 */
function tokens(row: AISummary | AIUsageGroup, field: "totalTokens" | "promptTokens" | "completionTokens" = "totalTokens") {
  if (!row.modelCalls) return "0"
  return row.usageCalls ? row[field].toLocaleString(locale.value) : t("aiSettings.unknown")
}

/** 模型 ID 保留原文，调用类型沿用记录中的本地化名称。 */
function groupName(section: string, row: AIUsageGroup) {
  if (!row.key) return t("aiSettings.unknown")
  return section === "models" ? row.key : t(`aiSettings.channels.${row.key}`)
}
</script>

<template>
  <div class="@container flex min-w-0 flex-col gap-4 tabular-nums" data-ai-summary>
    <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
      <div class="min-w-0 space-y-1.5">
        <p class="text-xs text-muted-foreground">{{ period }}</p>
        <div class="flex flex-wrap items-baseline gap-x-2">
          <span class="text-3xl font-semibold tracking-tight [overflow-wrap:anywhere] @lg:text-4xl" data-ai-token-total>{{ tokens(summary) }}</span>
          <SettingsHint :text="t('aiSettings.tokenExplanation')"><span class="text-sm text-muted-foreground">Token</span></SettingsHint>
        </div>
      </div>
      <dl class="flex flex-wrap gap-x-6 gap-y-2 @lg:gap-x-10">
        <div v-for="metric in ['tasks', 'modelCalls'] as const" :key="metric">
          <dt class="text-xs text-muted-foreground">{{ t(`aiSettings.${metric}`) }}</dt>
          <dd class="mt-1 text-xl font-semibold tracking-tight">{{ (metric === 'tasks' ? summary.runs : summary.modelCalls).toLocaleString(locale) }}</dd>
        </div>
      </dl>
    </div>
    <div class="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs">
      <span v-for="field in ['promptTokens', 'completionTokens'] as const" :key="field" class="inline-flex items-center gap-1.5">
        <span class="size-2 rounded-full" :class="field === 'promptTokens' ? 'bg-chart-2' : 'bg-chart-1'" aria-hidden="true" />
        <span class="text-muted-foreground">{{ t(field === 'promptTokens' ? 'aiSettings.inputTokens' : 'aiSettings.outputTokens') }}</span>
        {{ tokens(summary, field) }}
      </span>
      <Button v-if="summary.failed" class="h-auto whitespace-normal p-0 has-[>svg]:px-0 text-xs text-destructive @lg:ml-auto" variant="link" data-ai-view-failures @click="$emit('failures')">
        <AlertCircle class="size-3.5" />{{ t('aiSettings.failedTasks', { count: summary.failed }) }}
      </Button>
    </div>
    <p v-if="summary.usageCalls < summary.modelCalls" class="text-xs text-muted-foreground" data-ai-usage-coverage>{{ t('aiSettings.partialCoverage') }}</p>
    <p v-if="Number(days) > retentionDays" class="text-xs text-muted-foreground">{{ t('aiSettings.retainedUsage', { count: retentionDays }) }}</p>
    <p v-if="!summary.runs" class="rounded-xl bg-muted/30 py-5 text-center text-sm text-muted-foreground">{{ t('aiSettings.empty') }}</p>
    <template v-else-if="breakdown">
      <SettingsAIUsageTrend v-if="summary.totalTokens > 0" :trend="breakdown.trend" :days="days" :start="start" :end="end" :retention-days="retentionDays" />
      <div class="grid min-w-0 gap-5 @xl:grid-cols-2 @xl:gap-8">
        <section v-for="section in sections" :key="section.key" class="min-w-0" :data-ai-usage-group="section.key">
          <h3 class="mb-3 text-sm font-semibold">{{ section.title }}</h3>
          <ol class="space-y-3">
            <li v-for="row in section.rows.slice(0, expanded ? undefined : 5)" :key="row.key" class="min-w-0 space-y-1.5">
              <div class="flex items-baseline justify-between gap-3 text-xs">
                <span class="truncate" :title="groupName(section.key, row)">{{ groupName(section.key, row) }}</span>
                <span class="max-w-2/3 shrink-0 text-right font-medium">
                  <span v-if="row.usageCalls && row.usageCalls < row.modelCalls" class="text-muted-foreground">{{ t('aiSettings.partialUsage') }} · </span>
                  {{ tokens(row) }}
                </span>
              </div>
              <div v-if="summary.totalTokens" class="h-1.5 overflow-hidden rounded-full bg-foreground/10" aria-hidden="true">
                <div class="h-full rounded-full bg-chart-2/80" :style="{ width: `${row.totalTokens / summary.totalTokens * 100}%` }" />
              </div>
            </li>
          </ol>
          <Button v-if="section.rows.length > 5" variant="link" size="sm" class="mt-2 px-0 text-xs" :aria-expanded="expanded" @click="expanded = !expanded">
            {{ expanded ? t('aiSettings.collapseModels') : t('aiSettings.allModels', { count: section.rows.length }) }}
          </Button>
        </section>
      </div>
    </template>
  </div>
</template>
