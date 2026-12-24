<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { ArrowUpDown, Check, Filter, ListChecks } from "lucide-vue-next"
import { useMobileHeaderOverflow, useMobileHeaderOverflowItems } from "@/composables/use-mobile-header-overflow"
import type { ComicReadStatus } from "@/domain/comic/types"
import type { BookLibrarySortValue } from "@/lib/book-library-query"
import type { TagCountEntry } from "@/lib/library-stats"
import LibraryBatchActions from "@/components/jav-library/LibraryBatchActions.vue"
import LibraryBatchToggle from "@/components/jav-library/LibraryBatchToggle.vue"
import LibraryFilterChips, { type FilterChip } from "@/components/jav-library/LibraryFilterChips.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Separator } from "@/components/ui/separator"
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

const props = withDefaults(
  defineProps<{
    kind: "photos" | "comics"
    count: number
    sort: BookLibrarySortValue
    searchQuery?: string
    tag?: string
    tagOptions?: readonly TagCountEntry[]
    favorite?: boolean
    readStatus?: ComicReadStatus | "all"
    batchMode?: boolean
  }>(),
  {
    searchQuery: "",
    tag: "",
    readStatus: "all",
  },
)

const emit = defineEmits<{
  sort: [value: BookLibrarySortValue]
  clearSearch: []
  updateTag: [value: string]
  updateFavorite: [value: boolean]
  updateReadStatus: [value: ComicReadStatus | "all"]
  enterBatchMode: []
  selectVisible: []
  exitBatchMode: []
}>()

const { t } = useI18n()
const sortOptions = { addedAt: "sortByAdded", fileName: "sortByFileName" } as const
const readStatusOptions = {
  all: "comics.filterAll",
  unread: "comics.filterUnread",
  reading: "comics.filterReading",
  read: "comics.filterRead",
} as const

/** 每个条件只清除自己，保留同一地址中的其他筛选项。 */
const chips = computed<FilterChip[]>(() => {
  const next: FilterChip[] = []
  const query = props.searchQuery.trim()
  if (query) {
    next.push({ key: "q", label: query, clear: /* 清除关键词。 */ () => emit("clearSearch") })
  }
  if (props.tag) {
    next.push({ key: "tag", label: props.tag, clear: /* 清除精确标签。 */ () => emit("updateTag", "") })
  }
  if (props.kind === "comics" && props.favorite) {
    next.push({
      key: "favorite",
      label: t("comics.filterFavorite"),
      clear: /* 取消仅看收藏。 */ () => emit("updateFavorite", false),
    })
  }
  if (props.kind === "comics" && props.readStatus !== "all") {
    next.push({
      key: "readStatus",
      label: t(readStatusOptions[props.readStatus]),
      clear: /* 恢复全部阅读状态。 */ () => emit("updateReadStatus", "all"),
    })
  }
  return next
})

/** 角标只统计菜单里的筛选条件，关键词不计入。 */
const filterCount = computed(() => chips.value.length - (props.searchQuery.trim() ? 1 : 0))

const { isMobileHeader } = useMobileHeaderOverflow()

/** 只接受漫画墙支持的阅读状态。 */
function selectReadStatus(value: unknown) {
  if (value === "unread" || value === "reading" || value === "read" || value === "all") {
    emit("updateReadStatus", value)
  }
}

useMobileHeaderOverflowItems("book-library", () => {
  if (!isMobileHeader.value || props.batchMode || !props.count) return []
  return [
    {
      id: "book-batch-manage",
      label: t("library.batchManage"),
      icon: ListChecks,
      onSelect: () => emit("enterBatchMode"),
    },
  ]
})
</script>

