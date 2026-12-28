<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { movieDeleteDialogCancelButtonProps } from "@/components/jav-library/MovieDeleteConfirmDialog.vue"
import type { SpecimenStateId } from "../types"

defineProps<{
  state?: SpecimenStateId
}>()

const { t } = useI18n()
</script>

<template>
  <div class="flex flex-wrap items-center gap-3">
    <Button
      v-bind="movieDeleteDialogCancelButtonProps"
      :disabled="state === 'disabled'"
      data-single-source-cancel-btn
    >
      {{ t("common.cancel") }}
    </Button>
    <span class="text-[11px] text-muted-foreground">
      引用来源：<code>movieDeleteDialogCancelButtonProps</code>
    </span>
  </div>
</template>
