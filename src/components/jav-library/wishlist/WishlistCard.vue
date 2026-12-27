<script setup lang="ts">
import { Check } from "lucide-vue-next"
import type { WishlistItem } from "@/domain/wishlist/types"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardDescription, CardTitle } from "@/components/ui/card"
import MediaStill from "@/components/jav-library/MediaStill.vue"
import MovieReleaseBadge from "@/components/jav-library/MovieReleaseBadge.vue"
import { useI18n } from "vue-i18n"
defineProps<{ item: WishlistItem; image?: string; batch?: boolean; selected?: boolean }>()
defineEmits<{ open: [id: string]; toggle: [id: string, shift: boolean] }>()
const { t } = useI18n()
</script>
<template>
  <Card :class="selected && 'ring-2 ring-primary'" class="group min-w-0 gap-0 overflow-hidden rounded-[1.2rem] border-border/70 bg-card/80 py-0 shadow-md shadow-black/5 transition-[box-shadow,border-color] duration-150 hover:border-primary/25 hover:shadow-lg motion-reduce:transition-none">
    <button type="button" :aria-pressed="batch ? selected : undefined" class="relative select-none flex w-full min-w-0 flex-col rounded-[1.2rem] text-left focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring" @click="batch ? $emit('toggle', item.id, $event.shiftKey) : $emit('open', item.id)">
      <span v-if="batch" aria-hidden="true" class="absolute top-2 right-2 z-[3] grid size-5 place-items-center rounded-full border shadow-sm" :class="selected ? 'border-primary bg-primary text-primary-foreground' : 'border-muted-foreground bg-background/90'">
      <Check v-if="selected" class="size-4" />
    </span>
      <div class="w-full p-[var(--movie-card-padding)] pb-0">
        <div class="relative aspect-[358/537] w-full overflow-hidden rounded-[0.95rem] border border-border/60 bg-muted/30">
          <MediaStill v-if="image" :src="image" :alt="item.code" />
          <div v-else class="flex size-full items-center justify-center p-4 text-center font-medium text-muted-foreground">{{ item.code }}</div>
          <!-- MediaStill 的图片使用 z-[1]；番号需在图片加载后仍显示于海报上方。 -->
          <Badge class="absolute top-0 left-0 z-[2] m-[var(--movie-card-padding)] max-w-[calc(100%-1.25rem)] truncate rounded-full border-border/40 bg-background/85 px-1.5 text-[10px] text-foreground shadow-sm backdrop-blur-sm">{{ item.code }}</Badge>
        </div>
      </div>
      <CardContent class="flex w-full min-w-0 min-h-[var(--movie-card-body-min-height)] flex-col justify-between gap-[var(--movie-card-body-gap)] p-[var(--movie-card-padding)]">
        <div class="flex min-w-0 flex-col gap-0.5">
          <CardTitle class="truncate text-[13px]">{{ item.metadata.title || t('wishlist.awaiting') }}</CardTitle>
          <CardDescription class="truncate text-[11px]">{{ item.metadata.actors.join(' · ') }}</CardDescription>
        </div>
        <div class="flex min-h-6 min-w-0 flex-wrap items-center gap-1">
          <Badge variant="secondary" class="min-w-0 max-w-full shrink truncate rounded-full px-1.5 text-[10px]">
            {{ t(item.enrichmentState !== 'ready' ? `wishlist.states.${item.enrichmentState}` : `wishlist.filters.${item.status}`) }}
          </Badge>
          <MovieReleaseBadge :release-date="item.metadata.releaseDate" class="px-1.5 text-[10px]" />
        </div>
      </CardContent>
    </button>
  </Card>
</template>
