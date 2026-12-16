<script setup lang="ts">
import { computed } from "vue"
import { Star } from "lucide-vue-next"
import CardAddTagHint from "@/components/jav-library/CardAddTagHint.vue"
import { Badge } from "@/components/ui/badge"

const props = defineProps<{
  rating?: number | null
  tags: string[]
}>()

const displayTags = computed(/* 空白标签不占用展示名额，也不阻止显示添加提示。 */ () => {
  const tags = props.tags.filter(/* 保留原始标签文字。 */ tag => tag.trim())
  const visible = tags.slice(0, 3)
  return { visible, hiddenCount: tags.length - visible.length }
})
</script>

<template>
  <div class="flex min-h-6 items-center gap-1 overflow-hidden">
    <Badge
      v-if="rating != null"
      variant="outline"
      class="shrink-0 rounded-full border-primary/40 px-1.5 text-[10px] leading-tight text-primary"
    >
      <Star class="size-3 fill-current" aria-hidden="true" />
      {{ rating }}
    </Badge>
    <CardAddTagHint v-if="!displayTags.visible.length" />
    <Badge
      v-for="tag in displayTags.visible"
      :key="tag"
      :title="tag"
      variant="secondary"
      class="max-w-[4.75rem] truncate rounded-full border border-border/60 bg-secondary/70 px-1.5 text-[10px] leading-tight"
    >
      {{ tag }}
    </Badge>
    <Badge
      v-if="displayTags.hiddenCount > 0"
      variant="outline"
      class="shrink-0 rounded-full border-muted-foreground/35 px-1.5 text-[10px] leading-tight text-muted-foreground"
    >
      +{{ displayTags.hiddenCount }}
    </Badge>
  </div>
</template>
