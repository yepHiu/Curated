<script setup lang="ts">
import { ListChecks } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"

const { t } = useI18n()
</script>

<template>
  <Button
    type="button"
    variant="ghost"
    data-library-batch-toggle
    :aria-label="t('library.batchManage')"
    :title="t('library.batchManage')"
    size="icon"
    class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:size-9"
  >
    <ListChecks class="size-5" aria-hidden="true" />
  </Button>
</template>
