<script setup lang="ts">
import { useI18n } from "vue-i18n"
import type { DesktopProxyMode } from "../../electron/desktop-contract"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { proxyMessages } from "./proxy-messages"

const { t } = useI18n({ useScope: "local", messages: proxyMessages })
const mode = defineModel<DesktopProxyMode>("mode", { required: true })
const url = defineModel<string>("url", { required: true })
defineProps<{ disabled: boolean; inline?: boolean }>()
</script>

<template>
  <Field class="flex-wrap gap-2" :orientation="inline ? 'horizontal' : 'vertical'">
    <FieldLabel for="desktop-proxy-mode">{{ t('proxyMode') }}</FieldLabel>
    <Select v-model="mode" :disabled="disabled">
      <SelectTrigger id="desktop-proxy-mode" :class="inline ? 'min-w-36' : 'w-full'"><SelectValue /></SelectTrigger>
      <SelectContent>
        <SelectItem value="system">{{ t('proxySystem') }}</SelectItem>
        <SelectItem value="direct">{{ t('proxyDirect') }}</SelectItem>
        <SelectItem value="manual">{{ t('proxyManual') }}</SelectItem>
      </SelectContent>
    </Select>
  </Field>
  <Field v-if="mode === 'manual'" class="gap-2">
    <FieldLabel for="desktop-proxy-url">{{ t('proxyAddress') }}</FieldLabel>
    <Input id="desktop-proxy-url" v-model="url" placeholder="http://127.0.0.1:7890" :disabled="disabled" :maxlength="2048" :spellcheck="false" autocomplete="off" required />
    <p class="text-xs leading-relaxed text-muted-foreground">{{ t('proxyHint') }}</p>
  </Field>
</template>
