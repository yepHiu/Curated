<script setup lang="ts">
import AgentSelectionButton from "@/components/jav-library/AgentSelectionButton.vue"
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { Copy, Download, Sparkles, Trash2 } from "lucide-vue-next"
import BatchActionToolbar from "@/components/jav-library/BatchActionToolbar.vue"
import { Button } from "@/components/ui/button"

const props = defineProps<{
  selectedCount: number
  exportBusy: boolean
  deleteBusy: boolean
  useWebApi: boolean
  exportError: string
}>()

const emit = defineEmits<{
  copyAgent: []
  clearSelection: []
  copyIds: []
  deleteSelected: []
  export: []
  exportWatermarked: []
}>()

const { t } = useI18n()
const disabled = computed(() => props.selectedCount === 0 || props.exportBusy || props.deleteBusy)
</script>

<template>
  <BatchActionToolbar
    compact-actions
    :label="t('curated.batchToolbarAria')"
    :selection="t('curated.exportSelectedCount', { n: selectedCount, max: 20 })"
    :clear-label="t('curated.clearSelection')"
    :error="exportError"
    :disabled="disabled"
    @clear-selection="emit('clearSelection')"
  >
    <AgentSelectionButton :disabled="disabled" @click="emit('copyAgent')" />
    <Button
      type="button"
      variant="ghost"
      size="sm"
      :disabled="disabled"
      @click="emit('copyIds')"
    >
      <Copy aria-hidden="true" />
      {{ t("curated.copySelectedFrameIds") }}
    </Button>
    <Button
      type="button"
      variant="ghost"
      size="sm"
      :disabled="disabled || !props.useWebApi"
      :title="!props.useWebApi ? t('curated.exportRequiresApi') : undefined"
      @click="emit('export')"
    >
      <Download aria-hidden="true" />
      {{ exportBusy ? t("curated.exportWorking") : t("curated.export") }}
    </Button>
    <Button
      type="button"
      variant="ghost"
      size="sm"
      :disabled="disabled"
      @click="emit('exportWatermarked')"
    >
      <Sparkles aria-hidden="true" />
      {{ exportBusy ? t("curated.exportWorking") : t("curated.exportWatermarked") }}
    </Button>
    <Button
      type="button"
      variant="ghost"
      size="sm"
      class="text-destructive hover:bg-destructive/10 hover:text-destructive"
      :disabled="disabled"
      @click="emit('deleteSelected')"
    >
      <Trash2 aria-hidden="true" />
      {{ deleteBusy ? t("curated.deleteWorking") : t("curated.deleteSelectedFrames") }}
    </Button>
  </BatchActionToolbar>
</template>
