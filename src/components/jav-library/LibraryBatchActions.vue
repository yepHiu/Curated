<script setup lang="ts">
import { CheckSquare, X } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"

withDefaults(defineProps<{
  showSelectVisible?: boolean
  selectVisibleDisabled?: boolean
}>(), { showSelectVisible: true })

const emit = defineEmits<{
  selectVisible: []
  exit: []
}>()

const { t } = useI18n()
</script>

<template>
  <div data-library-batch-actions class="flex min-w-0 items-center gap-1.5">
    <div v-if="showSelectVisible" class="glass-control -my-[3px] rounded-full p-[3px]">
      <Button
        :disabled="selectVisibleDisabled"
        type="button"
        variant="ghost"
        :aria-label="t('library.batchSelectVisible')"
        :title="t('library.batchSelectVisible')"
        class="min-h-11 rounded-full px-3 lg:min-h-9"
        @click="emit('selectVisible')"
      >
        <CheckSquare data-icon="inline-start" aria-hidden="true" />
        <span data-tool-label>{{ t("library.batchSelectVisible") }}</span>
      </Button>
    </div>
    <div class="glass-control -my-[3px] rounded-full p-[3px]">
      <Button
        type="button"
        variant="ghost"
        :aria-label="t('library.batchExitToolbar')"
        :title="t('library.batchExitToolbar')"
        class="min-h-11 rounded-full px-3 lg:min-h-9"
        @click="emit('exit')"
      >
        <X data-icon="inline-start" aria-hidden="true" />
        <span data-tool-label>{{ t("library.batchExitToolbar") }}</span>
      </Button>
    </div>
  </div>
</template>
