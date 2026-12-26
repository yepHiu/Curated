<script setup lang="ts">
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { computed } from "vue"
import { HardDrive } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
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

const props = defineProps<{
  kind: "comic" | "photo"
  maxBytes: number
  presets: readonly { maxBytes: number; label: string }[]
  saving: boolean
  error: string
  title: string
  desc: string
  limitLabel: string
  limitDesc: string
  syncingText: string
  showCleanup?: boolean
  usageText?: string
  cleanupLabel?: string
  cleaningLabel?: string
  cleanupBusy?: boolean
}>()

const emit = defineEmits<{
  changeMaxBytes: [maxBytes: number]
  cleanup: []
}>()

const modelValue = computed(() => String(props.maxBytes))

function onPreset(value: unknown) {
  if (typeof value !== "string") return
  const next = Number(value)
  if (Number.isFinite(next)) {
    emit("changeMaxBytes", next)
  }
}
</script>

<template>
  <Card
    v-bind="props.kind === 'comic' ? { 'data-comic-cache': '' } : { 'data-photo-cache': '' }"
    class="gap-2"
    :aria-busy="props.saving || Boolean(props.cleanupBusy)"
  >
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
      <span
        class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"
        aria-hidden="true"
      >
        <HardDrive class="size-4" />
      </span>
      <SettingsHint :text="props.desc">
        <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
          <span>{{ props.title }}</span>
          <SettingsScopeBadge scope="server" />
        </CardTitle>
      </SettingsHint>
    </CardHeader>
    <CardContent class="flex flex-col gap-3 pt-0">
      <div class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex min-w-0 flex-col gap-1">
          <SettingsHint :text="props.limitDesc">
            <p class="text-sm font-semibold text-foreground">
              {{ props.limitLabel }}
            </p>
          </SettingsHint>
        </div>
        <Select :model-value="modelValue" :disabled="props.saving" @update:model-value="onPreset">
          <SelectTrigger
            size="sm"
            class="h-9 w-full min-w-[11rem] shrink-0 rounded-xl border-border/50 sm:w-44"
            :aria-label="props.limitLabel"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="end" class="rounded-xl border-border/50">
            <SelectItem
              v-for="preset in props.presets"
              :key="preset.maxBytes"
              :value="String(preset.maxBytes)"
            >
              {{ preset.label }}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div
        v-if="props.showCleanup"
        class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between"
      >
        <p class="text-xs leading-relaxed text-muted-foreground sm:text-sm">
          {{ props.usageText }}
        </p>
        <Button
          type="button"
          size="sm"
          variant="outline"
          class="h-8 shrink-0 self-end sm:self-auto"
          :disabled="props.cleanupBusy"
          @click="emit('cleanup')"
        >
          {{ props.cleanupBusy ? props.cleaningLabel : props.cleanupLabel }}
        </Button>
      </div>

      <p v-if="props.saving" class="text-xs text-muted-foreground motion-safe:animate-pulse">
        {{ props.syncingText }}
      </p>
      <p v-if="props.error" class="text-sm text-destructive">{{ props.error }}</p>
    </CardContent>
  </Card>
</template>
