<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Badge } from "@/components/ui/badge"
import { mediaTypeLabels, type DirectoryMediaType } from "@/lib/media-directories"

defineProps<{ path: string, title: string, kind: DirectoryMediaType }>()
const { t } = useI18n()
</script>

<template>
  <div class="flex min-w-0 items-center gap-2" :data-media-type="kind">
    <div class="min-w-0 flex-1">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <span v-if="title && title !== path" class="truncate text-sm font-medium" :title="title">{{ title }}</span>
        <Badge variant="secondary" class="shrink-0">{{ t(mediaTypeLabels[kind]) }}</Badge>
        <slot name="status" />
      </div>
      <p class="mt-1 truncate text-xs text-muted-foreground" :title="path">{{ path }}</p>
    </div>
    <slot />
  </div>
</template>
