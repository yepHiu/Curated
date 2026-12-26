<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { FilePlus2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import MovieImportDialog from "./MovieImportDialog.vue"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"

const props = withDefaults(defineProps<{ hideTrigger?: boolean }>(), {
  hideTrigger: false,
})

const ComicImportDialog = defineAsyncComponent(() => import("./ComicImportDialog.vue"))
const PhotoImportPanel = defineAsyncComponent(() => import("./PhotoImportPanel.vue"))
const { t } = useI18n()
const comicService = useComicLibraryService()
const photoService = usePhotoLibraryService()
const open = ref(false)
const active = ref("movie")
const busy = ref(false)
const comicEnabled = computed(() => comicService.comicLibraryEnabled.value)
const photoEnabled = computed(() => photoService.photoLibraryEnabled.value)
const mediaTabs = computed(() => [
  { value: "movie", label: t("import.trigger"), enabled: true },
  { value: "comic", label: t("import.comicTrigger"), enabled: comicEnabled.value },
  { value: "photo", label: t("import.photoTrigger"), enabled: photoEnabled.value },
].filter(tab => tab.enabled))

/** Refresh gates independently; a failed settings request cannot enable a Tab. */
async function refreshGates() {
  await Promise.allSettled([comicService.refreshSettings(), photoService.refreshSettings()])
}
onMounted(refreshGates)
watch(open, (value) => { if (value) { active.value = "movie"; void refreshGates() } })
watch([comicEnabled, photoEnabled, busy], () => {
  if (busy.value) return
  if ((active.value === "comic" && !comicEnabled.value) || (active.value === "photo" && !photoEnabled.value)) active.value = "movie"
})
/** Keep the current upload mounted until it has returned its result. */
function updateOpen(value: boolean) { if (!busy.value) open.value = value }
function selectMedia(value: string | number) { if (!busy.value) active.value = String(value) }
function finishImport() { busy.value = false; open.value = false }
function openDialog() { if (!busy.value) open.value = true }
defineExpose({ openDialog })
</script>

<template>
  <div v-show="!props.hideTrigger" data-import-menu>
    <Dialog :open="open" @update:open="updateOpen">
      <DialogTrigger v-if="!props.hideTrigger" as-child>
        <Button data-import-trigger type="button" variant="ghost" class="min-h-11 rounded-full lg:min-h-9" :aria-label="t('import.mediaTrigger')">
          <FilePlus2 data-icon="inline-start" /><span data-tool-label>{{ t("import.mediaTrigger") }}</span>
        </Button>
      </DialogTrigger>
      <DialogContent class="max-h-[calc(100dvh-2rem)] grid-cols-1 min-w-0 overflow-y-auto rounded-3xl p-4 sm:max-w-2xl sm:p-6" :show-close-button="!busy"
        @escape-key-down="busy && $event.preventDefault()" @interact-outside="busy && $event.preventDefault()">
        <DialogHeader>
          <DialogTitle>{{ t("import.mediaTrigger") }}</DialogTitle>
          <DialogDescription class="sr-only">{{ t("import.mediaDescription") }}</DialogDescription>
        </DialogHeader>
        <Tabs :model-value="active" class="min-w-0 gap-4" @update:model-value="selectMedia">
          <TabsList class="w-full max-lg:h-auto max-lg:min-h-12" :aria-label="t('import.mediaType')">
            <TabsTrigger
              v-for="tab in mediaTabs"
              :key="tab.value"
              :value="tab.value"
              :disabled="busy"
              class="min-w-0 flex-1 whitespace-normal max-lg:min-h-11 max-sm:flex-auto max-sm:px-1 max-sm:text-xs"
            >
              {{ tab.label }}
            </TabsTrigger>
          </TabsList>
          <TabsContent value="movie" force-mount v-show="active === 'movie'">
            <MovieImportDialog embedded :open="open && active === 'movie'" @busy="busy = $event" @completed="finishImport" />
          </TabsContent>
          <TabsContent v-if="comicEnabled || (busy && active === 'comic')" value="comic" force-mount v-show="active === 'comic'">
            <ComicImportDialog embedded :open="open && active === 'comic'" @busy="busy = $event" @completed="finishImport" />
          </TabsContent>
          <TabsContent v-if="photoEnabled || (busy && active === 'photo')" value="photo" force-mount v-show="active === 'photo'">
            <PhotoImportPanel :active="open && active === 'photo'" @busy="busy = $event" @completed="finishImport" />
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  </div>
</template>
