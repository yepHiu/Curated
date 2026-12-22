<script setup lang="ts">
import { ListChecks } from "lucide-vue-next"
import { useMobileHeaderOverflow, useMobileHeaderOverflowItems } from "@/composables/use-mobile-header-overflow"
import { computed } from "vue"
import { Clock, Film, Users } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import LibraryBatchActions from "@/components/jav-library/LibraryBatchActions.vue"
import LibraryBatchToggle from "@/components/jav-library/LibraryBatchToggle.vue"
import { Separator } from "@/components/ui/separator"
import { TabsList, TabsTrigger } from "@/components/ui/tabs"

const props = defineProps<{
  batchMode: boolean
  showSelectVisible: boolean
  selectVisibleDisabled: boolean
  currentView?: "timeline" | "actors" | "movies"
}>()

const emit = defineEmits<{
  enterBatchMode: []
  selectVisible: []
  exitBatchMode: []
  selectView: [view: "timeline" | "actors" | "movies"]
}>()

const { t } = useI18n()
const { isMobileHeader } = useMobileHeaderOverflow()
const views = [
  { value: "timeline", label: "curated.tabTimeline", icon: Clock },
  { value: "actors", label: "curated.tabActors", icon: Users },
  { value: "movies", label: "curated.tabMovies", icon: Film },
] as const

const mobileOverflowActive = computed(() => isMobileHeader.value)
useMobileHeaderOverflowItems("curated-frames", () => {
  if (!mobileOverflowActive.value) return []
  const items = views.map((view) => ({
    id: `frames-view-${view.value}`,
    label: t(view.label),
    icon: view.icon,
    active: props.currentView === view.value,
    onSelect: () => emit("selectView", view.value),
  }))
  if (!props.batchMode) {
    items.push({
      id: "frames-batch-manage",
      label: t("library.batchManage"),
      icon: ListChecks,
      active: false,
      onSelect: () => emit("enterBatchMode"),
    })
  }
  return items
})
</script>

<template>
  <Teleport v-if="batchMode" defer to="[data-shell-frame-tools]">
    <LibraryBatchActions
      :show-select-visible="showSelectVisible"
      :select-visible-disabled="selectVisibleDisabled"
      @select-visible="emit('selectVisible')"
      @exit="emit('exitBatchMode')"
    />
  </Teleport>
  <Teleport v-if="!isMobileHeader" defer to="[data-shell-frame-tabs]">
    <TabsList class="glass-control -my-[3px] h-auto shrink-0 bg-(--glass-control)" :aria-label="t('curated.title')">
      <TabsTrigger
        v-for="view in views"
        :key="view.value"
        :value="view.value"
        :aria-label="t(view.label)"
        :title="t(view.label)"
        class="size-11 flex-none p-0 hover:text-foreground data-[state=active]:bg-accent data-[state=active]:shadow-none lg:size-9"
      >
        <component :is="view.icon" class="size-5" aria-hidden="true" />
      </TabsTrigger>
    </TabsList>
  </Teleport>
  <Teleport defer to="[data-shell-frame-actions]">
    <slot name="actions-start" />
    <LibraryBatchToggle v-if="!batchMode && !isMobileHeader" data-curated-batch-trigger @click="emit('enterBatchMode')" />
    <Separator v-if="!isMobileHeader" orientation="vertical" class="bg-foreground/20 data-[orientation=vertical]:h-5" />
  </Teleport>
</template>
