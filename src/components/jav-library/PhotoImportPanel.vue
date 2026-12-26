<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import type { PhotoImportUploadProgress } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import MediaImportPanel from "./MediaImportPanel.vue"

const props = defineProps<{ active: boolean }>()
const emit = defineEmits<{ busy: [value: boolean]; completed: [] }>()
const { t } = useI18n()
const service = usePhotoLibraryService()
const tracker = useScanTaskTracker()
const files = ref<File[]>([])
const busy = ref(false)
const error = ref("")
const skipped = ref(0)
const progress = ref<PhotoImportUploadProgress | null>(null)
const target = computed(() => service.photoLibraryPaths.value.find(path => path.id === service.defaultPhotoImportLibraryPathId.value))
const canSubmit = computed(() => service.photoLibraryEnabled.value && !!target.value && files.value.length > 0 && !busy.value)
watch(busy, value => emit("busy", value), { flush: "sync" })
watch(() => props.active, async value => {
  if (value) {
    try { await service.refreshSettings() } catch (cause) { error.value = errorText(cause) }
  }
}, { immediate: true })

/** Only ZIP/CBZ files enter this independent photo upload. */
function addFiles(incoming: File[]) {
  error.value = ""
  skipped.value = 0
  for (const file of incoming) {
    const duplicate = files.value.some(item => item.name === file.name && item.size === file.size && item.lastModified === file.lastModified)
    if (!/\.(zip|cbz)$/i.test(file.name) || duplicate) {
      skipped.value++
      continue
    }
    files.value.push(file)
  }
}

function clearSelection() {
  files.value = []
  skipped.value = 0
  progress.value = null
  error.value = ""
}

function errorText(cause: unknown) { return cause instanceof Error ? cause.message : t("import.failedMessage") }

/** Upload first, then follow the independent photo scan; failed files stay reviewable. */
async function submit() {
  if (!canSubmit.value) return
  busy.value = true
  error.value = ""
  progress.value = null
  try {
    const task = await service.importPhotos(files.value, { onUploadProgress: value => { progress.value = value } })
    const scanTaskId = task?.metadata?.scanTaskId
    if (typeof scanTaskId === "string" && scanTaskId) tracker.start(scanTaskId)
    if (task && task.status !== "completed") {
      error.value = t("import.photoResultError", { completed: task.metadata?.completedFiles ?? 0, failed: task.metadata?.failedFiles ?? 0, message: task.errorMessage || task.message || "" })
      return
    }
    pushAppToast(t("import.queuedToast"), { variant: "success", durationMs: 2600 })
    clearSelection()
    emit("completed")
  } catch (cause) { error.value = errorText(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <MediaImportPanel
    data-photo-import-panel
    kind="photo"
    :path="target?.path"
    :files="files"
    :skipped="skipped"
    :busy="busy"
    :progress="progress"
    :error="error"
    :can-submit="canSubmit"
    @add="addFiles"
    @remove="files.splice($event, 1)"
    @clear="clearSelection"
    @submit="submit"
  />
</template>
