<script setup lang="ts">
import type { Component } from "vue"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"

defineProps<{ title: string, icon: Component }>()
</script>

<template>
  <Card class="gap-2">
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 pb-0">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary" aria-hidden="true">
        <component :is="icon" class="size-[1.15rem]" />
      </span>
      <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
        <span>{{ title }}</span>
        <SettingsScopeBadge scope="server" />
      </CardTitle>
      <div v-if="$slots.action" class="col-span-2 sm:col-span-1 sm:col-start-3 sm:row-start-1">
        <slot name="action" />
      </div>
    </CardHeader>
    <CardContent class="flex flex-col gap-3 pt-0">
      <slot />
    </CardContent>
  </Card>
</template>
