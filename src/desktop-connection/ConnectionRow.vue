<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Check, Trash2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"

defineProps<{
  name: string
  url: string
  version?: string
  current: boolean
  disabled: boolean
  saved?: boolean
}>()
const emit = defineEmits<{ connect: [url: string]; forget: [url: string] }>()
const { t } = useI18n()
</script>

<template>
  <li class="flex min-w-0 items-center gap-2 py-3">
    <div class="min-w-0 flex-1">
      <div class="flex items-baseline gap-2">
        <p class="truncate text-sm font-medium" :title="name">{{ name }}</p>
        <span v-if="version" class="max-w-1/3 truncate text-xs text-muted-foreground" :title="version">{{ version }}</span>
      </div>
      <p class="mt-1 truncate text-xs text-muted-foreground" :title="url">{{ url }}</p>
    </div>
    <Badge v-if="current" variant="success" class="py-1 text-foreground">
      <Check class="text-success" aria-hidden="true" />{{ t('current') }}
    </Badge>
    <template v-else>
      <Button
        v-if="saved" variant="ghost" size="icon-sm"
        class="size-11 text-muted-foreground hover:bg-destructive/10 hover:text-destructive pointer-fine:size-8"
        :disabled="disabled" :aria-label="t('forget', { name })" :title="t('forget', { name })"
        @click="emit('forget', url)"
      >
        <Trash2 aria-hidden="true" />
      </Button>
      <Button
        variant="outline" size="sm" class="min-h-11 min-w-18 px-4 pointer-fine:min-h-8"
        :disabled="disabled" :aria-label="t('connectTo', { name, url })"
        @click="emit('connect', url)"
      >
        {{ t('connect') }}
      </Button>
    </template>
  </li>
</template>
