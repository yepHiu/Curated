<script setup lang="ts">
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { useI18n } from "vue-i18n"
import { Layers } from "lucide-vue-next"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Switch } from "@/components/ui/switch"

const props = defineProps<{
  kind: "comic" | "photo"
  enabled: boolean
  busy: boolean
  error: string
  switchTitle: string
  switchDesc: string
  syncingText: string
}>()

const emit = defineEmits<{
  change: [value: boolean]
}>()

const { t } = useI18n()
</script>

<template>
  <Card
    class="gap-2"
    v-bind="props.kind === 'comic' ? { 'data-comic-auto-watch-card': '' } : { 'data-photo-auto-watch-card': '' }"
  >
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
      <span
        class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"
        aria-hidden="true"
      >
        <Layers class="size-4" />
      </span>
      <SettingsHint :text="t('settings.organizeDesc')">
        <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
          <span>{{ t("settings.organizeTitle") }}</span>
          <SettingsScopeBadge scope="server" />
        </CardTitle>
      </SettingsHint>
    </CardHeader>
    <CardContent class="flex flex-col gap-3 pt-0">
      <div
        v-bind="props.kind === 'comic' ? { 'data-comic-auto-watch': '' } : { 'data-photo-auto-watch': '' }"
        class="flex items-center justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 p-4"
        :aria-busy="props.busy"
      >
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <SettingsHint :text="props.switchDesc">
            <p class="text-sm font-semibold text-foreground">
              {{ props.switchTitle }}
            </p>
          </SettingsHint>
          <p
            v-if="props.busy"
            class="text-xs text-muted-foreground motion-safe:animate-pulse"
          >
            {{ props.syncingText }}
          </p>
        </div>
        <Switch
          v-bind="props.kind === 'comic' ? { 'data-comic-auto-watch-switch': '' } : { 'data-photo-auto-watch-switch': '' }"
          class="motion-safe:transition-colors motion-safe:duration-200"
          :model-value="props.enabled"
          :disabled="props.busy"
          :aria-label="props.switchTitle"
          @update:model-value="emit('change', $event)"
        />
      </div>
      <p v-if="props.error" class="text-sm text-destructive">{{ props.error }}</p>
    </CardContent>
  </Card>
</template>
