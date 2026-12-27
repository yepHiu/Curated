<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink } from "vue-router"
import { MoreHorizontal, X } from "lucide-vue-next"
import { useAIPermissions } from "@/lib/ai-permissions"
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import { useBookOrganizationService } from "@/services/book-organization-service"
import type { BookKind, BookOrganizationIssue } from "@/services/contracts/book-organization-service"
import {
  bookOrganizationErrorText,
  bookOrganizationProgressValue,
  isBookOrganizationActive,
  useBookOrganization,
} from "@/composables/use-book-organization"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Progress } from "@/components/ui/progress"
import { Dialog, DialogClose, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

const props = defineProps<{ kind: BookKind }>()
const { t, locale } = useI18n()
const state = useBookOrganization(props.kind)
const { writeEnabled } = useAIPermissions()
const { isServerLocal } = useServerLocalAccess()

const canWrite = computed(() => writeEnabled.value && isServerLocal.value)
const coverageUnavailable = computed(() => !state.stats.value || state.statsLoading.value || state.statsError.value)
const detailRouteName = computed(() => props.kind === "comic" ? "comic-detail" : "photo-detail")

const issuesOpen = ref(false)
const issues = ref<BookOrganizationIssue[]>([])
const issuesLoading = ref(false)
const issuesError = ref(false)
const issuesMore = ref(false)
let issuesGeneration = 0

async function showIssues(more = false) {
  const request = ++issuesGeneration
  issuesOpen.value = true
  issuesLoading.value = true
  issuesError.value = false
  const offset = more ? issues.value.length : 0
  if (!more) issues.value = []
  try {
    const page = await useBookOrganizationService().issues(props.kind, offset)
    if (request !== issuesGeneration) return
    issues.value = more ? [...issues.value, ...page] : page
    issuesMore.value = page.length === 25
  } catch {
    if (request === issuesGeneration) issuesError.value = true
  } finally {
    if (request === issuesGeneration) issuesLoading.value = false
  }
}

watch(state.dialogOpen, (open) => {
  if (!open) {
    issuesGeneration++
    issuesOpen.value = false
    issuesLoading.value = false
    return
  }
  void state.refreshStats()
  void state.refreshJobs()
})

function formatStartedAt(value: string) {
  if (!value) return "—"
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale.value, {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date)
}
</script>

<template>
  <Dialog v-model:open="state.dialogOpen.value">
    <DialogContent class="max-h-[85dvh] overflow-y-auto sm:max-w-xl" :show-close-button="false" :aria-describedby="undefined">
      <DialogClose as-child>
        <Button variant="ghost" size="icon" class="absolute top-3 right-3 size-11 rounded-full lg:size-8" :aria-label="t('common.close')">
          <X aria-hidden="true" />
        </Button>
      </DialogClose>
      <DialogHeader class="pr-9">
        <DialogTitle>{{ t(`bookAI.taskTitles.${props.kind}`) }}</DialogTitle>
      </DialogHeader>

      <p v-if="state.error.value" role="alert" class="text-sm text-destructive">{{ state.error.value }}</p>

      <section class="flex flex-col gap-2" :aria-label="t('bookAI.coverageTitle')" data-book-organization-coverage>
        <div class="flex items-center justify-between gap-2 text-xs text-muted-foreground">
          <h3 class="font-medium">{{ t("bookAI.coverageTitle") }}</h3>
          <span v-if="state.stats.value">{{ t("bookAI.bookCount", { count: state.stats.value.total }) }}</span>
        </div>
        <p v-if="state.statsError.value" role="alert" class="text-sm text-destructive">
          {{ t("bookAI.coverageFailed") }}
          <Button variant="ghost" size="sm" class="min-h-11 rounded-full lg:min-h-8" @click="state.refreshStats">
            {{ t("topics.retryLoad") }}
          </Button>
        </p>
        <dl v-else-if="state.stats.value" class="grid grid-cols-3 gap-2.5">
          <div
            v-for="field in (['organized', 'unorganized', 'needsAttention'] as const)"
            :key="field"
            class="min-w-0 rounded-lg border border-border/50 bg-muted/5 px-3 py-2.5"
          >
            <dt class="text-xs font-medium text-muted-foreground">{{ t(`bookAI.coverage.${field}`) }}</dt>
            <dd class="mt-1 text-lg font-semibold tabular-nums" :data-book-organization-count="field">{{ state.stats.value[field] }}</dd>
          </div>
        </dl>
        <p v-else role="status" class="text-sm text-muted-foreground">{{ t("topics.loading") }}</p>
        <p class="text-xs text-muted-foreground">{{ t(`bookAI.scope.${props.kind}`) }}</p>
      </section>

      <div v-if="state.active.value" class="flex min-w-0 flex-col gap-2 rounded-lg bg-muted/40 p-3" data-book-organization-active>
        <div class="flex min-w-0 items-center justify-between gap-3 text-sm">
          <span class="min-w-0 truncate" role="status">
            {{ t("bookAI.progress", { done: state.active.value.processed, total: state.active.value.total }) }}
          </span>
          <Button variant="ghost" size="sm" class="min-h-11 shrink-0 rounded-full lg:min-h-8" :disabled="state.busy.value || !canWrite" @click="state.cancel(state.active.value.id)">
            {{ t("topics.cancel") }}
          </Button>
        </div>
        <Progress :model-value="bookOrganizationProgressValue(state.active.value)" class="h-1" />
        <Button as-child variant="outline" size="sm" class="self-start rounded-full">
          <RouterLink :to="`/tasks/${encodeURIComponent(`book-organize:${state.active.value.id}`)}`" @click="state.dialogOpen.value = false">
            {{ t("tasks.viewTask") }}
          </RouterLink>
        </Button>
      </div>

      <div v-else class="flex min-w-0 flex-wrap items-center justify-between gap-3" data-book-organization-scope>
        <p class="w-full min-w-0 truncate text-sm font-medium sm:w-auto sm:flex-1">{{ t("bookAI.allBooks") }}</p>
        <div class="flex w-full flex-wrap items-center justify-end gap-2 sm:w-auto">
          <Button
            class="min-h-11 shrink-0 rounded-full lg:min-h-9"
            :disabled="state.busy.value || !canWrite || coverageUnavailable || !state.stats.value?.unorganized"
            data-book-organize-unorganized
            @click="state.start('unorganized')"
          >
            {{ t("bookAI.startUnorganized", { count: state.stats.value?.unorganized ?? 0 }) }}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                size="icon"
                class="size-11 rounded-full lg:size-9"
                :aria-label="t('topics.scopeActions')"
                :disabled="state.busy.value || !canWrite || coverageUnavailable || !state.stats.value?.total"
              >
                <MoreHorizontal aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuGroup>
                <DropdownMenuItem
                  :disabled="state.busy.value || !canWrite || coverageUnavailable || !state.stats.value?.total"
                  @select="state.start('all')"
                >
                  {{ t("bookAI.reorganizeAll") }}
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        <p
          v-if="state.stats.value && state.stats.value.total > 0 && !state.stats.value.unorganized && !state.stats.value.needsAttention"
          role="status"
          class="w-full text-xs text-muted-foreground"
        >
          {{ t("bookAI.allOrganized") }}
        </p>
        <p v-if="!isServerLocal" class="w-full text-xs text-muted-foreground">{{ t("bookAI.localOnly") }}</p>
        <p v-else-if="!writeEnabled" class="w-full text-xs text-muted-foreground">{{ t("topics.errors.AI_PERMISSION_REQUIRED") }}</p>
      </div>

      <section v-if="state.stats.value?.needsAttention || issuesOpen" class="flex min-w-0 flex-col gap-2" :aria-label="t('bookAI.issuesTitle')" data-book-organization-issues>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-medium">{{ t("bookAI.issuesTitle", { count: state.stats.value?.needsAttention ?? 0 }) }}</h3>
          <Button v-if="!issuesOpen" variant="outline" size="sm" class="min-h-11 rounded-full lg:min-h-8" @click="showIssues()">
            {{ t("topics.viewIssues") }}
          </Button>
          <Button v-else variant="ghost" size="sm" class="min-h-11 rounded-full lg:min-h-8" @click="issuesOpen = false">
            {{ t("topics.leaveForLater") }}
          </Button>
        </div>
        <template v-if="issuesOpen">
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="outline"
              size="sm"
              class="min-h-11 rounded-full lg:min-h-8"
              :disabled="state.busy.value || Boolean(state.active.value) || !canWrite || coverageUnavailable || !state.stats.value?.needsAttention"
              data-book-retry-issues
              @click="state.start('issues')"
            >
              {{ t("bookAI.retryIssues") }}
            </Button>
            <Button variant="ghost" size="sm" class="min-h-11 rounded-full lg:min-h-8" :disabled="issuesLoading" @click="showIssues()">
              {{ t("topics.retryLoad") }}
            </Button>
          </div>
          <p v-if="issuesError" role="alert" class="text-xs text-destructive">{{ t("topics.loadFailed") }}</p>
          <ul class="flex max-h-60 flex-col overflow-y-auto overscroll-contain rounded-lg border border-border/60" data-book-organization-issue-list>
            <li v-for="item in issues" :key="item.bookId" class="flex min-w-0 flex-wrap items-center gap-2 border-b border-border/60 p-3 last:border-0">
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <RouterLink :to="{ name: detailRouteName, params: { id: item.bookId } }" class="break-words text-sm font-medium hover:underline" @click="state.dialogOpen.value = false">
                  {{ item.title }}
                </RouterLink>
                <p class="break-words text-xs text-muted-foreground">{{ bookOrganizationErrorText(item.reason) }}</p>
              </div>
            </li>
          </ul>
          <Button v-if="issuesMore" variant="ghost" size="sm" class="self-end rounded-full" :disabled="issuesLoading" @click="showIssues(true)">
            {{ t("topics.loadMore") }}
          </Button>
        </template>
      </section>

      <section v-if="state.jobs.value.length" class="flex min-w-0 flex-col gap-2" data-book-organization-history>
        <h3 class="text-sm font-medium">{{ t("bookAI.historyTitle") }}</h3>
        <ul class="flex max-h-60 flex-col overflow-y-auto overscroll-contain rounded-lg border border-border/60">
          <li
            v-for="job in state.jobs.value"
            :key="job.id"
            class="flex min-w-0 flex-wrap items-center justify-between gap-2 border-b border-border/60 px-3 py-2 text-xs last:border-0"
          >
            <div class="flex min-w-0 items-center gap-2">
              <span class="shrink-0 tabular-nums text-muted-foreground">{{ formatStartedAt(job.createdAt) }}</span>
              <span class="truncate">{{ t("bookAI.bookCount", { count: job.total }) }}</span>
              <Badge variant="outline">{{ t(`tasks.states.${job.status === 'completed' ? 'succeeded' : job.status === 'partial_failed' ? 'partial' : job.status}`) }}</Badge>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <Button
                v-if="!isBookOrganizationActive(job) && job.failed > 0 && canWrite"
                variant="ghost"
                size="sm"
                class="h-7 rounded-full px-2 text-xs"
                :disabled="state.busy.value || Boolean(state.active.value)"
                @click="state.retry(job.id)"
              >
                {{ t("topics.retry") }}
              </Button>
              <Button as-child variant="ghost" size="sm" class="h-7 rounded-full px-2 text-xs">
                <RouterLink :to="`/tasks/${encodeURIComponent(`book-organize:${job.id}`)}`" @click="state.dialogOpen.value = false">
                  {{ t("tasks.viewTask") }}
                </RouterLink>
              </Button>
            </div>
          </li>
        </ul>
      </section>
    </DialogContent>
  </Dialog>
</template>
