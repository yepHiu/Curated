<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Plus } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"

const { t } = useI18n()
</script>

<template>
  <Badge
    as="span"
    variant="outline"
    class="rounded-full border-dashed border-muted-foreground/50 px-1.5 text-[10px] leading-tight text-muted-foreground"
  >
    <Plus class="size-3" aria-hidden="true" />
    {{ t("common.addTag") }}
  </Badge>
</template>
