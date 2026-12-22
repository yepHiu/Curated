<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { defaultScanPolicy, mediaTypeLabels, type DirectoryMediaType, type DirectoryOptions } from "@/lib/media-directories"
import SettingsLocalScanPolicy from "./SettingsLocalScanPolicy.vue"
import { useI18n } from "vue-i18n"
import { FolderOpen, FolderPlus } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { isAbsoluteLibraryPath } from "@/lib/path-validation"

const props = defineProps<{
  open: boolean
  newPath: string
  newPathTitle: string
  pickDirectoryBusy: boolean
  directoryHintDisplay: string
  pathAddError: string
  addBusy: boolean
  canSaveNewPath: boolean
  contentClass: string
}>()

const emit = defineEmits<{
  "update:open": [open: boolean]
  "update:newPath": [path: string]
  "update:newPathTitle": [title: string]
  clearError: []
  browse: []
  submit: [options: DirectoryOptions]
}>()

const { t } = useI18n()

const useWebApi = import.meta.env.VITE_USE_WEB_API === "true"
const mediaType = ref<DirectoryMediaType>("video")
const localVideo = ref(false)
const policy = ref(defaultScanPolicy())
const local = computed(() => mediaType.value === "anime" || mediaType.value === "series" ||
  (mediaType.value === "video" && localVideo.value))
watch(() => props.open, open => {
  if (!open) {
    mediaType.value = "video"
    localVideo.value = false
    policy.value = defaultScanPolicy()
  }
})
function submit() {
  emit("submit", { mediaType: mediaType.value, policy: local.value ? { ...policy.value } : undefined })
}

function updateNewPath(value: unknown) {
  emit("update:newPath", typeof value === "string" ? value : String(value ?? ""))
}

function updateNewPathTitle(value: unknown) {
  emit("update:newPathTitle", typeof value === "string" ? value : String(value ?? ""))
}
</script>

<template>
  <Dialog
    :open="open"
    @update:open="!addBusy && emit('update:open', $event)"
  >
    <DialogTrigger as-child>
      <Button type="button" data-settings-comfortable-control class="h-8 min-w-28 rounded-2xl px-3 max-sm:min-h-11">
        <FolderPlus data-icon="inline-start" />
        {{ t("settings.addPath") }}
      </Button>
    </DialogTrigger>

    <DialogContent :class="contentClass">
      <DialogHeader>
        <DialogTitle>{{ t("settings.addPathDialogTitle") }}</DialogTitle>
        <DialogDescription>{{ t("settings.mediaDirectoryHint") }}</DialogDescription>
      </DialogHeader>

      <div class="flex min-w-0 flex-col gap-3">
        <label class="grid gap-2 text-sm font-medium">{{ t('settings.mediaType') }}
          <select v-model="mediaType" data-media-type-select class="h-9 rounded-xl border border-border bg-background px-3 max-sm:min-h-11" :disabled="addBusy" @change="emit('clearError')">
            <option v-for="(label, kind) in mediaTypeLabels" :key="kind" :value="kind" :disabled="!useWebApi && (kind === 'anime' || kind === 'series')">{{ t(label) }}</option>
          </select>
        </label>
        <div class="flex flex-col gap-3">
          <label class="text-sm font-medium" for="new-lib-path">
            {{ t("settings.absolutePath") }}
          </label>
          <div class="flex flex-col gap-3 sm:flex-row sm:items-stretch">
            <Input
              id="new-lib-path"
              :model-value="newPath"
              class="rounded-xl sm:min-w-0 sm:flex-1"
              :placeholder="mediaType === 'video' ? '/Media/Movies' : '/Media/'"
              autocomplete="off"
              @update:model-value="updateNewPath"
              @input="emit('clearError')"
            />
            <Button
              type="button"
              variant="secondary"
              class="rounded-2xl sm:shrink-0"
              :disabled="pickDirectoryBusy"
              data-add-path-browse
              @click="emit('browse')"
            >
              <FolderOpen data-icon="inline-start" />
              {{ pickDirectoryBusy ? t("settings.picking") : t("settings.pickFolder") }}
            </Button>
          </div>
          <p
            v-if="directoryHintDisplay"
            class="text-sm leading-relaxed text-muted-foreground whitespace-pre-line"
          >
            {{ directoryHintDisplay }}
          </p>
          <p
            v-if="newPath.trim() && !isAbsoluteLibraryPath(newPath)"
            class="text-sm text-destructive"
          >
            {{ t("settings.notAbsolute") }}
          </p>
          <p v-if="pathAddError" class="text-sm text-destructive">
            {{ pathAddError }}
          </p>
        </div>
        <div class="flex flex-col gap-3">
          <label class="text-sm font-medium" for="new-lib-title">
            {{ t("settings.optionalPathTitle") }}
          </label>
          <Input
            id="new-lib-title"
            :model-value="newPathTitle"
            class="rounded-xl"
            :placeholder="t('settings.displayName')"
            autocomplete="off"
            @update:model-value="updateNewPathTitle"
          />
        </div>
        <label v-if="mediaType === 'video' && useWebApi" class="flex min-h-9 items-center gap-2 text-sm">
          <input v-model="localVideo" type="checkbox" data-local-video class="size-4 accent-primary" @change="emit('clearError')" />
          {{ t('settings.localVideoMode') }}
        </label>
        <p v-if="mediaType === 'anime' || mediaType === 'series'" class="text-xs text-muted-foreground">{{ t('localLibrary.seriesHint') }}</p>
        <p v-if="mediaType === 'comic' || mediaType === 'photo'" class="text-xs text-muted-foreground">{{ t('settings.imageDirectoryHint') }}</p>
        <p v-if="local" class="text-xs text-muted-foreground">{{ t('settings.localFirstScan') }}</p>
        <details v-if="local" class="space-y-3 rounded-2xl border border-border/50 p-3">
          <summary class="cursor-pointer text-sm font-medium">{{ t('settings.scanPolicy') }}</summary>
          <SettingsLocalScanPolicy v-model="policy" />
        </details>
      </div>

      <DialogFooter>
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          class="rounded-2xl"
          :disabled="addBusy || !canSaveNewPath"
          :title="addBusy || canSaveNewPath ? undefined : t('settings.savePathDisabledTitle')"
          data-add-path-submit
          @click="submit"
        >
          {{ addBusy ? t("common.saving") : t("settings.savePath") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
