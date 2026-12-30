<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue"
import { BarChart3, File, Files, Maximize2, Minus, PanelLeft, Pencil, Plus, RotateCcw, X } from "lucide-vue-next"
import { onBeforeRouteLeave, useRouter } from "vue-router"
import { armHomeScrollRestore } from "@/composables/use-home-scroll-preserve"
import { Button } from "@/components/ui/button"
import { useTheme } from "@/composables/use-theme"
import { randomUuid } from "@/lib/random-uuid"
import { useMediaQuery } from "@vueuse/core"
import BoardPageEditor from "./BoardPageEditor.vue"
import { useBoardPages, type CustomPage } from "./board-pages"
import BoardViewport from "./BoardViewport.vue"
import BoardSearchBar from "./BoardSearchBar.vue"
import BoardCoverageSummary from "./BoardCoverageSummary.vue"
import SpecimenFrame from "./SpecimenFrame.vue"
import SpecimenErrorBoundary from "./SpecimenErrorBoundary.vue"
import OverlayPreview from "./OverlayPreview.vue"
import PreviewSandbox from "./PreviewSandbox.vue"
import SpecimenInspectorPanel from "./SpecimenInspectorPanel.vue"
import { providePreviewQueue } from "./preview-queue"
import { buildCoverageSummary } from "./reference-format"
import { BOARD_SECTIONS, type BoardLocale, type BoardThemeMode, type BoardWidthPreset, type ControlSectionId, type ControlSpecimen, type SpecimenStateId } from "./types"
import { BOARD_SPECIMENS } from "./registry"
import { DEPRECATED_SPECIMENS } from "./registry/deprecated"
import { COVERAGE_MANIFEST } from "./coverage-manifest"

const router = useRouter()

const { resolvedMode } = useTheme()
const viewportRef = ref<InstanceType<typeof BoardViewport> | null>(null)

const board = ref<HTMLElement | null>(null)
// Keep high-frequency zoom feedback outside the component tree render loop.
const zoomLabel = ref<HTMLElement>()
function updateZoom(percent: number) {
  if (zoomLabel.value) zoomLabel.value.textContent = percent + "%"
}
const { pages, custom, save, remove, homeFor, pageFor, storageError } = useBoardPages(BOARD_SPECIMENS)
const narrow = useMediaQuery("(max-width: 900px)")
const sidebarOpen = ref(!narrow.value)
watch(narrow, small => { sidebarOpen.value = !small })
const editing = ref<CustomPage>()
const currentId = ref("general")
const current = computed(() => pages.value.find(page => page.id === currentId.value) ?? pages.value[0]!)
const previewPage = ref<string>()
const visiblePage = computed(() => pages.value.find(page => page.id === previewPage.value) ?? current.value)
watch(currentId, id => {
  void nextTick(() => board.value?.querySelector('[data-board-page="' + CSS.escape(id) + '"]')?.scrollIntoView({ block: "nearest" }))
})
const showOverview = ref(true)
const searchQuery = ref("")
const coverageOpen = ref(false)
const selectedId = ref<string | null>(null)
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
const queue = providePreviewQueue()
const loadingIds = reactive(new Set(BOARD_SPECIMENS.map(s => s.id)))
watch(coverageOpen, open => queue.setInspecting(open))
const failedMessages = reactive<Record<string, string>>({})

let previousTitle: string

const failedIdSet = computed(() => new Set(Object.keys(failedMessages)))

const selectedSpecimen = computed(() =>
  selectedId.value ? BOARD_SPECIMENS.find((s) => s.id === selectedId.value) ?? null : null,
)

const trySpecimen = computed(() =>
  trySpecimenId.value ? BOARD_SPECIMENS.find((s) => s.id === trySpecimenId.value) ?? null : null,
)

const coverageManifest = computed(() => currentId.value === "all" ? COVERAGE_MANIFEST
  : COVERAGE_MANIFEST.filter(entry => entry.specimenIds.some(id => current.value.ids.has(id))))
const coverageRows = computed(() => buildCoverageSummary(
  BOARD_SPECIMENS.filter(item => current.value.ids.has(item.id)), coverageManifest.value, failedIdSet.value, loadingIds,
).filter(row => row.expected || row.pendingInventory))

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
      groups: [...groups.entries()].map(([name, specimens]) => ({ name, specimens })),
    }
  }),
)

