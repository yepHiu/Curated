<script setup lang="ts">
import type { ComputedRef, Ref } from "vue"
import { computed, ref, unref } from "vue"
import BatchActionLayout from "@/components/jav-library/BatchActionLayout.vue"
import CuratedFramesBatchActionBar from "@/components/jav-library/CuratedFramesBatchActionBar.vue"
import CuratedFramesLibrary from "@/components/jav-library/CuratedFramesLibrary.vue"

const useWebApi = import.meta.env.VITE_USE_WEB_API === "true"

type CuratedFramesLibraryExpose = {
  batchMode: Ref<boolean>
  isEmpty: ComputedRef<boolean>
  selectedFrameIds: Ref<string[]>
  exportBusy: Ref<boolean>
  batchDeleteBusy: Ref<boolean>
  exportToolbarError: Ref<string>
  clearExportSelection: () => void
  copySelectedForAgent: () => void
  copySelectedFrameIds: () => Promise<void>
  deleteSelectedFrames: () => void
  exportSelected: () => void | Promise<void>
  exportSelectedWatermarked: () => void | Promise<void>
}

const curatedLibRef = ref<CuratedFramesLibraryExpose | null>(null)

const showCuratedBatchBar = computed(() => {
  const c = curatedLibRef.value
  if (!c) return false
  return unref(c.batchMode) && !unref(c.isEmpty)
})

const batchSelectedCount = computed(() => unref(curatedLibRef.value?.selectedFrameIds)?.length ?? 0)

const batchExportBusy = computed(() => unref(curatedLibRef.value?.exportBusy) ?? false)
const batchDeleteBusy = computed(() => unref(curatedLibRef.value?.batchDeleteBusy) ?? false)

const batchExportError = computed(() => unref(curatedLibRef.value?.exportToolbarError) ?? "")

function onCuratedBatchClear() {
  curatedLibRef.value?.clearExportSelection()
}

function onCuratedBatchExport() {
  void curatedLibRef.value?.exportSelected()
}

function onCuratedBatchExportWatermarked() {
  void curatedLibRef.value?.exportSelectedWatermarked()
}

function onCuratedBatchDeleteSelected() {
  curatedLibRef.value?.deleteSelectedFrames()
}
</script>

<template>
  <BatchActionLayout
    data-page-overlay="frames"
    class="w-full py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]"
  >
    <CuratedFramesLibrary ref="curatedLibRef" class="min-h-0 min-w-0 flex-1" />

    <template v-if="showCuratedBatchBar" #toolbar>
      <CuratedFramesBatchActionBar
        :selected-count="batchSelectedCount"
        :export-busy="batchExportBusy"
        :delete-busy="batchDeleteBusy"
        :use-web-api="useWebApi"
        :export-error="batchExportError"
        @clear-selection="onCuratedBatchClear"
        @copy-agent="curatedLibRef?.copySelectedForAgent()"
        @copy-ids="curatedLibRef?.copySelectedFrameIds()"
        @delete-selected="onCuratedBatchDeleteSelected"
        @export="onCuratedBatchExport"
        @export-watermarked="onCuratedBatchExportWatermarked"
      />
    </template>
  </BatchActionLayout>
</template>