<template>
  <h1 class="sr-only">{{ t(`nav.${kind}`) }}</h1>
  <Teleport v-if="isMobileHeader && !batchMode && chips.length" defer to="[data-shell-mobile-chips]">
    <LibraryFilterChips :chips="chips" />
  </Teleport>
  <Teleport defer to="[data-shell-movie-tools]">
    <LibraryBatchActions
      v-if="batchMode"
      :select-visible-disabled="!count"
      @select-visible="emit('selectVisible')"
      @exit="emit('exitBatchMode')"
    />
    <LibraryFilterChips v-else-if="!isMobileHeader && chips.length" :chips="chips" />
  </Teleport>
  <Teleport v-if="!batchMode && (count || chips.length)" defer to="[data-shell-movie-actions]">
    <div data-book-actions class="flex shrink-0 items-center gap-[inherit]">
      <DropdownMenu v-if="kind === 'comics' || tagOptions?.length || tag">
        <DropdownMenuTrigger as-child>
          <Button
            type="button"
            data-book-filter-trigger
            variant="ghost"
            size="icon"
            class="relative size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground aria-pressed:text-primary lg:size-9"
            :aria-label="t('library.savedViewFilters')"
            :title="t('library.savedViewFilters')"
            :aria-pressed="filterCount > 0"
          >
            <Filter class="size-5" aria-hidden="true" />
            <Badge v-if="filterCount" class="absolute top-0 right-0 h-4 min-w-4 px-1 py-0 text-[10px] tabular-nums">
              {{ filterCount }}
            </Badge>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent data-mobile-sheet align="end" class="w-64 max-w-[calc(100vw-1rem)] border-border/70" data-book-filter-menu>
          <DropdownMenuLabel class="flex items-center justify-between font-normal text-muted-foreground">
            {{ t("library.savedViewFilters") }}
            <span data-page-count class="text-xs tabular-nums">{{ t("bookBrowser.bookCount", { count }) }}</span>
          </DropdownMenuLabel>
          <template v-if="kind === 'comics'">
            <DropdownMenuSeparator />
            <DropdownMenuCheckboxItem
              data-book-filter-favorite
              class="min-h-11 lg:min-h-8"
              :model-value="favorite"
              @select.prevent
              @update:model-value="emit('updateFavorite', $event === true)"
            >
              {{ t("comics.filterFavorite") }}
            </DropdownMenuCheckboxItem>
            <DropdownMenuSeparator />
            <DropdownMenuLabel class="font-normal text-muted-foreground">
              {{ t("comics.filterReadStatus") }}
            </DropdownMenuLabel>
            <DropdownMenuRadioGroup :model-value="readStatus" @update:model-value="selectReadStatus">
              <DropdownMenuRadioItem
                v-for="(label, value) in readStatusOptions"
                :key="value"
                :value="value"
                class="min-h-11 lg:min-h-8"
                :data-book-filter-read-status="value"
              >
                {{ t(label) }}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </template>
          <template v-if="tagOptions?.length || tag">
            <DropdownMenuSeparator />
            <DropdownMenuLabel class="font-normal text-muted-foreground">{{ t("library.savedViewTag") }}</DropdownMenuLabel>
            <DropdownMenuRadioGroup :model-value="tag" class="max-h-60 overflow-y-auto">
              <DropdownMenuRadioItem value="" class="min-h-11 lg:min-h-8" @select="emit('updateTag', '')">
                {{ t("comics.filterAll") }}
              </DropdownMenuRadioItem>
              <DropdownMenuRadioItem
                v-for="option in tagOptions"
                :key="option.tag"
                :data-book-filter-tag="option.tag"
                :value="option.tag"
                class="min-h-11 lg:min-h-8"
                @select="emit('updateTag', option.tag)"
              >
                <span class="min-w-0 flex-1 truncate" :title="option.tag">{{ option.tag }}</span>
                <span class="text-xs tabular-nums text-muted-foreground">{{ option.count }}</span>
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </template>
        </DropdownMenuContent>
      </DropdownMenu>
      <DropdownMenu>
        <DropdownMenuTrigger as-child>
          <Button
            type="button"
            data-book-sort-trigger
            variant="ghost"
            size="icon"
            class="size-11 rounded-2xl text-muted-foreground hover:bg-muted/70 hover:text-foreground aria-pressed:text-primary lg:size-9"
            :aria-label="t('library.savedViewSort')"
            :title="t(`${kind}.${sortOptions[sort]}`)"
            :aria-pressed="sort !== 'addedAt'"
          >
            <ArrowUpDown class="size-5" aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent data-mobile-sheet align="end" class="w-56 border-border/70" data-book-sort-menu>
          <DropdownMenuLabel class="flex items-center justify-between font-normal text-muted-foreground">
            {{ t("library.savedViewSort") }}
            <span data-page-count class="text-xs tabular-nums">{{ t("bookBrowser.bookCount", { count }) }}</span>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem
              v-for="(label, value) in sortOptions"
              :key="value"
              class="min-h-11 lg:min-h-8"
              :data-book-sort-option="value"
              @select="emit('sort', value)"
            >
              <Check v-if="sort === value" aria-hidden="true" />
              <ArrowUpDown v-else aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ t(`${kind}.${label}`) }}</span>
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <LibraryBatchToggle v-if="count && !isMobileHeader" @click="emit('enterBatchMode')" />
    </div>
    <Separator v-if="!isMobileHeader" orientation="vertical" class="bg-foreground/20 data-[orientation=vertical]:h-5" />
  </Teleport>
</template>