const pageSections = computed(() => groupedSections.value.map(entry => {
  const groups = entry.groups.map(group => ({
    ...group,
    // Release module documents and their timers when leaving a page. Keep
    // lightweight samples mounted to preserve their in-progress edits.
    specimens: group.specimens.filter(item => !item.modulePreview || visiblePage.value.ids.has(item.id)),
    count: group.specimens.filter(item => visiblePage.value.ids.has(item.id)).length,
  }))
  const section = visiblePage.value.module && entry.section.id === "business"
    ? { ...entry.section, title: visiblePage.value.title } : entry.section
  return { section, groups, count: groups.reduce((sum, group) => sum + group.count, 0) }
}))
const visibleSections = computed(() => pageSections.value.filter(entry => entry.count))

// All section columns have fixed widths. Keep the stacked left column in place
// for the first fit and distribute the remaining component trees across frames.
const renderedSections = reactive(new Set<ControlSectionId>())
let sectionFrame: number | undefined
function renderSection(id: ControlSectionId) {
  if (renderedSections.has(id)) return
  renderedSections.add(id)
  for (const item of BOARD_SPECIMENS) {
    if (item.section === id && !item.stageMinHeight) loadingIds.delete(item.id)
  }
}
renderSection("typography")
renderSection("surfaces")

function loadNextSection() {
  const next = BOARD_SECTIONS.find(section => !renderedSections.has(section.id))
  if (!next) return
  renderSection(next.id)
  if (renderedSections.size < BOARD_SECTIONS.length) {
    sectionFrame = requestAnimationFrame(loadNextSection)
  } else {
    void nextTick(() => {
      if (showOverview.value && !previewId.value) viewportRef.value?.fitOverview()
    })
  }
}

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
  return specimen.section === "business" || specimen.section === "typography" || specimen.symbolName === "Field"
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
type View = ReturnType<InstanceType<typeof BoardViewport>["snapshot"]>
const views = new Map<string, { view: View; overview: boolean; selected: string | null }>()
let beforeSearch: View | undefined

function rememberView() {
  const view = beforeSearch ?? viewportRef.value?.snapshot()
  if (view) views.set(currentId.value, { view, overview: showOverview.value, selected: selectedId.value })
}

function switchPage(id: string, reset = false) {
  if (id !== currentId.value) rememberView()
  if (narrow.value) sidebarOpen.value = false
  trySpecimenId.value = null
  coverageOpen.value = false
  searchQuery.value = ""
  previewResult()
  if (id === currentId.value && !reset) return overview()
  currentId.value = id
  const saved = reset ? undefined : views.get(id)
  selectedId.value = saved?.selected ?? null
  showOverview.value = saved?.overview ?? true
  for (const entry of visibleSections.value) renderSection(entry.section.id)
  void nextTick(() => {
    if (saved && !saved.overview) viewportRef.value?.restore(saved.view)
    else viewportRef.value?.fitOverview()
  })
}

function editPage(id?: string) {
  previewResult()
  searchQuery.value = ""
  editing.value = custom.value.find(page => page.id === id) ?? {
    id: "page-" + randomUuid(), title: "", ids: selectedId.value ? [selectedId.value] : [],
  }
}
function savePage(page: CustomPage) {
  save(page)
  editing.value = undefined
  switchPage(page.id, true)
}
function deletePage() {
  const id = editing.value!.id
  if (currentId.value === id) switchPage("general")
  remove(id)
  views.delete(id)
  editing.value = undefined
}
function toggleSidebar() {
  sidebarOpen.value = !sidebarOpen.value
  if (!narrow.value) void nextTick(handleResize)
}

const previewId = ref<string>()
function previewResult(item?: ControlSpecimen) {
  previewId.value = item?.id
  previewPage.value = item && !current.value.ids.has(item.id) ? pageFor(item) : undefined
  if (!item) {
    if (beforeSearch) {
      viewportRef.value?.restore(beforeSearch)
      beforeSearch = undefined
    }
    return
  }
  beforeSearch ??= viewportRef.value?.snapshot()
  renderSection(item.section)
  void nextTick(() => {
    if (previewId.value !== item.id) return
    const bottom = board.value?.querySelector("[data-board-search-results]")?.getBoundingClientRect().bottom
    viewportRef.value?.focusElement('[data-specimen-frame="' + item.id + '"]', 1, bottom)
  })
}

