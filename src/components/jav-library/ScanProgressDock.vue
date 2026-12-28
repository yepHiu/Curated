<script setup lang="ts">
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"
import ScanProgressDockView from "./ScanProgressDockView.vue"

const tracker = useScanTaskTracker()
</script>

<template>
  <ScanProgressDockView
    :progress-task="tracker.progressTask.value"
    :progress-poll-error="tracker.progressPollError.value"
    @dismiss="tracker.dismiss"
  />
</template>
