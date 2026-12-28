<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Send } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { creatingSelection } from "@/composables/use-agent-selection"
defineProps<{ disabled?: boolean }>()
const { t } = useI18n()
</script>

<template>
  <Button data-copy-for-agent class="max-lg:min-h-11" type="button" variant="ghost" size="sm" :disabled="disabled || creatingSelection">
    <Send aria-hidden="true" />{{ t('references.copy') }}
  </Button>
</template>
