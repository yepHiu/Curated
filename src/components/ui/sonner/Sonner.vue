<script lang="ts" setup>
import type { ToasterProps } from "vue-sonner"
import { CircleCheckIcon, InfoIcon, Loader2Icon, OctagonXIcon, TriangleAlertIcon, XIcon } from "lucide-vue-next"
import { Toaster as Sonner } from "vue-sonner"
import { cn } from "@/lib/utils"

const props = withDefaults(defineProps<ToasterProps>(), {
  theme: undefined,
  position: "top-right",
  closeButton: true,
  visibleToasts: 4,
  expand: true,
  richColors: true,
  toastOptions: () => ({
    duration: 4500,
    closeButton: true,
    dismissible: true,
  }),
})
</script>

<template>
  <Sonner
    :class="
      cn(
        'toaster group pointer-events-auto z-[110] !top-4 !right-4',
        props.class,
      )
    "
    :style="{
      '--normal-bg': 'var(--glass-panel)',
      '--normal-text': 'var(--popover-foreground)',
      '--normal-border': 'var(--border)',
      '--border-radius': 'calc(var(--radius) + 6px)',
    }"
    v-bind="props"
  >
    <template #success-icon>
      <CircleCheckIcon class="size-4" />
    </template>
    <template #info-icon>
      <InfoIcon class="size-4" />
    </template>
    <template #warning-icon>
      <TriangleAlertIcon class="size-4" />
    </template>
    <template #error-icon>
      <OctagonXIcon class="size-4" />
    </template>
    <template #loading-icon>
      <div>
        <Loader2Icon class="size-4 animate-spin" />
      </div>
    </template>
    <template #close-icon>
      <XIcon class="size-4" />
    </template>
  </Sonner>
</template>
