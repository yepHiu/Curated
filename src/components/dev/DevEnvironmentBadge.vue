<script setup lang="ts">
import { onMounted, ref } from "vue"
import { RouterLink, useRouter } from "vue-router"
import { useI18n } from "vue-i18n"
import { devRemoteSimulation } from "@/lib/dev-remote-simulation"

const triggerClass = "pointer-events-auto select-none rounded-md border border-border bg-background px-2 py-1 text-[0.65rem] font-bold tracking-widest text-muted-foreground uppercase shadow-sm transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
const { locale } = useI18n()
const isDev = import.meta.env.DEV
const isTest = import.meta.env.MODE === "desktop-test"
const emit = defineEmits<{
  showDebugTools: []
  inspect: []
}>()

const router = useRouter()
const badge = ref<HTMLElement>()
onMounted(() => {
  if (router.options.history.state.forward === "/control-board") {
    badge.value?.querySelector<HTMLElement>("[data-control-board-trigger]")?.focus({ preventScroll: true })
  }
})
</script>

<template>
  <div
    v-if="isDev || isTest"
    ref="badge"
    :data-desktop-test-tools="isTest ? '' : undefined"
    class="pointer-events-none fixed right-3 bottom-3 z-40 flex items-center gap-1.5 lg:bottom-1"
    aria-label="Development environment"
  >
    <span
      v-if="isDev"
      class="select-none rounded-md border border-amber-500/40 bg-amber-500/15 px-2 py-1 font-mono text-[0.65rem] font-bold tracking-widest text-amber-800 uppercase shadow-sm dark:border-amber-400/35 dark:bg-amber-400/10 dark:text-amber-300"
      aria-hidden="true"
    >
      dev
    </span>
    <button
      v-if="isDev"
      type="button"
      :class="triggerClass"
      class="font-mono"
      data-dev-debug-trigger
      aria-label="Open debug tools"
      aria-haspopup="dialog"
      @click="emit('showDebugTools')"
    >
      debug{{ devRemoteSimulation ? " · remote" : "" }}
    </button>
    <button
      type="button"
      :class="triggerClass"
      data-control-inspector
      aria-keyshortcuts="Alt+Shift+M"
      :title="$t('inspector.measure') + ' · Alt ⇧ M'"
      @click="emit('inspect')"
    >
      {{ $t("inspector.measure") }}
    </button>
    <RouterLink
      to="/control-board"
      :class="triggerClass"
      data-control-board-trigger
    >
      {{ locale === "en" ? "Control board" : locale === "ja" ? "コントロールボード" : "控件画板" }}
    </RouterLink>
  </div>
</template>
