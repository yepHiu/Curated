<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import type { AIChatOutcomeDTO } from "@/api/types"

const props = defineProps<{ outcome: AIChatOutcomeDTO }>()
const { t } = useI18n()

const reasonKeys: Record<string, string> = {
  context_input_too_large: "agentWindow.contextInputTooLarge",
  answer_rejected: "agentWindow.outcomeReasons.answerRejected",
  tool_step_limit: "agentWindow.outcomeReasons.toolStepLimit",
  repeated_reads: "agentWindow.outcomeReasons.repeatedReads",
  confirmation_required: "agentWindow.outcomeReasons.confirmationRequired",
  write_applied: "agentWindow.outcomeReasons.writeApplied",
  confirmation_unavailable: "agentWindow.outcomeReasons.confirmationUnavailable",
  confirmation_discarded: "agentWindow.outcomeReasons.confirmationDiscarded",
  provider_timeout: "agentWindow.outcomeReasons.providerTimeout",
  provider_unconfigured: "agentWindow.outcomeReasons.providerUnconfigured",
  provider_authentication: "agentWindow.outcomeReasons.providerAuthentication",
  provider_rate_limited: "agentWindow.outcomeReasons.providerRateLimited",
  provider_stream_interrupted: "agentWindow.outcomeReasons.providerStreamInterrupted",
  provider_network: "agentWindow.outcomeReasons.providerNetwork",
  provider_stream_invalid: "agentWindow.outcomeReasons.providerStreamInvalid",
  provider_tool_protocol: "agentWindow.outcomeReasons.providerToolProtocol",
  provider_failed: "agentWindow.outcomeReasons.providerFailed",
  provider_empty: "agentWindow.outcomeReasons.providerEmpty",
}
const label = computed(() => t(props.outcome.reasonCode === "write_applied" ? "agentWindow.outcomeSaved" : `agentWindow.outcome.${props.outcome.status}`))
const reason = computed(() => {
  const key = reasonKeys[props.outcome.reasonCode ?? ""]
  return key ? t(key) : props.outcome.reason
})

const tone = computed(() => ({
  completed: "border-border/70 bg-muted/35",
  partial: "border-warning/35 bg-warning/10",
  needs_input: "border-warning/35 bg-warning/10",
  needs_confirmation: "border-info/35 bg-info/10",
  cancelled: "border-border/70 bg-muted/35",
  failed: "border-destructive/35 bg-destructive/10",
}[props.outcome.status]))
</script>

<template>
  <section class="rounded-xl border px-3 py-2 text-xs" :class="tone" data-agent-outcome role="status" aria-live="polite">
    <p class="font-medium text-foreground">{{ label }}</p>
    <p v-if="reason" class="mt-1 leading-relaxed text-muted-foreground">{{ reason }}</p>
    <slot name="recovery">
      <p v-if="outcome.retryable && outcome.reasonCode !== 'tool_step_limit'" class="mt-1 text-muted-foreground">{{ t("agentWindow.outcomeRetryable") }}</p>
    </slot>
  </section>
</template>
