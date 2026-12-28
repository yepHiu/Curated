<script setup lang="ts">
import { copyForAgent } from "@/composables/use-agent-selection"
import { Send } from "lucide-vue-next"
import CardActionMenu from "./CardActionMenu.vue"
import { Download, Sparkles, Trash2 } from "lucide-vue-next"
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import type { CuratedFrameRecord } from "@/domain/curated-frame/types"
import { cn } from "@/lib/utils"

const props = defineProps<{
  frame: CuratedFrameRecord
  x: number
  y: number
  useWebApi: boolean
}>()

const emit = defineEmits<{
  close: []
  export: []
  exportWatermarked: []
  delete: []
}>()

const { t } = useI18n()

const itemClass = cn(
  "relative flex min-h-11 w-full cursor-default items-center gap-2 rounded-xl px-2 py-1.5 lg:min-h-8 text-left text-sm outline-hidden select-none transition-colors",
  "hover:bg-accent hover:text-accent-foreground",
  "focus-visible:bg-accent focus-visible:text-accent-foreground",
  "disabled:pointer-events-none disabled:opacity-50",
  "[&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4 [&_svg:not([class*='text-'])]:text-muted-foreground",
)

const destructiveItemClass = cn(
  itemClass,
  "text-destructive hover:bg-destructive/10 hover:text-destructive dark:hover:bg-destructive/20",
  "focus-visible:bg-destructive/10 focus-visible:text-destructive dark:focus-visible:bg-destructive/20",
  "[&_svg]:!text-destructive",
)

const exportHint = computed(() => (props.useWebApi ? undefined : t("curated.exportRequiresApi")))

/** 关闭当前帧的操作菜单。 */
function close() {
  emit("close")
}

function onExport() {
  if (!props.useWebApi) return
  emit("export")
  close()
}

function onDelete() {
  emit("delete")
  close()
}

function onExportWatermarked() {
  emit("exportWatermarked")
  close()
}
</script>

<template>
  <CardActionMenu :title="frame.code" :x="x" :y="y" @close="close">
    <button
      type="button"
      role="menuitem"
      :class="itemClass"
      :disabled="!useWebApi"
      :title="exportHint"
      data-curated-frame-context-action="export"
      @click="onExport"
    >
      <Download class="size-4 shrink-0" aria-hidden="true" />
      {{ t("curated.export") }}
    </button>
    <button
      type="button"
      role="menuitem"
      :class="itemClass"
      data-curated-frame-context-action="export-watermarked"
      @click="onExportWatermarked"
    >
      <Sparkles class="size-4 shrink-0" aria-hidden="true" />
      {{ t("curated.exportWatermarked") }}
    </button>
    <button type="button" role="menuitem" :class="itemClass" data-copy-for-agent @click="copyForAgent('frame', [frame.id]); close()">
      <Send aria-hidden="true" />{{ t('references.copy') }}
    </button>
    <button
      type="button"
      role="menuitem"
      :class="destructiveItemClass"
      data-curated-frame-context-action="delete"
      @click="onDelete"
    >
      <Trash2 class="size-4 shrink-0" aria-hidden="true" />
      {{ t("curated.deleteThisFrame") }}
    </button>
  </CardActionMenu>
</template>
