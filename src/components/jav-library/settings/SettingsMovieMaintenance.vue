<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { ArrowRight, FolderSearch, LoaderCircle, Wrench } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { HttpClientError } from "@/api/http-client"
import type { DirectoryRepairReport, LibraryPathDTO } from "@/api/types"
import { useLibraryService } from "@/services/library-service"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"

const props = defineProps<{ paths: readonly LibraryPathDTO[]; supported: boolean }>()
const library = useLibraryService()
const { t } = useI18n()
const selected = ref("")
const path = computed(() => props.paths.find((p) => p.id === selected.value))
const busy = ref(false)
const error = ref("")
const report = ref<DirectoryRepairReport>()
const applied = ref(false)
const items = computed(() => report.value?.items ?? [])
const counts = computed(() => {
  let videos = 0, images = 0, skipped = 0
  for (const item of items.value) {
    if (["failed", "blocked", "unknown"].includes(item.status)) {
      skipped++
      continue
    }
    if (item.target) videos++
    images += item.images ?? 0
  }
  return { videos, images, skipped }
})

watch(() => props.paths, (paths) => {
  if (!paths.some((p) => p.id === selected.value)) selected.value = paths[0]?.id ?? ""
}, { immediate: true })
watch([selected, () => path.value?.path], () => {
  report.value = undefined
  error.value = ""
})

async function run(apply: boolean) {
  const root = path.value
  const previewId = apply ? report.value?.previewId : undefined
  if (busy.value || !root || !props.supported || (apply && (!previewId || applied.value))) return
  busy.value = true
  error.value = ""
  try {
    const result = await library.repairMovieDirectory(root.id, previewId)
    if (root.id !== selected.value || root.path !== path.value?.path) return
    applied.value = apply
    report.value = result
  } catch (err) {
    report.value = undefined
    error.value = err instanceof HttpClientError && err.status === 409 ? "changed" : "error"
  } finally {
    busy.value = false
  }
}

function close() {
  if (!busy.value) report.value = undefined
}
</script>

<template>
  <Card class="gap-2">
    <CardHeader class="flex flex-row items-center gap-2.5 pb-0">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary">
        <Wrench class="size-[1.15rem]" aria-hidden="true" />
      </span>
      <CardTitle class="flex flex-wrap items-center gap-2 text-lg tracking-tight">
        {{ t("settings.directoryRepair.section") }}
        <SettingsScopeBadge scope="server" />
      </CardTitle>
    </CardHeader>
    <CardContent class="pt-0">
      <div class="flex flex-col gap-3 rounded-2xl border border-border/50 bg-muted/5 p-4">
        <div class="flex flex-col gap-1">
          <h3 class="text-sm font-semibold">{{ t("settings.directoryRepair.title") }}</h3>
          <p class="text-sm text-muted-foreground">{{ t("settings.directoryRepair.hint") }}</p>
        </div>
        <p v-if="!supported || !paths.length" class="text-sm text-muted-foreground">
          {{ t(!supported ? "settings.directoryRepair.requiresServer" : "settings.defaultImportPathNone") }}
        </p>
        <div v-else class="flex min-w-0 flex-col gap-2 sm:flex-row">
          <Select v-model="selected" :disabled="busy">
            <SelectTrigger class="w-full min-w-0 sm:flex-1" size="sm" :aria-label="t('settings.directoryRepair.path')">
              <SelectValue class="min-w-0 truncate" :title="path?.path" />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem v-for="p in paths" :key="p.id" :value="p.id" :title="p.path">
                  <span class="truncate">{{ p.title ? p.title + " · " : "" }}{{ p.path }}</span>
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
          <Button size="sm" :disabled="busy || !path" @click="run(false)">
            <LoaderCircle v-if="busy" data-icon="inline-start" class="motion-safe:animate-spin" aria-hidden="true" />
            <FolderSearch v-else data-icon="inline-start" aria-hidden="true" />
            {{ t("settings.directoryRepair.preview") }}
          </Button>
        </div>
        <p v-if="error" role="alert" class="text-sm text-destructive">{{ t(`settings.directoryRepair.${error}`) }}</p>
      </div>
    </CardContent>

    <Dialog :open="!!report" @update:open="!$event && close()">
      <DialogContent class="flex max-h-[85dvh] flex-col sm:max-w-2xl" :show-close-button="!busy">
        <DialogHeader class="min-w-0">
          <DialogTitle>
            {{ t(applied ? "settings.directoryRepair.result" : "settings.directoryRepair.preview") }}
          </DialogTitle>
          <DialogDescription class="break-all">{{ path?.path }}</DialogDescription>
        </DialogHeader>
        <div aria-live="polite" class="flex flex-col gap-1 text-sm">
          <p class="font-medium tabular-nums">
            {{ t(applied ? "settings.directoryRepair.done" : "settings.directoryRepair.summary", counts) }}
          </p>
          <p v-if="!items.length" class="text-muted-foreground">{{ t("settings.directoryRepair.empty") }}</p>
          <p v-else-if="!applied" class="text-muted-foreground">{{ t("settings.directoryRepair.policy") }}</p>
        </div>
        <ul v-if="items.length" class="min-h-0 divide-y divide-border/60 overflow-y-auto rounded-xl border">
          <li v-for="item in items" :key="item.source" class="flex flex-col gap-1 px-3 py-2.5 text-sm">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="min-w-0 break-all font-medium">{{ item.source }}</span>
              <Badge :variant="['ready', 'relink'].includes(item.status) ? 'secondary'
                : ['moved', 'linked'].includes(item.status) ? 'success' : 'warning'">
                {{ t(`settings.directoryRepair.status.${item.status}`) }}
              </Badge>
            </div>
            <div v-if="item.target" class="flex items-start gap-1.5 text-muted-foreground">
              <ArrowRight aria-hidden="true" class="mt-0.5 size-4 shrink-0" />
              <span class="break-all">{{ item.target }}</span>
            </div>
            <p v-if="item.images && item.status !== 'failed'" class="text-xs text-muted-foreground">
              {{ t("settings.directoryRepair.images", { count: item.images }) }}
            </p>
            <p v-if="item.unresolved" class="text-xs text-muted-foreground">
              {{ t("settings.directoryRepair.unresolved", { count: item.unresolved }) }}
            </p>
            <p v-if="item.subtitleWarning" class="text-xs text-destructive">{{ t("settings.directoryRepair.subtitle") }}</p>
          </li>
        </ul>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="close">{{ t("settings.directoryRepair.close") }}</Button>
          <Button v-if="!applied && (counts.videos || counts.images)" :disabled="busy" @click="run(true)">
            <LoaderCircle v-if="busy" data-icon="inline-start" class="motion-safe:animate-spin" aria-hidden="true" />
            {{ t(busy ? "settings.directoryRepair.running" : "settings.directoryRepair.confirm") }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </Card>
</template>
