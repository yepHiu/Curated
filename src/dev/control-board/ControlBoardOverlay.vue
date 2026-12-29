<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue"
import { BarChart3, LayoutGrid, Maximize2, Minus, Plus, RotateCcw, X } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { useTheme } from "@/composables/use-theme"
import BoardViewport from "./BoardViewport.vue"
import BoardSearchBar from "./BoardSearchBar.vue"
import BoardCoverageSummary from "./BoardCoverageSummary.vue"
import SpecimenFrame from "./SpecimenFrame.vue"
import SpecimenErrorBoundary from "./SpecimenErrorBoundary.vue"
import OverlayPreview from "./OverlayPreview.vue"
import PreviewSandbox from "./PreviewSandbox.vue"
import SpecimenInspectorPanel from "./SpecimenInspectorPanel.vue"
import { buildCoverageSummary } from "./reference-format"
import { BOARD_SECTIONS, type BoardLocale, type BoardThemeMode, type BoardWidthPreset, type ControlSectionId, type ControlSpecimen, type SpecimenStateId } from "./types"
import { BOARD_SPECIMENS } from "./registry"
import { DEPRECATED_SPECIMENS } from "./registry/deprecated"
import { COVERAGE_MANIFEST } from "./coverage-manifest"

const open = defineModel<boolean>("open", { required: true })

const { resolvedMode } = useTheme()
const viewportRef = ref<InstanceType<typeof BoardViewport> | null>(null)

const dialog = ref<HTMLDialogElement | null>(null)
const scale = ref(1)
const showOverview = ref(true)
const panX = ref(32)
const panY = ref(24)
const searchQuery = ref("")
const coverageOpen = ref(false)
const selectedId = ref<string | null>(null)
const highlightedId = ref<string | null>(null)
const trySpecimenId = ref<string | null>(null)

/** 全局默认预览参数（不污染主应用主题、语言或 localStorage） */
const globalPreviewTheme = ref<BoardThemeMode>(resolvedMode.value)
const globalPreviewLocale = ref<BoardLocale>("zh-CN")

const perSpecimenState = reactive<Record<string, SpecimenStateId>>({})
const perSpecimenTheme = reactive<Record<string, BoardThemeMode>>({})
const perSpecimenLocale = reactive<Record<string, BoardLocale>>({})
const perSpecimenWidth = reactive<Record<string, BoardWidthPreset>>({})
const perSpecimenResetKey = reactive<Record<string, number>>({})
const inspector = ref<InstanceType<typeof SpecimenInspectorPanel> | null>(null)
const loadingIds = reactive(new Set<string>())
const failedMessages = reactive<Record<string, string>>({})

let previousFocus: Element | null = null
let highlightTimer: number | undefined

const failedIdSet = computed(() => new Set(Object.keys(failedMessages)))

const selectedSpecimen = computed(() =>
  selectedId.value ? BOARD_SPECIMENS.find((s) => s.id === selectedId.value) ?? null : null,
)

const trySpecimen = computed(() =>
  trySpecimenId.value ? BOARD_SPECIMENS.find((s) => s.id === trySpecimenId.value) ?? null : null,
)

const coverageRows = computed(() =>
  buildCoverageSummary(BOARD_SPECIMENS, COVERAGE_MANIFEST, failedIdSet.value, loadingIds),
)

watch(selectedSpecimen, (item) => {
  if (!item) trySpecimenId.value = null
})

watch([perSpecimenWidth, perSpecimenState], () => {
  const item = selectedSpecimen.value
  if (item) void nextTick(() => viewportRef.value?.focusElement('[data-specimen-frame="' + item.id + '"]'))
})

const groupedSections = computed(() =>
  BOARD_SECTIONS.map((section) => {
    const items = BOARD_SPECIMENS.filter((s) => s.section === section.id)
    const groups = new Map<string, ControlSpecimen[]>()
    for (const item of items) {
      const list = groups.get(item.group) ?? []
      list.push(item)
      groups.set(item.group, list)
    }
    return {
      section,
      count: items.length,
      groups: [...groups.entries()].map(([name, specimens]) => ({ name, specimens })),
    }
  }),
)

function stateOf(specimen: ControlSpecimen): SpecimenStateId {
  return perSpecimenState[specimen.id] ?? specimen.defaultState ?? specimen.states[0] ?? "default"
}

function themeOf(specimen: ControlSpecimen): BoardThemeMode {
  return perSpecimenTheme[specimen.id] ?? globalPreviewTheme.value
}

function localeOf(specimen: ControlSpecimen): BoardLocale {
  return perSpecimenLocale[specimen.id] ?? globalPreviewLocale.value
}

