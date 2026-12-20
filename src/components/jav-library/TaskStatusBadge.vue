<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { Badge } from "@/components/ui/badge"
import type { TaskState } from "@/services/contracts/task-center-service"
const props = defineProps<{ state: TaskState }>()
const { t } = useI18n()
const tone = computed(() => {
  if (props.state === "succeeded") return "success"
  if (["failed", "blocked", "partial", "needs_confirmation"].includes(props.state)) return "warning"
  return props.state === "running" ? "info" : "secondary"
})
</script>

<template>
  <Badge variant="outline" class="task-badge" :data-tone="tone">{{ t(`tasks.states.${state}`) }}</Badge>
</template>
