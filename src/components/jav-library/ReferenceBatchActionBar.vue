<script setup lang="ts">
import { useI18n } from "vue-i18n"
import BatchActionToolbar from "./BatchActionToolbar.vue"
import AgentSelectionButton from "./AgentSelectionButton.vue"

defineProps<{ count: number; busy?: boolean }>()
defineEmits<{ copy: []; clear: [] }>()
const { t } = useI18n()
</script>

<template>
  <BatchActionToolbar
    compact-actions
    :label="t('library.batchManage')"
    :selection="t('references.selected', { n: count })"
    :clear-label="t('library.batchClearSelection')"
    :disabled="!count"
    @clear-selection="$emit('clear')"
  >
    <AgentSelectionButton :disabled="!count || busy" @click="$emit('copy')" />
  </BatchActionToolbar>
</template>
