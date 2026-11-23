<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import type { LibraryPathStorageStatusDTO } from "@/api/types"
import { Badge } from "@/components/ui/badge"
import { cn } from "@/lib/utils"

const props = defineProps<{
  title: string
  paths: readonly { id: string; title: string; path: string }[]
  defaultImportLibraryPathId: string
  storageStatuses?: readonly LibraryPathStorageStatusDTO[]
}>()
const { t } = useI18n()
const statuses = computed(() => new Map(props.storageStatuses?.map((item) => [item.libraryPathId, item])))
const statusLabelKeys = {
  online: "settings.storageStatusOnline",
  offline: "settings.storageStatusOffline",
  volume_mismatch: "settings.storageStatusVolumeMismatch",
  path_missing: "settings.storageStatusPathMissing",
  permission_denied: "settings.storageStatusPermissionDenied",
  unknown: "settings.storageStatusUnknown",
} satisfies Record<LibraryPathStorageStatusDTO["status"], string>
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3 rounded-xl border border-border bg-card p-4" data-readonly-library-paths>
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="text-sm font-semibold text-foreground">{{ title }}</h3>
      <Badge variant="secondary">{{ t('settings.libraryPathsReadOnly') }}</Badge>
    </div>
    <div v-if="paths.length" class="flex min-w-0 flex-col gap-2">
      <div
        v-for="path in paths"
        :key="path.id"
        :class="cn(
          'flex min-w-0 items-center gap-2 rounded-lg border bg-muted/5 px-3 py-1.5',
          path.id === defaultImportLibraryPathId ? 'border-success/70' : 'border-border/50',
        )"
        :data-library-path="path.id"
        :data-default-import-path="path.id === defaultImportLibraryPathId || undefined"
      >
        <div class="flex min-w-0 flex-1 items-center gap-3" :title="path.path">
          <p v-if="path.title && path.title !== path.path" class="max-w-[35%] truncate text-sm font-medium" :title="path.title">{{ path.title }}</p>
          <p class="min-w-0 flex-1 truncate text-sm text-muted-foreground">{{ path.path }}</p>
        </div>
        <span v-if="path.id === defaultImportLibraryPathId" class="sr-only">{{ t('settings.defaultImportPathLabel') }}</span>
        <Badge
          v-if="statuses.has(path.id)"
          :variant="statuses.get(path.id)!.status === 'online' ? 'success' : statuses.get(path.id)!.status === 'unknown' ? 'secondary' : 'warning'"
          :title="t(`settings.storageStatusMessages.${statuses.get(path.id)!.status}`)"
          :aria-label="t(`settings.storageStatusMessages.${statuses.get(path.id)!.status}`)"
        >
          {{ t(statusLabelKeys[statuses.get(path.id)!.status]) }}
        </Badge>
      </div>
    </div>
    <p v-else class="text-sm text-muted-foreground">{{ t('settings.libraryPathsReadOnlyEmpty') }}</p>
  </section>
</template>
