<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { Check, Tags } from "lucide-vue-next"
import type { CuratedFrameFacetItemDTO } from "@/api/types"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

const props = defineProps<{
  summary: string
  facets: readonly CuratedFrameFacetItemDTO[]
  selectedTags: readonly string[]
}>()

const emit = defineEmits<{
  clear: []
  toggleTag: [tag: string]
}>()

const { t } = useI18n()

const selectedSet = computed(() => {
  const set = new Set<string>()
  for (const tag of props.selectedTags) {
    const trimmed = tag.trim()
    if (trimmed) set.add(trimmed.toLocaleLowerCase())
  }
  return set
})

const selectedCount = computed(() => props.selectedTags.length)
const filterActive = computed(() => selectedCount.value > 0)

const buttonLabel = computed(() => {
  if (selectedCount.value === 0) {
    return t("curated.tagFilterTitle")
  }
  if (selectedCount.value === 1) {
    return t("curated.tagFilterSelectedList", { tags: props.selectedTags[0] })
  }
  return t("curated.tagFilterSelectedCount", { count: selectedCount.value })
})

const menuFacets = computed(() => {
  const selectedNames = new Set(selectedSet.value)
  const fromFacets = [...props.facets]
  for (const tag of props.selectedTags) {
    const trimmed = tag.trim()
    if (!trimmed) continue
    if (fromFacets.some((facet) => facet.name.toLocaleLowerCase() === trimmed.toLocaleLowerCase())) {
      continue
    }
    fromFacets.unshift({ name: trimmed, count: 0 })
  }
  return fromFacets.sort((left, right) => {
    const leftSelected = selectedNames.has(left.name.toLocaleLowerCase())
    const rightSelected = selectedNames.has(right.name.toLocaleLowerCase())
    if (leftSelected !== rightSelected) {
      return leftSelected ? -1 : 1
    }
    return right.count - left.count || left.name.localeCompare(right.name)
  })
})

function isSelected(tag: string): boolean {
  return selectedSet.value.has(tag.trim().toLocaleLowerCase())
}
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        data-curated-tag-filter-toggle
        class="relative size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground aria-pressed:text-primary lg:size-9"
        :aria-label="t('curated.tagFilterTitle')"
        :aria-pressed="filterActive"
        :aria-description="filterActive ? buttonLabel : undefined"
        :title="buttonLabel"
      >
        <Tags class="size-5" aria-hidden="true" />
        <span
          v-if="filterActive"
          class="absolute -top-0.5 -right-0.5 min-w-4 rounded-full bg-primary px-1 text-[10px] leading-4 font-medium text-primary-foreground tabular-nums"
          aria-hidden="true"
        >{{ selectedCount }}</span>
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent
      align="end"
      class="w-64 max-w-[calc(100vw-1rem)] border-border/70"
      data-mobile-sheet
      data-curated-tag-filter-menu
    >
      <DropdownMenuLabel class="font-normal text-muted-foreground">
        {{ t("curated.tagFilterTitle") }}
        <span data-page-count class="block text-xs tabular-nums">{{ summary }}</span>
      </DropdownMenuLabel>
      <p
        v-if="selectedCount > 0"
        class="px-2 pb-1 text-xs leading-relaxed wrap-anywhere text-muted-foreground"
        data-curated-tag-filter-selected
      >
        {{ t("curated.tagFilterSelectedList", { tags: selectedTags.join(" · ") }) }}
      </p>
      <DropdownMenuSeparator />
      <DropdownMenuGroup>
        <DropdownMenuItem
          class="min-h-11 lg:min-h-8"
          data-curated-tag-filter-clear
          :disabled="selectedCount === 0"
          @click="emit('clear')"
        >
          <Check v-if="selectedCount === 0" aria-hidden="true" />
          <Tags v-else aria-hidden="true" />
          {{ t("curated.tagFilterAll") }}
        </DropdownMenuItem>
      </DropdownMenuGroup>
      <DropdownMenuSeparator />
      <DropdownMenuGroup v-if="menuFacets.length > 0" class="max-h-64 overflow-y-auto">
        <DropdownMenuCheckboxItem
          v-for="tag in menuFacets"
          :key="tag.name"
          class="min-h-11 lg:min-h-8"
          :model-value="isSelected(tag.name)"
          :data-curated-tag-filter-option="tag.name"
          @select.prevent
          @update:model-value="emit('toggleTag', tag.name)"
        >
          <span class="min-w-0 flex-1 truncate">{{ tag.name }}</span>
          <span class="shrink-0 tabular-nums text-xs text-muted-foreground">
            · {{ tag.count }}
          </span>
        </DropdownMenuCheckboxItem>
      </DropdownMenuGroup>
      <p v-else class="px-2 py-1.5 text-sm text-muted-foreground">
        {{ t("curated.tagFilterEmpty") }}
      </p>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
