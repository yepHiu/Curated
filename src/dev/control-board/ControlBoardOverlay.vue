<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue"
import { BarChart3, Maximize2, Minus, Plus, RotateCcw, X } from "lucide-vue-next"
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
import { copyTextToClipboard } from "@/lib/clipboard"
import { formatSpecimenReference } from "./reference-format"
import { BOARD_SECTIONS, type BoardLocale, type BoardThemeMode, type BoardWidthPreset, type ControlSectionId, type ControlSpecimen, type SpecimenStateId } from "./types"
import { BOARD_SPECIMENS } from "./registry"
import { DEPRECATED_SPECIMENS } from "./registry/deprecated"
import { COVERAGE_MANIFEST } from "./coverage-manifest"

const open = defineModel<boolean>("open", { required: true })

const { resolvedMode } = useTheme()
const viewportRef = ref<InstanceType<typeof BoardViewport> | null>(null)

const dialog = ref<HTMLDialogElement | null>(null)
const scale = ref(1)
const panX = ref(32)
const panY = ref(24)
const searchQuery = ref("")
const coverageOpen = ref(true)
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
  buildCoverageSummary(BOARD_SPECIMENS, COVERAGE_MANIFEST, failedIdSet.value),
)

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
    failedMessages[specimenId] = message ?? "未知渲染异常"
  } else {
    delete failedMessages[specimenId]
  }
}

async function copySpecimenRef(specimen: ControlSpecimen) {
  const text = formatSpecimenReference(specimen, {
    state: stateOf(specimen),
    theme: themeOf(specimen),
    locale: localeOf(specimen),
    containerWidth: widthOf(specimen),
  })
  try {
    await copyTextToClipboard(text)
  } catch {
    selectedId.value = specimen.id
  }
}

function locateSpecimen(specimen: ControlSpecimen) {
  if (specimen.id !== trySpecimenId.value) trySpecimenId.value = null
  selectedId.value = specimen.id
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

function jumpToSection(sectionId: ControlSectionId) {
  viewportRef.value?.focusElement(`[data-board-section="${sectionId}"]`, Math.min(scale.value, 1))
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
  if (event.key !== "Escape") return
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
          viewportRef.value?.resetTo100()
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

onMounted(() => window.addEventListener("keydown", handleKeydown, true))
onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleKeydown, true)
  window.clearTimeout(highlightTimer)
})
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      v-if="open"
      data-control-board-overlay
      role="dialog"
      @cancel.prevent
      aria-label="Curated UI 控件画板"
      class="fixed inset-0 m-0 size-full max-h-none max-w-none border-0 p-0 z-[95] flex flex-col overscroll-none bg-background text-foreground"
    >
      <header class="flex flex-wrap items-center gap-2 border-b border-border bg-surface px-3 py-2">
        <div class="flex items-center gap-2 shrink-0">
          <span class="font-semibold text-sm">控件画板</span>
          <span class="rounded border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] font-bold tracking-wider text-amber-800 dark:text-amber-300">
            单一实现
          </span>
        </div>

        <BoardSearchBar
          v-model:query="searchQuery"
          :specimens="BOARD_SPECIMENS"
          :deprecated="DEPRECATED_SPECIMENS"
          @locate="locateSpecimen"
        />

        <div class="flex flex-wrap items-center gap-1 ml-auto">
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
          <span class="min-w-[3.2rem] text-center font-mono text-xs tabular-nums">
            {{ Math.round(scale * 100) }}%
          </span>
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
            class="h-7 px-2 text-xs"
            @click="viewportRef?.resetTo100()"
          >
            <RotateCcw class="size-3" />
            100%
          </Button>
          <Button
            size="sm"
            variant="outline"
            class="h-7 px-2 text-xs"
            @click="viewportRef?.fitOverview()"
          >
            <Maximize2 class="size-3" />
            全貌
          </Button>
          <Button
            size="sm"
            :variant="coverageOpen ? 'secondary' : 'ghost'"
            class="h-7 px-2 text-xs"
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

      <BoardCoverageSummary
        :rows="coverageRows"
        :open="coverageOpen"
        @jump-section="jumpToSection"
      />

      <div class="flex min-h-0 flex-1 overflow-hidden">
        <BoardViewport
          ref="viewportRef"
          v-model:scale="scale"
          v-model:pan-x="panX"
          v-model:pan-y="panY"
        >
          <div class="flex flex-col gap-12 p-6">
            <section
              v-for="entry in groupedSections"
              :key="entry.section.id"
              :data-board-section="entry.section.id"
              class="flex flex-col gap-5 rounded-3xl border border-border bg-surface/60 p-6 min-w-[960px]"
            >
              <header class="flex flex-wrap items-baseline justify-between gap-2 border-b border-border pb-3">
                <div>
                  <h2 class="text-lg font-bold text-foreground">
                    {{ entry.section.title }}
                  </h2>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    {{ entry.section.subtitle }}
                  </p>
                </div>
                <span class="rounded-full border border-border bg-muted px-2.5 py-0.5 font-mono text-[11px] text-muted-foreground tabular-nums">
                  {{ entry.count }} 项 · {{ entry.section.plannedPhase }}
                </span>
              </header>

              <div
                v-if="entry.groups.length === 0"
                class="rounded-2xl border border-dashed border-border p-8 text-center text-xs text-muted-foreground"
              >
                该分区将在 {{ entry.section.plannedPhase }} 反查并接入产品唯一实现。
              </div>

              <div
                v-for="group in entry.groups"
                :key="group.name"
                class="flex flex-col gap-3"
              >
                <h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                  {{ group.name }}
                </h3>
                <div class="flex flex-wrap items-start gap-5">
                  <SpecimenFrame
                    v-for="specimen in group.specimens"
                    :key="specimen.id"
                    :specimen="specimen"
                    :selected="selectedId === specimen.id"
                    :highlighted="highlightedId === specimen.id"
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
                        @exit="trySpecimenId = null"
                      />
                      <PreviewSandbox
                        v-else
                        :theme="themeOf(specimen)"
                        :locale="localeOf(specimen)"
                        :container-width="widthOf(specimen)"
                        :stage-min-width="specimen.stageMinWidth"
                        :stage-min-height="specimen.stageMinHeight"
                      >
                        <component
                          :is="specimen.component"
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
          :specimen="selectedSpecimen"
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
