<script setup lang="ts">
import { onMounted } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink } from "vue-router"
import { RefreshCw, Sparkles } from "lucide-vue-next"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import BookOrganizationDialog from "@/components/jav-library/books/BookOrganizationDialog.vue"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Progress } from "@/components/ui/progress"
import {
  bookOrganizationProgressValue,
  useBookOrganization,
} from "@/composables/use-book-organization"
import type { BookKind } from "@/services/contracts/book-organization-service"

const props = defineProps<{ kind: BookKind }>()
const { t } = useI18n()
const state = useBookOrganization(props.kind)

onMounted(() => {
  void state.refreshStats()
  void state.refreshJobs()
})
</script>

<template>
  <div class="break-inside-avoid">
    <Card class="gap-2" :data-settings-book-ai-card="props.kind">
      <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
        <span
          class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"
          aria-hidden="true"
        >
          <Sparkles class="size-[1.15rem]" />
        </span>
        <SettingsHint :text="t(`settings.aiOrganizationBookDesc.${props.kind}`)">
          <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
            <span>{{ t("settings.aiOrganizationTitle") }}</span>
            <SettingsScopeBadge scope="server" />
          </CardTitle>
        </SettingsHint>
      </CardHeader>
      <CardContent class="flex flex-col gap-3 pt-0">
        <p v-if="state.statsError.value" role="alert" class="text-sm text-destructive">
          {{ t("bookAI.coverageFailed") }}
        </p>
        <dl v-else-if="state.stats.value" class="grid gap-3 sm:grid-cols-3">
          <div
            v-for="field in (['organized', 'unorganized', 'needsAttention'] as const)"
            :key="field"
            class="min-w-0 rounded-lg border border-border/50 bg-muted/5 px-3.5 py-3"
          >
            <dt class="text-xs font-medium text-muted-foreground">{{ t(`bookAI.coverage.${field}`) }}</dt>
            <dd class="mt-1 text-xl font-semibold tabular-nums text-foreground" :data-book-ai-count="field">
              {{ state.stats.value[field] }}
            </dd>
          </div>
        </dl>
        <p v-else role="status" class="text-sm text-muted-foreground">{{ t("topics.loading") }}</p>

        <div
          v-if="state.active.value"
          class="flex flex-col gap-2 rounded-lg border border-border/50 bg-muted/15 px-3.5 py-3"
        >
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="min-w-0 truncate font-medium">
              {{ t("bookAI.progress", { done: state.active.value.processed, total: state.active.value.total }) }}
            </span>
            <Button as-child variant="outline" size="sm" class="shrink-0 rounded-full">
              <RouterLink :to="`/tasks/${encodeURIComponent(`book-organize:${state.active.value.id}`)}`">
                {{ t("tasks.viewTask") }}
              </RouterLink>
            </Button>
          </div>
          <Progress :model-value="bookOrganizationProgressValue(state.active.value)" class="h-1" />
        </div>

        <div class="flex flex-wrap justify-end gap-2 pt-1">
          <Button
            type="button"
            variant="outline"
            class="h-8 rounded-2xl px-3"
            :disabled="state.statsLoading.value"
            @click="state.refreshStats"
          >
            <RefreshCw data-icon="inline-start" :class="{ 'motion-safe:animate-spin': state.statsLoading.value }" aria-hidden="true" />
            {{ t("aiSettings.refresh") }}
          </Button>
          <Button
            type="button"
            class="h-8 rounded-2xl px-3"
            :data-open-book-ai-organization="props.kind"
            @click="state.openDialog"
          >
            <Sparkles data-icon="inline-start" aria-hidden="true" />
            {{ t("topics.organize") }}
          </Button>
        </div>
      </CardContent>
    </Card>
    <BookOrganizationDialog :kind="props.kind" />
  </div>
</template>
