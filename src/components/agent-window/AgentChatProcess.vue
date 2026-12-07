<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { ChevronRight, Loader2 } from "lucide-vue-next"
import { agentToolI18nKey } from "@/lib/agent-tool-labels"
import type { AgentChatEntry, AgentProcessTool } from "./types"

const props = defineProps<{
  entry: Extract<AgentChatEntry, { kind: "process" }>
}>()

const emit = defineEmits<{
  toggle: []
}>()

const { t } = useI18n()

const hasDetails = computed(() => Boolean(props.entry.thinking || props.entry.tools.length))
const headline = computed(() => {
  const { active, contextPhase, tools } = props.entry
  if (active) {
    if (contextPhase === "compacting") return t("agentWindow.contextMemory")
    const running = [...tools].reverse().find((tool) => tool.pending)
    if (running) return t("agentWindow.toolRunningNamed", { name: t(agentToolI18nKey(running.name)) })
    if (props.entry.enginePhase === "retrying") return t("agentWindow.engineRetrying")
    if (props.entry.enginePhase === "generating") return t("agentWindow.engineResponding")
    return t(tools.length ? "agentWindow.analyzingResults" : "agentWindow.thinking")
  }
  if (tools.length) return t("agentWindow.processSteps", tools.length)
  return t(contextPhase ? "agentWindow.contextMemory" : "agentWindow.thought")
})

function stepStatus(tool: AgentProcessTool) {
  if (tool.pending) return t("agentWindow.toolRunning")
  if (tool.ok === undefined) return t("agentWindow.toolUnknown")
  return t(tool.ok ? "agentWindow.toolOk" : "agentWindow.toolFailed")
}
</script>

<template>
  <div class="text-xs text-muted-foreground" data-agent-process>
    <button
      type="button"
      class="flex min-h-8 w-full items-center gap-1.5 rounded-lg px-1 py-1 text-left enabled:hover:bg-muted/40"
      :disabled="!hasDetails"
      data-agent-process-toggle
      :aria-expanded="hasDetails ? entry.open : undefined"
      @click="emit('toggle')"
    >
      <Loader2
        v-if="entry.active"
        class="size-3.5 shrink-0 motion-safe:animate-spin"
        aria-hidden="true"
      />
      <ChevronRight
        v-else-if="hasDetails"
        class="size-3.5 shrink-0 motion-safe:transition-transform"
        :class="entry.open ? 'rotate-90' : ''"
        aria-hidden="true"
      />
      <span class="min-w-0 truncate font-medium">{{ headline }}</span>
    </button>
    <p v-if="entry.contextPhase" class="px-1 py-1 leading-relaxed" role="status" aria-live="polite" data-agent-context-status>
      {{ t(entry.contextPhase === 'compacting' && entry.active ? 'agentWindow.contextCompacting' : entry.contextPhase === 'ready' ? 'agentWindow.contextReady' : 'agentWindow.contextLimited') }}
    </p>
    <div
      v-if="entry.open"
      class="mt-1 space-y-1.5 px-1 pb-1"
      data-agent-process-body
    >
      <p
        v-if="entry.thinking"
        class="whitespace-pre-wrap break-words leading-relaxed text-muted-foreground"
        data-agent-thinking
      >
        {{ entry.thinking }}
      </p>
      <ol v-if="entry.tools.length" class="space-y-2 border-l border-border pl-3" data-agent-process-tools>
        <li v-for="tool in entry.tools" :key="tool.toolCallId" class="space-y-1">
          <div class="flex items-baseline justify-between gap-3 leading-relaxed">
            <span class="min-w-0 break-words">{{ t(agentToolI18nKey(tool.name)) }}</span>
            <span class="shrink-0 text-[11px]" :class="{ 'text-destructive': tool.ok === false }">{{ stepStatus(tool) }}</span>
          </div>
          <div v-if="tool.evidence" class="rounded-lg border border-border/60 bg-background/60 px-2 py-1.5" data-agent-evidence-cards>
            <p class="font-medium">{{ tool.evidence.source === 'local' ? t('agentWindow.evidenceLocal') : tool.evidence.source === 'provider' ? t('agentWindow.evidenceProvider') : t('agentWindow.evidenceSourcePage') }}</p>
            <p class="mt-0.5 break-words text-[11px] leading-relaxed">
              {{ tool.evidence.failed ? t('agentWindow.evidenceFailed', { code: tool.evidence.errorCode || 'unknown' }) : tool.evidence.truncated ? t('agentWindow.evidenceTruncated') : t('agentWindow.evidenceComplete') }}
              <template v-if="tool.evidence.filters && Object.keys(tool.evidence.filters).length">{{ t('agentWindow.evidenceFilters') }}{{ Object.entries(tool.evidence.filters).map(([key, value]) => `${key}=${value}`).join(' · ') }}</template>
            </p>
          </div>
          <div v-if="tool.providerRows?.length" class="space-y-1" data-agent-provider-rows>
            <div v-for="row in tool.providerRows" :key="`${row.provider}-${row.code}-${row.title}`" class="rounded-lg border border-border/60 bg-background/60 px-2 py-1.5">
              <p class="font-medium">{{ row.code }}<span v-if="row.title"> · {{ row.title }}</span></p>
              <p class="mt-0.5 text-[11px] leading-relaxed">{{ row.provider || t('agentWindow.providerFallback') }}<span v-if="row.score"> · {{ t('agentWindow.providerScore', { score: row.score }) }}</span> · {{ row.inLibrary ? t('agentWindow.providerInLibrary') : t('agentWindow.providerOffLibrary') }}</p>
            </div>
          </div>
        </li>
      </ol>
    </div>
  </div>
</template>
