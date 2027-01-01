<script setup lang="ts">
import { X } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Badge } from "@/components/ui/badge"

defineProps<{
  tag: string
  filterLabel: string
  removable: boolean
  busy?: boolean
}>()
const emit = defineEmits<{ filter: [tag: string]; remove: [tag: string] }>()
const { t } = useI18n()
</script>

<template>
  <Badge
    variant="secondary"
    as-child
    class="max-w-full h-[29px] max-h-[29px] min-h-[29px] rounded-full border border-border/60 bg-secondary/70 py-0 pl-2 pr-1"
  >
    <span :title="tag" class="inline-flex h-full max-w-full items-center gap-0.5 rounded-[inherit] py-0 pl-1">
      <button
        type="button"
        class="flex h-full min-w-0 max-w-[12rem] cursor-pointer items-center truncate rounded-md px-1.5 text-left text-xs font-medium transition hover:bg-secondary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
        :aria-label="filterLabel"
        @click="emit('filter', tag)"
      >
        {{ tag }}
      </button>
      <button
        v-if="removable"
        :disabled="busy"
        type="button"
        class="inline-flex size-[1.375rem] shrink-0 items-center justify-center rounded-full text-muted-foreground transition enabled:hover:bg-destructive/15 enabled:hover:text-destructive disabled:opacity-50"
        :aria-label="t('detailPanel.ariaRemoveMyTag', { tag })"
        @click.stop="emit('remove', tag)"
      >
        <X class="size-3" />
      </button>
    </span>
  </Badge>
</template>
