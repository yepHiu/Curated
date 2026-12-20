<script setup lang="ts">
import { Captions, Sparkles } from "lucide-vue-next"
import type { TaskKind } from "@/services/contracts/task-center-service"

defineProps<{ kind: TaskKind }>()
</script>

<template>
  <span class="task-kind-icon flex shrink-0 items-center justify-center rounded-2xl [&>svg]:size-1/2" aria-hidden="true">
    <Captions v-if="kind === 'subtitle'" />
    <Sparkles v-else />
  </span>
</template>