function locateSpecimen(specimen: ControlSpecimen) {
  if (!current.value.ids.has(specimen.id)) {
    rememberView()
    currentId.value = pageFor(specimen)
  }
  if (narrow.value) sidebarOpen.value = false
  renderSection(specimen.section)
  previewResult()
  showOverview.value = false
  if (specimen.id !== trySpecimenId.value) trySpecimenId.value = null
  selectedId.value = specimen.id
  coverageOpen.value = false
  searchQuery.value = ""
  void nextTick(() => {
    viewportRef.value?.focusElement(`[data-specimen-frame="${specimen.id}"]`, Math.max(viewportRef.value.snapshot().scale, 1))
  })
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
  if (!visibleSections.value.some(entry => entry.section.id === sectionId)) {
    switchPage(homeFor(sectionId))
  }
  if (narrow.value) sidebarOpen.value = false
  renderSection(sectionId)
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
    void nextTick(() => board.value?.querySelector<HTMLElement>("[data-board-try]")?.focus({ preventScroll: true }))
  }
})

const back = router.options.history.state.back

function closeBoard() {
  if (typeof back === "string" && router.resolve(back).name !== "control-board") {
    router.back()
  } else {
    void router.replace({ name: "home" })
  }
}

onBeforeRouteLeave((to) => {
  if (to.name === "home" && back === to.fullPath) armHomeScrollRestore()
})

