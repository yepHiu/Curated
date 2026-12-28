<script setup lang="ts">
import { defineAsyncComponent, watch } from "vue"
import DevEnvironmentBadge from "@/components/dev/DevEnvironmentBadge.vue"

const ControlBoardOverlay = defineAsyncComponent(() => import("./ControlBoardOverlay.vue"))
const open = defineModel<boolean>("open", { required: true })
defineProps<{ inspecting: boolean }>()
const emit = defineEmits<{ inspect: []; showDebugTools: [] }>()
watch(open, isOpen => {
  if (!isOpen) requestAnimationFrame(() => {
    document.querySelector<HTMLElement>("[data-control-board-trigger]")?.focus({ preventScroll: true })
  })
}, { flush: "post" })
</script>

<template>
  <DevEnvironmentBadge
    v-show="!inspecting && !open"
    @show-debug-tools="emit('showDebugTools')"
    @inspect="emit('inspect')"
    @open-control-board="open = true"
  />
  <ControlBoardOverlay v-if="open" v-model:open="open" />
</template>