function widthOf(specimen: ControlSpecimen): BoardWidthPreset {
  return perSpecimenWidth[specimen.id] ?? specimen.defaultWidth ?? "auto"
}

function usesFullWidth(specimen: ControlSpecimen) {
  return specimen.section === "business" || specimen.symbolName === "Field"
    || specimen.id === "typo.icons.lucide-set" || specimen.id === "token.color.semantic-palette"
}

function stageWidth(specimen: ControlSpecimen) {
  if (specimen.stageMinWidth) return specimen.stageMinWidth
  return ["typography", "surfaces"].includes(specimen.section) ? 460 : 340
}

function resetKeyOf(specimen: ControlSpecimen): number {
  return perSpecimenResetKey[specimen.id] ?? 0
}

function resetSpecimen(specimen: ControlSpecimen) {
  delete perSpecimenState[specimen.id]
  delete perSpecimenTheme[specimen.id]
  delete perSpecimenLocale[specimen.id]
  delete perSpecimenWidth[specimen.id]
  perSpecimenResetKey[specimen.id] = (perSpecimenResetKey[specimen.id] ?? 0) + 1
  if (trySpecimenId.value === specimen.id) {
    trySpecimenId.value = null
  }
}

function handleFailureChange(specimenId: string, failed: boolean, message?: string) {
  if (failed) {
    loadingIds.delete(specimenId)
    failedMessages[specimenId] = message ?? "未知渲染异常"
  } else {
    delete failedMessages[specimenId]
  }
}

async function copySpecimenRef(specimen: ControlSpecimen) {
  locateSpecimen(specimen)
  await nextTick()
  await inspector.value?.copyRef()
}

// Preview the real instance beneath the results. Cancelling restores the previous view.
let beforeSearch: { x: number; y: number; scale: number } | undefined
const previewId = ref<string>()
function previewResult(item?: ControlSpecimen) {
  previewId.value = item?.id
  if (!item) {
    if (beforeSearch) {
      panX.value = beforeSearch.x
      panY.value = beforeSearch.y
      scale.value = beforeSearch.scale
      beforeSearch = undefined
    }
    return
  }
  beforeSearch ??= { x: panX.value, y: panY.value, scale: scale.value }
  const bottom = dialog.value?.querySelector("[data-board-search-results]")?.getBoundingClientRect().bottom
  viewportRef.value?.focusElement('[data-specimen-frame="' + item.id + '"]', 1, bottom)
}

function locateSpecimen(specimen: ControlSpecimen) {
  previewResult()
  showOverview.value = false
  if (specimen.id !== trySpecimenId.value) trySpecimenId.value = null
  selectedId.value = specimen.id
  coverageOpen.value = false
  highlightedId.value = specimen.id
  searchQuery.value = ""
  void nextTick(() => {
    viewportRef.value?.focusElement(`[data-specimen-frame="${specimen.id}"]`, Math.max(scale.value, 1))
  })
  window.clearTimeout(highlightTimer)
  highlightTimer = window.setTimeout(() => {
    if (highlightedId.value === specimen.id) highlightedId.value = null
  }, 2400)
}

function overview() {
  previewResult()
  coverageOpen.value = false
  selectedId.value = null
  trySpecimenId.value = null
  searchQuery.value = ""
  showOverview.value = true
  void nextTick(() => viewportRef.value?.fitOverview())
}

function jumpToSection(sectionId: ControlSectionId) {
  previewResult()
  coverageOpen.value = false
  showOverview.value = false
  trySpecimenId.value = null
  selectedId.value = null
  searchQuery.value = ""
  void nextTick(() => viewportRef.value?.focusElement('[data-board-section="' + sectionId + '"]'))
}

function toggleInteractive(specimen: ControlSpecimen, next: boolean) {
  trySpecimenId.value = next ? specimen.id : null
}

watch(trySpecimenId, (next, previous) => {
  if (!next && previous && previous === selectedId.value) {
    void nextTick(() => dialog.value?.querySelector<HTMLElement>("[data-board-try]")?.focus({ preventScroll: true }))
  }
})

function closeBoard() {
  dialog.value?.close?.()
  open.value = false
}