function handleKeydown(event: KeyboardEvent) {
  if (editing.value) return
  if (event.key === "Escape" && narrow.value && sidebarOpen.value) {
    event.preventDefault()
    sidebarOpen.value = false
    return
  }
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.stopPropagation()
    event.preventDefault()
    board.value?.querySelector<HTMLInputElement>("[data-board-search]")?.select()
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

function handleResize() {
  if (showOverview.value) viewportRef.value?.fitOverview()
  else if (selectedId.value) viewportRef.value?.focusElement('[data-specimen-frame="' + selectedId.value + '"]')
}

onMounted(() => {
  previousTitle = document.title
  document.title = "控件画板 · Curated"
  board.value?.querySelector<HTMLElement>("[data-board-search]")?.focus({ preventScroll: true })
  viewportRef.value?.fitOverview()
  sectionFrame = requestAnimationFrame(loadNextSection)
  window.addEventListener("keydown", handleKeydown, true)
  window.addEventListener("resize", handleResize)
})
onBeforeUnmount(() => {
  if (sectionFrame !== undefined) cancelAnimationFrame(sectionFrame)
  document.title = previousTitle
  window.removeEventListener("keydown", handleKeydown, true)
  window.removeEventListener("resize", handleResize)
})
</script>

<template>
  <main
    ref="board"
    data-control-board-page
    lang="zh-CN"
    aria-label="Curated UI 控件画板"
    class="flex size-full flex-col overflow-hidden overscroll-none bg-background text-foreground"
  >
    <header class="relative z-30 flex flex-wrap items-center gap-3 border-b border-border bg-surface px-4 py-3 max-sm:gap-1 max-sm:px-2">
      <div class="flex items-center gap-2 shrink-0">
        <Button size="icon-sm" variant="ghost" aria-label="切换页面列表" aria-controls="board-pages" :aria-expanded="sidebarOpen" @click="toggleSidebar">
          <PanelLeft class="size-4" />
        </Button>
        <h1 class="font-semibold text-sm max-sm:sr-only">控件画板</h1>
        <span v-if="!sidebarOpen" class="max-w-28 truncate text-xs text-muted-foreground max-sm:hidden">{{ current.title }}</span>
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
          <span ref="zoomLabel" />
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

    <BoardCoverageSummary
      v-if="coverageOpen"
      :rows="coverageRows"
      :manifest="coverageManifest"
      :failed="failedIdSet"
      @locate="locateSpecimen"
      @jump-section="jumpToSection"
    />

    <div class="relative flex min-h-0 flex-1 overflow-hidden max-md:flex-col">
      <button v-if="narrow && sidebarOpen" class="absolute inset-0 z-10 bg-foreground/10" aria-label="收起页面列表" @click="toggleSidebar" />
      <aside v-show="sidebarOpen" id="board-pages" aria-label="画板目录"
        class="z-20 flex h-full w-56 shrink-0 flex-col overflow-y-auto overscroll-contain border-r border-border bg-surface text-xs"
        :class="{ 'absolute inset-y-0 left-0 shadow-float': narrow }">
        <div class="flex items-center justify-between px-4 pt-3 pb-1">
          <h2 class="font-semibold">页面</h2>
          <Button size="icon-sm" variant="ghost" aria-label="新建页面" title="新建页面" @click="editPage()"><Plus /></Button>
        </div>
        <nav aria-label="页面列表" class="min-h-28 flex-1 space-y-0.5 overflow-y-auto px-2 pb-3">
          <div v-for="page in pages" :key="page.id" class="flex items-center rounded-lg hover:bg-accent"
            :class="{ 'bg-primary/10 text-primary': page.id === currentId }">
            <button :data-board-page="page.id" :data-board-module="page.module || undefined" :aria-current="page.id === currentId ? 'page' : undefined" :title="page.title"
              class="flex min-w-0 flex-1 items-center gap-2.5 rounded-lg px-2.5 py-2 text-left font-medium focus-visible:ring-2 focus-visible:ring-ring"
              @click="switchPage(page.id)">
              <Files v-if="page.id === 'all' || page.id === 'general'" class="size-3.5 shrink-0" /><File v-else class="size-3.5 shrink-0" />
              <span class="flex-1 truncate">{{ page.title }}</span>
              <span class="font-mono text-[11px] text-muted-foreground">{{ page.ids.size }}</span>
            </button>
            <Button v-if="page.custom" size="icon-sm" variant="ghost" :aria-label="'编辑页面 ' + page.title" title="编辑页面" @click="editPage(page.id)"><Pencil class="size-3.5" /></Button>
          </div>
        </nav>
        <p v-if="storageError" role="alert" class="px-4 pb-3 text-destructive">无法读写本机页面，改动仅在本次打开期间保留。</p>
        <nav aria-label="分区导航" class="shrink-0 border-t border-border p-2">
          <h2 class="px-2 py-2 font-semibold">{{ previewPage ? '搜索预览' : '当前页分区' }}</h2>
          <button v-for="entry in visibleSections" :key="entry.section.id"
            class="flex w-full items-center gap-2 rounded-lg px-2 py-2.5 text-left hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
            @click="jumpToSection(entry.section.id)">
            <span class="font-mono text-muted-foreground">0{{ BOARD_SECTIONS.findIndex(section => section.id === entry.section.id) + 1 }}</span>
            <span class="flex-1">{{ entry.section.title }}</span>
            <span class="font-mono text-[11px] text-muted-foreground">{{ entry.count }}</span>
          </button>
        </nav>
      </aside>
      <div v-if="!visiblePage.ids.size" class="absolute inset-0 z-10 flex flex-col items-center justify-center gap-3 text-sm text-muted-foreground" :class="{ 'md:pl-56': sidebarOpen && !narrow }">
        此页还没有控件
        <Button size="sm" @click="editPage(currentId)"><Plus />添加控件</Button>
      </div>
      <BoardViewport
        @manual-view="showOverview = false"
        ref="viewportRef"
        @zoom="updateZoom"
      >
        <div class="board-layout" :class="visiblePage.custom ? 'layout-custom' : visiblePage.module ? 'layout-module' : 'layout-' + visiblePage.id">
          <section
            v-for="(entry, index) in pageSections"
            v-show="entry.count > 0"
            :key="entry.section.id"
            :data-board-section="entry.section.id"
            :aria-busy="!renderedSections.has(entry.section.id)"
            :data-board-theme="globalPreviewTheme"
            :class="{ dark: globalPreviewTheme === 'dark', 'large-module': visiblePage.module && entry.count >= 16 }"
            :style="{ gridArea: entry.section.id, colorScheme: globalPreviewTheme }"
            class="board-section flex flex-col gap-8 bg-background p-7 text-foreground"
          >
            <button
              data-section-heading
              class="section-heading flex w-fit items-center gap-4 font-semibold hover:text-primary"
              @click="jumpToSection(entry.section.id)"
            >
              <span class="text-primary">0{{ index + 1 }}</span>
              {{ entry.section.title }}
            </button>

            <div
              v-for="group in renderedSections.has(entry.section.id) ? entry.groups : []"
              :key="group.name"
              v-show="group.count > 0"
              class="flex flex-col gap-3"
            >
              <h3 class="text-sm font-semibold tracking-wide text-foreground">
                {{ group.name }}
              </h3>
              <div class="flex flex-wrap items-start gap-3">
                <SpecimenFrame
                  v-for="specimen in group.specimens"
                  :key="specimen.id"
                  v-show="visiblePage.ids.has(specimen.id)"
                  :data-module-preview="specimen.modulePreview || undefined"
                  :specimen="specimen"
                  :selected="selectedId === specimen.id"
                  :highlighted="previewId === specimen.id"
                  :failed="Boolean(failedMessages[specimen.id])"
                  @select="locateSpecimen(specimen)"
                  @mounted-preview="loadingIds.delete(specimen.id)"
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
                      :priority="selectedId === specimen.id || previewId === specimen.id"
                      :width="widthOf(specimen)"
                      :theme="themeOf(specimen)"
                      :class="{ 'bg-background': themeOf(specimen) !== globalPreviewTheme }"
                      :locale="localeOf(specimen)"
                      :interactive="trySpecimenId === specimen.id"
                      @loading="$event ? loadingIds.add(specimen.id) : loadingIds.delete(specimen.id)"
                      @exit="trySpecimenId = null"
                    />
                    <PreviewSandbox
                      v-else
                      :theme="themeOf(specimen)"
                      :class="{ 'bg-background': themeOf(specimen) !== globalPreviewTheme }"
                      :locale="localeOf(specimen)"
                      :container-width="widthOf(specimen)"
                      :static-asset="specimen.id.startsWith('icon.') || specimen.title.startsWith('--')"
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
    <BoardPageEditor v-if="editing" :page="editing" :existing="custom.some(page => page.id === editing?.id)"
      :reserved="pages.filter(page => page.id !== editing?.id).map(page => page.title)"
      @close="editing = undefined" @save="savePage" @remove="deletePage" />
  </main>
</template>

<style scoped>
:global(html[data-window-chrome="macos"] [data-control-board-page] > header) {
  padding-left: 96px;
  -webkit-app-region: drag;
}
:global(html[data-window-chrome="macos"] [data-control-board-page] > header > *) {
  -webkit-app-region: no-drag;
}
/* Board labels are Chinese even when the surrounding application is not. */
[data-control-board-page] {
  --app-font-stack: var(--app-font-stack-zh);
  font-family: var(--app-font-stack);
}
.board-layout {
  display: grid;
  grid-template-columns: 1090px 1600px 1540px 1360px 7650px;
  grid-template-rows: min-content 1fr;
  grid-template-areas:
    "typography icons primitives overlays business"
    "surfaces   icons primitives overlays business";
  align-items: start;
  gap: 60px;
  padding: 12px;
}
.layout-general { grid-template-columns: 1090px 1600px 1540px 1360px 2540px; }
.layout-general [data-board-section="business"] { columns: 2; }
.layout-module { display: flex; gap: 32px; }
.layout-module > section { width: 1110px; }
.layout-module [data-board-section="business"].large-module { width: 3790px; columns: 3; }
.layout-module [data-board-section="business"] { width: 2540px; columns: 2; }
.layout-foundations {
  grid-template-columns: 1090px 1600px;
  grid-template-areas: "typography icons" "surfaces icons";
}
.layout-controls {
  grid-template-columns: 1540px 1360px;
  grid-template-rows: auto;
  grid-template-areas: "primitives overlays";
}
.layout-business { display: flex; width: 7650px; }
.layout-business > section { width: 100%; }
.layout-custom { display: flex; gap: 24px; }
.layout-custom > section { flex: none; width: max-content; max-width: 1180px; gap: 20px; }
.layout-custom > section > .section-heading { margin-block: 0 16px; font-size: 18px; }
.layout-custom > section > div { padding-bottom: 0; }
.layout-custom > [data-board-section="business"] { columns: auto; }
.board-section { min-width: 0; }
.board-section[aria-busy="true"] { align-self: stretch; }
[data-board-section="business"] {
  display: block;
  columns: 6;
  column-gap: 44px;
}
[data-board-section="business"] > button { column-span: all; display: flex; margin-bottom: 58px; }
[data-board-section="business"] > div { break-inside: avoid; padding-bottom: 28px; }
.section-heading {
  font-size: 22px;
  transform-origin: left center;
  line-height: 1.2;
  margin-block: 26px;
}
</style>
