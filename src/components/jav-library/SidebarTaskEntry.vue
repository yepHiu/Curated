<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink, useRoute } from "vue-router"
import { ListTodo } from "lucide-vue-next"
import { useTaskCenter } from "@/composables/use-task-center"

defineProps<{ compact?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const active = computed(() => route.name === "tasks" || route.name === "task-detail")
const { summary, loaded } = useTaskCenter()
</script>

<template>
  <section class="mb-2 min-w-0" data-sidebar-task-center>
    <RouterLink
      to="/tasks"
      :title="compact ? t('tasks.title') : undefined"
      :aria-label="compact ? t('tasks.title') : undefined"
      class="flex min-h-11 items-center gap-2 rounded-2xl border text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60"
      :class="[
        compact ? 'mx-auto size-11 justify-center glass-control' : 'glass-card px-3 py-2.5',
        active ? 'glass-selected border-primary/25 forced-colors:outline-2 forced-colors:outline-offset-2' : 'border-border/60 text-sidebar-foreground hover:bg-sidebar-accent/60',
      ]"
    >
      <ListTodo class="size-4 shrink-0" :class="{ 'text-muted-foreground': !active }" aria-hidden="true" />
      <template v-if="!compact">
        {{ t('tasks.title') }}
        <span v-if="loaded" class="ml-auto text-muted-foreground">{{ t('tasks.runningCount', { count: summary.running }) }}</span>
      </template>
    </RouterLink>
  </section>
</template>