function handleKeydown(event: KeyboardEvent) {
  if (!open.value) return
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.stopPropagation()
    event.preventDefault()
    dialog.value?.querySelector<HTMLInputElement>("[data-board-search]")?.select()
    return
  }
  if (event.metaKey || event.ctrlKey) {
    if (event.key === "0") {
      event.preventDefault()
      viewportRef.value?.resetTo100()
      return
    }
    if (event.key === "=" || event.key === "+") {
      event.preventDefault()
      viewportRef.value?.zoomBy(1.25)
      return
    }
    if (event.key === "-") {
      event.preventDefault()
      viewportRef.value?.zoomBy(0.8)
      return
    }
  }
  if (event.key !== "Escape" || event.isComposing) return
  event.preventDefault()
  event.stopPropagation()
  if (searchQuery.value) {
    searchQuery.value = ""
    return
  }
  if (trySpecimenId.value) {
    event.preventDefault()
    event.stopPropagation()
    trySpecimenId.value = null
    return
  }
  if (coverageOpen.value) {
    coverageOpen.value = false
    return
  }
  if (selectedId.value) {
    selectedId.value = null
    return
  }
  closeBoard()
}

watch(
  open,
  (isOpen) => {
    if (isOpen) {
      previousFocus = document.activeElement
      globalPreviewTheme.value = resolvedMode.value
      void nextTick(() => {
        dialog.value?.showModal?.()
        dialog.value?.querySelector<HTMLElement>("[data-board-search]")?.focus({ preventScroll: true })
        if (BOARD_SPECIMENS.length > 0) {
          viewportRef.value?.fitOverview()
        }
      })
    } else {
      trySpecimenId.value = null
      const focusTarget = previousFocus
      previousFocus = null
      void nextTick(() => {
        if (focusTarget instanceof HTMLElement && focusTarget.isConnected) {
          focusTarget.focus({ preventScroll: true })
        }
      })
    }
  },
  { immediate: true },
)

function handleResize() {
  if (showOverview.value) viewportRef.value?.fitOverview()
  else if (selectedId.value) viewportRef.value?.focusElement('[data-specimen-frame="' + selectedId.value + '"]')
}

