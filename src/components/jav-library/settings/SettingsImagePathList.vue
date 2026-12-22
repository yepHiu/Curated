<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { useLibraryPathAccess } from "@/composables/use-library-path-access"
import type { ComicLibrarySetting } from "@/domain/comic/types"
import type { PhotoLibrarySetting } from "@/domain/photo/types"
import SettingsComicLibraryPathActions from "./SettingsComicLibraryPathActions.vue"
import SettingsPhotoLibraryPathActions from "./SettingsPhotoLibraryPathActions.vue"
import SettingsDirectoryRow from "./SettingsDirectoryRow.vue"

type ImagePath = ComicLibrarySetting | PhotoLibrarySetting
defineProps<{
  kind: "comic" | "photo"
  paths: readonly ImagePath[]
  defaultImportLibraryPathId: string
  defaultSaving: boolean
  scanPathBusy: string | null
}>()
const emit = defineEmits<{
  scanPath: [path: ImagePath]
  removePath: [id: string]
  changeDefaultImportPath: [id: string]
}>()
const { t } = useI18n()
const { canManagePaths } = useLibraryPathAccess()
</script>

<template>
  <div class="flex flex-col gap-3" :data-comic-paths="kind === 'comic' || undefined" :data-photo-paths="kind === 'photo' || undefined" :aria-busy="defaultSaving">
    <SettingsDirectoryRow v-for="path in paths" :key="path.id" :kind="kind" :title="path.title" :path="path.path"
      class="rounded-2xl border bg-muted/5 px-4 py-3" :class="path.id === defaultImportLibraryPathId ? 'border-success/70' : 'border-border/50'"
      :data-library-path="path.id" :data-default-import-path="path.id === defaultImportLibraryPathId || undefined">
      <span v-if="path.id === defaultImportLibraryPathId" class="sr-only">{{ t('settings.defaultImportPathLabel') }}</span>
      <component :is="kind === 'comic' ? SettingsComicLibraryPathActions : SettingsPhotoLibraryPathActions"
        v-if="canManagePaths" :path="path" :is-default="path.id === defaultImportLibraryPathId"
        :default-import-path-saving="defaultSaving" :scan-busy="scanPathBusy === path.path"
        @set-default="emit('changeDefaultImportPath', $event)" @scan="emit('scanPath', $event)" @remove="emit('removePath', $event)" />
    </SettingsDirectoryRow>
  </div>
</template>
