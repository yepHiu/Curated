<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { FilePlus2, FolderInput, UploadCloud, X } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Progress } from "@/components/ui/progress"
import { formatImportBytes, relativePathForFile } from "@/lib/media-import"
import ImportTargetPath from "./ImportTargetPath.vue"

const props = defineProps<{
  kind: "movie" | "comic" | "photo"
  path?: string
  storageWarning?: string
  files: File[]
  skipped: number
  busy: boolean
  progress: { loaded: number; total: number; percent: number } | null
  error: string
  canSubmit: boolean
}>()
const emit = defineEmits<{
  add: [files: File[]]
  remove: [index: number]
  clear: []
  submit: []
}>()

const { t } = useI18n()
const fileInput = ref<HTMLInputElement | null>(null)
const folderInput = ref<HTMLInputElement | null>(null)
const dragActive = ref(false)
const totalBytes = computed(() => props.files.reduce((sum, file) => sum + file.size, 0))
const dropTitles = {
  movie: "import.dropTitle",
  comic: "import.comicDropTitle",
  photo: "import.photoDropTitle",
}

function addFiles(files?: FileList | null) {
  if (!props.busy && files?.length) emit("add", Array.from(files))
}

function onFileInput(event: Event) {
  const input = event.target as HTMLInputElement
  addFiles(input.files)
  input.value = ""
}

function onDrop(event: DragEvent) {
  dragActive.value = false
  addFiles(event.dataTransfer?.files)
}
</script>

<template>
  <div :data-import-kind="kind" class="flex min-w-0 flex-col gap-4">
    <ImportTargetPath :path="path" />
    <p v-if="storageWarning" role="alert" class="wrap-anywhere text-sm text-destructive">
      {{ t("import.storageUnavailable") }}
      <template v-if="storageWarning !== t('import.storageUnavailable')">{{ storageWarning }}</template>
    </p>
    <slot name="beforeDrop" />

    <div
      data-import-dropzone
      class="flex min-h-44 flex-col items-center justify-center gap-3 rounded-2xl border border-dashed px-3 py-6 text-center transition-colors sm:px-6"
      :class="[
        dragActive && !busy ? 'border-primary bg-primary/10' : 'border-border bg-muted/20',
        files.length > 0 && 'max-sm:min-h-0 max-sm:gap-2 max-sm:py-3',
      ]"
      @dragover.prevent="dragActive = !busy"
      @dragleave.prevent="dragActive = false"
      @drop.prevent="onDrop"
    >
      <UploadCloud class="size-9 text-muted-foreground" :class="{ 'max-sm:hidden': files.length > 0 }" aria-hidden="true" />
      <div class="flex flex-col gap-1">
        <p class="text-sm font-medium">{{ t(dropTitles[kind]) }}</p>
        <p class="text-xs text-muted-foreground">{{ t(kind === 'movie' ? 'import.dropHint' : 'import.archiveDropHint') }}</p>
      </div>
      <div class="flex flex-wrap justify-center gap-2 max-sm:[&>button]:text-xs max-[400px]:[&>button]:min-w-26 max-[400px]:[&>button]:px-1.5 max-[400px]:[&_svg]:hidden">
        <Button type="button" variant="outline" size="sm" class="max-lg:min-h-11" :disabled="busy" @click="fileInput?.click()">
          <FilePlus2 data-icon="inline-start" />
          {{ t("import.chooseFiles") }}
        </Button>
        <Button v-if="kind === 'movie'" type="button" variant="outline" size="sm" class="max-lg:min-h-11" :disabled="busy" @click="folderInput?.click()">
          <FolderInput data-icon="inline-start" />
          {{ t("import.chooseFolder") }}
        </Button>
      </div>
      <input
        ref="fileInput"
        data-import-file-input
        hidden
        type="file"
        multiple
        :disabled="busy"
        :accept="kind === 'movie' ? 'video/*,.mkv,.iso,.m2ts,.rmvb' : '.zip,.cbz'"
        @change="onFileInput"
      >
      <input
        v-if="kind === 'movie'"
        ref="folderInput"
        data-import-folder-input
        hidden
        type="file"
        multiple
        webkitdirectory
        :disabled="busy"
        @change="onFileInput"
      >
    </div>

    <div v-if="files.length" class="flex min-w-0 flex-col gap-2">
      <div class="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span data-import-summary>{{ t("import.selectedSummary", { count: files.length, size: formatImportBytes(totalBytes) }) }}</span>
        <Button data-import-clear type="button" variant="ghost" size="sm" class="max-lg:min-h-11" :disabled="busy" @click="emit('clear')">
          {{ t("import.clear") }}
        </Button>
      </div>
      <slot name="selectionOptions" />
      <div class="max-h-48 min-w-0 overflow-x-hidden overflow-y-auto rounded-xl border border-border/70">
        <div
          v-for="(file, index) in files"
          :key="index"
          data-import-file-row
          :data-import-code-row="kind === 'movie' ? relativePathForFile(file) : undefined"
          class="flex w-full max-w-full min-w-0 items-center gap-3 overflow-hidden border-b border-border/50 px-3 py-2 text-sm last:border-b-0"
        >
          <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
            <span
              data-import-file-name
              class="min-w-0 max-w-full truncate overflow-hidden font-mono text-xs"
              :title="relativePathForFile(file)"
            >{{ relativePathForFile(file) }}</span>
            <slot name="fileDetails" :file="file" :index="index" />
          </div>
          <div data-import-file-actions class="flex shrink-0 items-center gap-2 text-xs text-muted-foreground tabular-nums">
            <span class="whitespace-nowrap">{{ formatImportBytes(file.size) }}</span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="size-11 rounded-lg lg:size-7"
              :disabled="busy"
              :aria-label="t('import.removeFile')"
              @click="emit('remove', index)"
            >
              <X class="size-3.5" />
            </Button>
          </div>
        </div>
      </div>
    </div>
    <p v-if="skipped" class="text-xs text-muted-foreground">{{ t("import.skippedUnsupported", { count: skipped }) }}</p>
    <slot name="afterSelection" />
    <div v-if="busy" class="flex flex-col gap-2">
      <Progress :model-value="progress?.percent ?? 0" :aria-label="t('import.importing')" />
      <p class="text-xs text-muted-foreground">
        {{ t("import.copyingProgress", {
          percent: progress?.percent ?? 0,
          loaded: formatImportBytes(progress?.loaded ?? 0),
          total: formatImportBytes(progress?.total ?? totalBytes),
        }) }}
      </p>
    </div>
    <p v-if="error" role="alert" class="wrap-anywhere text-sm text-destructive">{{ error }}</p>

    <DialogFooter class="min-w-0 flex-col gap-2 sm:items-center sm:justify-between">
      <p class="text-xs text-muted-foreground">{{ t("import.footerHint") }}</p>
      <Button data-import-submit type="button" class="max-lg:min-h-11" :disabled="busy || !canSubmit" @click="emit('submit')">
        {{ busy ? t("import.importing") : t("import.submit") }}
      </Button>
    </DialogFooter>
  </div>
</template>
