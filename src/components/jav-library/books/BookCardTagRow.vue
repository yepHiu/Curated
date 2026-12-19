<script setup lang="ts">
import { useElementSize } from "@vueuse/core"
import { computed, ref } from "vue"
import { Star } from "lucide-vue-next"
import CardAddTagHint from "@/components/jav-library/CardAddTagHint.vue"
import { Badge } from "@/components/ui/badge"

const props = defineProps<{
  rating?: number | null
  tags: string[]
}>()

const row = ref<HTMLElement>()
const { width } = useElementSize(row)
const displayTags = computed(/* 空白标签不占用展示名额，也不阻止显示添加提示。 */ () => {
  const tags = props.tags.filter(/* 保留原始标签文字。 */ tag => tag.trim())
  // 优先保留评分和剩余计数；空间不足时收窄完整的标签并显示省略号。
  const room = (width.value || 320) - (props.rating == null ? 0 : 52)
  const capacity = room >= 198 ? 3 : room >= 144 ? 2 : 1
  const visible = tags.slice(0, capacity)
  return { visible, hiddenCount: tags.length - visible.length }
})
</script>

<template>
  <div ref="row" data-book-card-tags class="flex min-h-6 min-w-0 items-center gap-1">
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
      class="min-w-0 max-w-[4.75rem] shrink rounded-full border border-border/60 bg-secondary/70 px-1.5 text-[10px] leading-tight"
    >
      <span class="truncate">{{ tag }}</span>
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
