<script setup lang="ts">
import { computed } from "vue"
import { Search, X } from "lucide-vue-next"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { BOARD_SECTIONS, type ControlSpecimen, type DeprecatedSpecimen } from "./types"

const query = defineModel<string>("query", { required: true })

const props = defineProps<{
  specimens: readonly ControlSpecimen[]
  deprecated: readonly DeprecatedSpecimen[]
}>()

const emit = defineEmits<{
  locate: [specimen: ControlSpecimen]
}>()

const sectionTitleById = new Map(BOARD_SECTIONS.map((s) => [s.id, s.title]))

const normalized = computed(() => query.value.trim().toLowerCase())

const matchingActive = computed(() => {
  const q = normalized.value
  if (!q) return []
  return props.specimens.filter((s) => {
    const haystack = [
      s.id,
      s.title,
      s.subtitle,
      s.symbolName,
      s.variantLabel,
      s.group,
      s.sourceFile,
      sectionTitleById.get(s.section) ?? "",
      ...s.usedIn,
      ...(s.keywords ?? []),
    ]
      .join(" ")
      .toLowerCase()
    return haystack.includes(q)
  })
})

const matchingDeprecated = computed(() => {
  const q = normalized.value
  if (!q) return []
  return props.deprecated.filter((item) =>
    [item.id, item.title, item.formerPurpose, item.deprecatedReason, item.replacedById ?? ""]
      .join(" ")
      .toLowerCase()
      .includes(q),
  )
})

const exactMatch = computed(() =>
  matchingActive.value.find((s) => s.id.toLowerCase() === normalized.value),
)

function onSubmit() {
  if (exactMatch.value) {
    emit("locate", exactMatch.value)
  } else if (matchingActive.value.length > 0) {
    emit("locate", matchingActive.value[0]!)
  }
}

function clear() {
  query.value = ""
}
</script>

<template>
  <div
    class="relative min-w-0 flex-1 max-w-md"
    @pointerdown.stop
  >
    <div class="relative flex items-center">
      <Search class="pointer-events-none absolute left-2.5 size-3.5 text-muted-foreground" />
      <Input
        v-model="query"
        data-board-search
        type="search"
        placeholder="搜索名称、组件名、稳定 ID、变体或页面…"
        class="h-8 pl-8 pr-8 text-xs"
        @keydown.enter.prevent="onSubmit"
      />
      <Button
        v-if="query"
        size="icon-sm"
        variant="ghost"
        class="absolute right-0.5 size-7"
        aria-label="清除搜索"
        @click="clear"
      >
        <X class="size-3.5" />
      </Button>
    </div>

    <div
      v-if="normalized"
      data-board-search-results
      class="glass-panel absolute top-full left-0 right-0 z-50 mt-1.5 max-h-72 overflow-y-auto rounded-xl border p-1.5 text-xs shadow-float"
    >
      <template v-if="matchingActive.length > 0 || matchingDeprecated.length > 0">
        <button
          v-for="item in matchingActive.slice(0, 16)"
          :key="item.id"
          type="button"
          class="flex w-full flex-col gap-0.5 rounded-lg px-2.5 py-1.5 text-left transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          @click="emit('locate', item)"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="font-medium text-foreground truncate">{{ item.title }}</span>
            <span class="shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
              {{ sectionTitleById.get(item.section) }}
            </span>
          </div>
          <div class="flex items-center gap-2 text-[11px] text-muted-foreground">
            <span class="font-mono truncate">{{ item.id }}</span>
            <span class="truncate">{{ item.variantLabel }}</span>
          </div>
        </button>

        <div
          v-for="dep in matchingDeprecated"
          :key="dep.id"
          data-board-deprecated-notice
          class="mt-1 rounded-lg border border-amber-500/40 bg-amber-500/10 p-2 text-[11px]"
        >
          <div class="font-semibold text-amber-900 dark:text-amber-200">
            已退役：{{ dep.title }}（{{ dep.id }}）
          </div>
          <p class="mt-0.5 text-muted-foreground">
            原因：{{ dep.deprecatedReason }} · 退役日期：{{ dep.deprecatedAt }}
          </p>
          <p
            v-if="dep.replacedById"
            class="mt-0.5 font-mono text-foreground"
          >
            替代项：{{ dep.replacedById }}（不会静默跳转）
          </p>
        </div>
      </template>

      <div
        v-else
        class="flex items-center justify-between gap-2 px-2.5 py-2 text-muted-foreground"
      >
        <span>未找到匹配的控件样例</span>
        <Button
          size="sm"
          variant="ghost"
          @click="clear"
        >
          清除条件
        </Button>
      </div>
    </div>
  </div>
</template>
