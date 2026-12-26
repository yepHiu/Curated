<script setup lang="ts">
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { PanelsTopLeft } from "lucide-vue-next"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

type ViewerMode = "page" | "scroll"
type ViewerFit = "contain" | "width"
type ViewerDirection = "ltr" | "rtl"

const props = defineProps<{
  kind: "comic" | "photo"
  mode: ViewerMode
  fit: ViewerFit
  direction: ViewerDirection
  saving: boolean
  error: string
  title: string
  desc: string
  modeLabel: string
  modePageLabel: string
  modeScrollLabel: string
  fitLabel: string
  fitContainLabel: string
  fitWidthLabel: string
  directionLabel: string
  directionLtrLabel: string
  directionRtlLabel: string
  syncingText: string
}>()

const emit = defineEmits<{
  patch: [patch: { mode?: ViewerMode; fit?: ViewerFit; direction?: ViewerDirection }]
}>()

function cardAttrs() {
  return props.kind === "comic" ? { "data-comic-reader": "" } : { "data-photo-viewer": "" }
}

function listAttrs() {
  return props.kind === "comic"
    ? { "data-comic-reader-settings-list": "" }
    : { "data-photo-viewer-settings-list": "" }
}

function rowAttrs(field: "mode" | "fit" | "direction") {
  return props.kind === "comic"
    ? { "data-comic-reader-setting-row": field }
    : { "data-photo-viewer-setting-row": field }
}

function labelAttrs() {
  return props.kind === "comic"
    ? { "data-comic-reader-setting-label": "" }
    : { "data-photo-viewer-setting-label": "" }
}

function triggerAttrs() {
  return props.kind === "comic"
    ? { "data-comic-reader-setting-trigger": "" }
    : { "data-photo-viewer-setting-trigger": "" }
}

function onMode(value: unknown) {
  if (value === "page" || value === "scroll") {
    emit("patch", { mode: value })
  }
}

function onFit(value: unknown) {
  if (value === "contain" || value === "width") {
    emit("patch", { fit: value })
  }
}

function onDirection(value: unknown) {
  if (value === "ltr" || value === "rtl") {
    emit("patch", { direction: value })
  }
}
</script>

<template>
  <Card
    v-bind="cardAttrs()"
    class="gap-2"
    :aria-busy="props.saving"
  >
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
      <span
        class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"
        aria-hidden="true"
      >
        <PanelsTopLeft class="size-4" />
      </span>
      <SettingsHint :text="props.desc">
        <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
          <span>{{ props.title }}</span>
          <SettingsScopeBadge scope="server" />
        </CardTitle>
      </SettingsHint>
    </CardHeader>
    <CardContent class="flex flex-col gap-3 pt-0">
      <div v-bind="listAttrs()" class="flex flex-col gap-3">
        <div
          v-bind="rowAttrs('mode')"
          class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between"
        >
          <p v-bind="labelAttrs()" class="min-w-0 text-sm font-semibold text-foreground">
            {{ props.modeLabel }}
          </p>
          <Select :model-value="props.mode" :disabled="props.saving" @update:model-value="onMode">
            <SelectTrigger
              v-bind="triggerAttrs()"
              size="sm"
              class="h-9 w-full min-w-[11rem] shrink-0 rounded-xl border-border/50 sm:w-44"
              :aria-label="props.modeLabel"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end" class="rounded-xl border-border/50">
              <SelectItem value="page">{{ props.modePageLabel }}</SelectItem>
              <SelectItem value="scroll">{{ props.modeScrollLabel }}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div
          v-bind="rowAttrs('fit')"
          class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between"
        >
          <p v-bind="labelAttrs()" class="min-w-0 text-sm font-semibold text-foreground">
            {{ props.fitLabel }}
          </p>
          <Select :model-value="props.fit" :disabled="props.saving" @update:model-value="onFit">
            <SelectTrigger
              v-bind="triggerAttrs()"
              size="sm"
              class="h-9 w-full min-w-[11rem] shrink-0 rounded-xl border-border/50 sm:w-44"
              :aria-label="props.fitLabel"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end" class="rounded-xl border-border/50">
              <SelectItem value="contain">{{ props.fitContainLabel }}</SelectItem>
              <SelectItem value="width">{{ props.fitWidthLabel }}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div
          v-bind="rowAttrs('direction')"
          class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between"
        >
          <p v-bind="labelAttrs()" class="min-w-0 text-sm font-semibold text-foreground">
            {{ props.directionLabel }}
          </p>
          <Select
            :model-value="props.direction"
            :disabled="props.saving"
            @update:model-value="onDirection"
          >
            <SelectTrigger
              v-bind="triggerAttrs()"
              size="sm"
              class="h-9 w-full min-w-[11rem] shrink-0 rounded-xl border-border/50 sm:w-44"
              :aria-label="props.directionLabel"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end" class="rounded-xl border-border/50">
              <SelectItem value="ltr">{{ props.directionLtrLabel }}</SelectItem>
              <SelectItem value="rtl">{{ props.directionRtlLabel }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <p v-if="props.saving" class="text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ props.syncingText }}
      </p>
      <p v-if="props.error" class="text-sm text-destructive">{{ props.error }}</p>
    </CardContent>
  </Card>
</template>
