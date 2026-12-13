<script setup lang="ts">
import type { ComputedRef, Ref } from "vue"
import { computed, ref, unref } from "vue"
import CuratedFramesBatchActionBar from "@/components/jav-library/CuratedFramesBatchActionBar.vue"
import CuratedFramesLibrary from "@/components/jav-library/CuratedFramesLibrary.vue"

const useWebApi = import.meta.env.VITE_USE_WEB_API === "true"

type CuratedFramesLibraryExpose = {
  batchMode: Ref<boolean>
  isEmpty: ComputedRef<boolean>
  selectedFrameIds: Ref<string[]>
  exportBusy: Ref<boolean>
  batchDeleteBusy: Ref<boolean>
  batchShowSelectVisible: ComputedRef<boolean>
  exportToolbarError: Ref<string>
  exitBatchMode: () => void
  clearExportSelection: () => void
  selectAllVisibleUpTo20: () => void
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

const batchShowSelectVisible = computed(() => unref(curatedLibRef.value?.batchShowSelectVisible) ?? false)

const batchExportError = computed(() => unref(curatedLibRef.value?.exportToolbarError) ?? "")

function onCuratedBatchExit() {
  curatedLibRef.value?.exitBatchMode()
}

function onCuratedBatchClear() {
  curatedLibRef.value?.clearExportSelection()
}

function onCuratedBatchSelectAllVisible() {
  curatedLibRef.value?.selectAllVisibleUpTo20()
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
  <div
    data-page-overlay="frames"
    class="flex h-full min-h-0 w-full min-w-0 flex-1 flex-col gap-3 overflow-hidden py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]"
  >
    <CuratedFramesLibrary ref="curatedLibRef" class="min-h-0 min-w-0 flex-1" />

    <div v-if="showCuratedBatchBar" class="mx-auto w-full max-w-[120rem] shrink-0 px-(--app-page-gutter)">
      <CuratedFramesBatchActionBar
        :selected-count="batchSelectedCount"
        :export-busy="batchExportBusy"
        :delete-busy="batchDeleteBusy"
        :show-select-visible="batchShowSelectVisible"
        :use-web-api="useWebApi"
        :export-error="batchExportError"
        @exit="onCuratedBatchExit"
        @clear-selection="onCuratedBatchClear"
        @select-all-visible="onCuratedBatchSelectAllVisible"
        @delete-selected="onCuratedBatchDeleteSelected"
        @export="onCuratedBatchExport"
        @export-watermarked="onCuratedBatchExportWatermarked"
      />
    </div>
  </div>
</template>