onMounted(() => {
  window.addEventListener("keydown", handleKeydown, true)
  window.addEventListener("resize", handleResize)
})
onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleKeydown, true)
  window.removeEventListener("resize", handleResize)
  window.clearTimeout(highlightTimer)
})
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      v-if="open"
      data-control-board-overlay
      lang="zh-CN"
      role="dialog"
      @cancel.prevent
      aria-label="Curated UI 控件画板"
      class="fixed inset-0 m-0 size-full max-h-none max-w-none border-0 p-0 z-[95] flex flex-col overscroll-none bg-background text-foreground"
    >
      <header class="relative z-30 flex flex-wrap items-center gap-3 border-b border-border bg-surface px-4 py-3">
        <div class="flex items-center gap-2 shrink-0">
          <LayoutGrid class="size-5 text-primary" />
          <span class="font-semibold text-sm max-sm:sr-only">控件画板</span>
        </div>

        <BoardSearchBar
          v-model:query="searchQuery"
          :specimens="BOARD_SPECIMENS"
          :deprecated="DEPRECATED_SPECIMENS"
          @preview="previewResult"
          @locate="locateSpecimen"
        />

        <div class="flex items-center gap-1 ml-auto max-sm:gap-0">
          <div class="hidden sm:flex items-center gap-1 mr-1 border-r border-border pr-2">
            <Button
              size="sm"
              :variant="globalPreviewTheme === 'light' ? 'default' : 'ghost'"
              class="h-7 px-2 text-xs"
              @click="globalPreviewTheme = 'light'"
            >
              浅色
            </Button>
            <Button
              size="sm"
              :variant="globalPreviewTheme === 'dark' ? 'default' : 'ghost'"
              class="h-7 px-2 text-xs"
              @click="globalPreviewTheme = 'dark'"
            >
              深色
            </Button>
          </div>

          <div class="hidden md:flex items-center gap-0.5 mr-1 border-r border-border pr-2">
            <Button
              size="sm"
              :variant="globalPreviewLocale === 'zh-CN' ? 'default' : 'ghost'"
              class="h-7 px-2 text-xs"
              @click="globalPreviewLocale = 'zh-CN'"
            >
              中
            </Button>
            <Button
              size="sm"
              :variant="globalPreviewLocale === 'en' ? 'default' : 'ghost'"
              class="h-7 px-2 text-xs"
              @click="globalPreviewLocale = 'en'"
            >
              EN
            </Button>
            <Button
              size="sm"
              :variant="globalPreviewLocale === 'ja' ? 'default' : 'ghost'"
              class="h-7 px-2 text-xs"
              @click="globalPreviewLocale = 'ja'"
            >
              日
            </Button>
          </div>

          <Button
            size="icon-sm"
            variant="outline"
            aria-label="缩小画板"
            @click="viewportRef?.zoomBy(0.8)"
          >
            <Minus class="size-3.5" />
          </Button>
          <button class="min-w-[3rem] text-center font-mono text-xs tabular-nums" title="恢复 100%" @click="viewportRef?.resetTo100()">
            {{ Math.round(scale * 100) }}%
          </button>
          <Button
            size="icon-sm"
            variant="outline"
            aria-label="放大画板"
            @click="viewportRef?.zoomBy(1.25)"
          >
            <Plus class="size-3.5" />
          </Button>
          <Button
            size="sm"
            variant="outline"
            class="h-7 px-2 text-xs max-sm:hidden"
            @click="viewportRef?.resetTo100()"
          >
            <RotateCcw class="size-3" />
            100%
          </Button>
          <Button
            size="sm"
            variant="outline"
            class="h-7 px-2 text-xs"
            @click="overview"
          >
            <Maximize2 class="size-3" />
            全貌
          </Button>
          <Button
            size="sm"
            :variant="coverageOpen ? 'secondary' : 'ghost'"
            class="h-7 px-2 text-xs max-sm:px-1"
            @click="coverageOpen = !coverageOpen"
          >
            <BarChart3 class="size-3" />
            覆盖
          </Button>
          <Button
            size="sm"
            variant="ghost"
            class="h-7 px-2 text-xs"
            data-board-close
            @click="closeBoard"
          >
            <X class="size-3.5" />
            关闭
          </Button>
        </div>
      </header>

      <nav aria-label="分区导航" class="flex shrink-0 items-center gap-1 overflow-x-auto border-b border-border bg-surface px-3 py-1.5">
        <button
          v-for="(entry, index) in groupedSections"
          :key="entry.section.id"
          class="flex shrink-0 items-center gap-2 rounded-lg px-3 py-2 text-xs font-medium hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
          @click="jumpToSection(entry.section.id)"
        >
          <span class="font-mono text-muted-foreground">0{{ index + 1 }}</span>
          {{ entry.section.title }}
          <span class="text-muted-foreground">{{ entry.count }}</span>
        </button>
      </nav>
      <BoardCoverageSummary
        :rows="coverageRows"
        :failed="failedIdSet"
        @locate="locateSpecimen"
        :open="coverageOpen"
        @jump-section="jumpToSection"
      />

      <div class="relative flex min-h-0 flex-1 overflow-hidden max-md:flex-col">
        <BoardViewport
          @wheel="showOverview = false"
          @pointerdown="showOverview = false"
          ref="viewportRef"
          v-model:scale="scale"
          v-model:pan-x="panX"
          v-model:pan-y="panY"
        >
          <div class="board-layout" :style="{ '--label-scale': Math.min(5, Math.max(1, 0.78 / scale)) }">
            <section
              v-for="(entry, index) in groupedSections"
              :key="entry.section.id"
              :data-board-section="entry.section.id"
              :style="{ gridArea: entry.section.id }"
              class="board-section flex flex-col gap-7 rounded-3xl border border-border bg-surface p-7 shadow-card"
            >
              <button
                class="section-heading flex w-fit items-center gap-4 font-semibold hover:text-primary"
                @click="jumpToSection(entry.section.id)"
              >
                <span class="text-primary">0{{ index + 1 }}</span>
                {{ entry.section.title }}
              </button>

              <div
                v-for="group in entry.groups"
                :key="group.name"
                class="flex flex-col gap-3"
              >
                <h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                  {{ group.name }}
                </h3>
                <div class="flex flex-wrap items-start gap-3">
                  <SpecimenFrame
                    v-for="specimen in group.specimens"
                    :key="specimen.id"
                    :specimen="specimen"
                    :selected="selectedId === specimen.id"
                    :highlighted="(previewId ?? highlightedId) === specimen.id"
                    :failed="Boolean(failedMessages[specimen.id])"
                    @select="locateSpecimen(specimen)"
                  >
                    <SpecimenErrorBoundary
                      :specimen-id="specimen.id"
                      :title="specimen.title"
                      :source-file="specimen.sourceFile"
                      @failure-change="handleFailureChange"
                      @copy-ref="copySpecimenRef(specimen)"
                    >
                      <OverlayPreview
                        v-if="specimen.isOverlay"
                        :key="[themeOf(specimen), localeOf(specimen), trySpecimenId === specimen.id, resetKeyOf(specimen)].join('-')"
                        :specimen="specimen"
                        :width="widthOf(specimen)"
                        :theme="themeOf(specimen)"
                        :locale="localeOf(specimen)"
                        :interactive="trySpecimenId === specimen.id"
                        @loading="$event ? loadingIds.add(specimen.id) : loadingIds.delete(specimen.id)"
                        @exit="trySpecimenId = null"
                      />
                      <PreviewSandbox
                        v-else
                        :theme="themeOf(specimen)"
                        :locale="localeOf(specimen)"
                        :container-width="widthOf(specimen)"
                        :connection="specimen.id === 'desktop.connection.row'"
                        :full-width="usesFullWidth(specimen)"
                        :stage-min-width="stageWidth(specimen)"
                        :stage-min-height="specimen.stageMinHeight"
                      >
                        <component
                          :is="specimen.component"
                          :key="stateOf(specimen) + resetKeyOf(specimen)"
                          v-bind="specimen.props"
                          :state="stateOf(specimen)"
                          :interactive="trySpecimenId === specimen.id"
                          :container-width="widthOf(specimen)"
                          :locale="localeOf(specimen)"
                          :theme="themeOf(specimen)"
                          :reset-key="resetKeyOf(specimen)"
                        />
                      </PreviewSandbox>
                    </SpecimenErrorBoundary>
                  </SpecimenFrame>
                </div>
              </div>
            </section>
          </div>
        </BoardViewport>

        <SpecimenInspectorPanel
          ref="inspector"
          :key="selectedId ?? 'unselected'"
          :specimen="selectedSpecimen"
          :measured-width="selectedSpecimen ? stageWidth(selectedSpecimen) : undefined"
          @related="locateSpecimen"
          :state="selectedSpecimen ? stateOf(selectedSpecimen) : 'default'"
          :theme="selectedSpecimen ? themeOf(selectedSpecimen) : globalPreviewTheme"
          :locale="selectedSpecimen ? localeOf(selectedSpecimen) : globalPreviewLocale"
          :container-width="selectedSpecimen ? widthOf(selectedSpecimen) : 'auto'"
          :interactive="selectedSpecimen ? trySpecimenId === selectedSpecimen.id : false"
          :failed-message="selectedSpecimen ? failedMessages[selectedSpecimen.id] : undefined"
          @close="trySpecimenId = null; selectedId = null"
          @update:state="selectedSpecimen && (perSpecimenState[selectedSpecimen.id] = $event)"
          @update:theme="selectedSpecimen && (perSpecimenTheme[selectedSpecimen.id] = $event)"
          @update:locale="selectedSpecimen && (perSpecimenLocale[selectedSpecimen.id] = $event)"
          @update:container-width="selectedSpecimen && (perSpecimenWidth[selectedSpecimen.id] = $event)"
          @update:interactive="selectedSpecimen && toggleInteractive(selectedSpecimen, $event)"
          @reset="selectedSpecimen && resetSpecimen(selectedSpecimen)"
        />
      </div>

      <div
        v-if="trySpecimen"
        class="fixed bottom-4 left-1/2 z-[110] flex -translate-x-1/2 items-center gap-2 rounded-full border border-primary/40 glass-panel px-4 py-1.5 text-xs shadow-float"
      >
        <span>正在试用：<strong>{{ trySpecimen.title }}</strong>（演示态，不修改真实数据）</span>
        <Button
          size="sm"
          variant="outline"
          class="h-6 px-2 text-xs"
          @click="trySpecimenId = null"
        >
          退出试用
        </Button>
      </div>
    </dialog>
  </Teleport>
</template>

<style scoped>
:global(html[data-window-chrome="macos"] [data-control-board-overlay] > header) {
  padding-left: 96px;
}
/* Board labels are Chinese even when the surrounding application is not. */
[data-control-board-overlay] {
  --app-font-stack: var(--app-font-stack-zh);
  font-family: var(--app-font-stack);
}
.board-layout {
  display: grid;
  grid-template-columns: 1090px 1600px 1540px 1360px 2540px;
  grid-template-rows: auto 1fr;
  grid-template-areas:
    "typography icons primitives overlays business"
    "surfaces   icons primitives overlays business";
  align-items: start;
  gap: 60px;
  padding: 12px;
}
.board-section { min-width: 0; }
[data-board-section="business"] {
  display: block;
  columns: 2;
  column-gap: 44px;
}
[data-board-section="business"] > button { column-span: all; display: flex; margin-bottom: 58px; }
[data-board-section="business"] > div { break-inside: avoid; padding-bottom: 28px; }
.section-heading {
  font-size: 22px;
  transform: scale(var(--label-scale));
  transform-origin: left center;
  line-height: 1.2;
  margin-block: 30px;
}
</style>
