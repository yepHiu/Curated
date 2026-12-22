<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { useLibraryPathAccess } from "@/composables/use-library-path-access"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import { useComicLibraryService } from "@/services/comic-library-service"
import { localLibraryRevision } from "@/services/local-library-service"
import SettingsImagePathList from "./SettingsImagePathList.vue"

const props = defineProps<{ kind: "comic" | "photo" }>()
const comic = useComicLibraryService()
const photo = usePhotoLibraryService()
const { canManagePaths } = useLibraryPathAccess()
const { t } = useI18n()
const paths = computed(() => props.kind === "comic" ? comic.comicLibraryPaths.value : photo.photoLibraryPaths.value)
const defaultId = computed(() => props.kind === "comic" ? comic.defaultComicImportLibraryPathId.value : photo.defaultPhotoImportLibraryPathId.value)
const error = ref("")
const busy = ref("")
async function perform(action: string, run: () => Promise<unknown>) {
  if (busy.value || !canManagePaths.value) return
  busy.value = action
  error.value = ""
  try {
    await run()
  } catch (e) {
    error.value = e instanceof Error ? e.message : t("localLibrary.failed")
  } finally {
    busy.value = ""
  }
}
function remove(id: string) {
  void perform("remove", async () => {
    if (props.kind === "comic") await comic.removeComicLibraryPath(id)
    else await photo.removePhotoLibraryPath(id)
    localLibraryRevision.value++
    await (props.kind === "comic" ? comic : photo).refreshSettings()
  })
}
function scan({ path }: { path: string }) {
  void perform(path, () => props.kind === "comic" ? comic.scanComics([path]) : photo.scanPhotos([path]))
}
function setDefault(id: string) {
  void perform("default", () => props.kind === "comic" ? comic.setDefaultComicImportLibraryPathId(id) : photo.setDefaultPhotoImportLibraryPathId(id))
}
</script>

<template>
  <SettingsImagePathList v-if="paths.length" :kind="kind" :paths="paths" :default-import-library-path-id="defaultId"
    :default-saving="!!busy" :scan-path-busy="busy" @scan-path="scan" @remove-path="remove" @change-default-import-path="setDefault" />
  <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
</template>
