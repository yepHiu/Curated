import { setDevRemoteSimulation } from "@/lib/dev-remote-simulation"
import { computed } from "vue"
import { mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import type { ComicLibraryService } from "@/services/contracts/comic-library-service"
import SettingsComicLibrarySection from "./SettingsComicLibrarySection.vue"

type MockFunction = ReturnType<typeof vi.fn>
type TestComicService = ComicLibraryService & {
  setComicLibraryEnabled: MockFunction
  setAutoComicLibraryWatch: MockFunction
  patchComicReader: MockFunction
  patchComicCache: MockFunction
  cleanupComicCache: MockFunction
  scanComics: MockFunction
}

const mockState = vi.hoisted<{
  comicService: TestComicService | null
}>(() => ({
  comicService: null,
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

vi.mock("lucide-vue-next", () => ({
  Check: { name: "Check", template: "<span />" },
  Download: { name: "Download", template: "<span />" },
  BookOpen: { name: "BookOpen", template: "<span />" },
  Database: { name: "Database", template: "<span />" },
  FolderOpen: { name: "FolderOpen", template: "<span />" },
  FolderPlus: { name: "FolderPlus", template: "<span />" },
  FolderArchive: { name: "FolderArchive", template: "<span />" },
  HardDrive: { name: "HardDrive", template: "<span />" },
  Layers: { name: "Layers", template: "<span />" },
  MoreHorizontal: { name: "MoreHorizontal", template: "<span />" },
  MoreVertical: { name: "MoreVertical", template: "<span />" },
  PanelsTopLeft: { name: "PanelsTopLeft", template: "<span />" },
  Pencil: { name: "Pencil", template: "<span />" },
  RefreshCw: { name: "RefreshCw", template: "<span />" },
  Sparkles: { name: "Sparkles", template: "<span />" },
  Trash2: { name: "Trash2", template: "<span />" },
  X: { name: "X", template: "<span />" },
}))

vi.mock("./SettingsBookAIOrganizationCard.vue", () => ({
  default: { name: "SettingsBookAIOrganizationCard", props: ["kind"], template: "<div :data-stub-book-ai='kind' />" },
}))

vi.mock("@/services/comic-library-service", () => ({
  useComicLibraryService: () => mockState.comicService,
}))

vi.mock("@/lib/pick-directory", () => ({
  pickLibraryDirectory: vi.fn(),
}))

vi.mock("@/components/ui/card", () => ({
  Card: { name: "Card", template: "<section><slot /></section>" },
  CardContent: { name: "CardContent", template: "<div><slot /></div>" },
  CardDescription: { name: "CardDescription", template: "<p><slot /></p>" },
  CardHeader: { name: "CardHeader", template: "<header><slot /></header>" },
  CardTitle: { name: "CardTitle", template: "<h3><slot /></h3>" },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    name: "Button",
    props: ["disabled", "variant", "size", "ariaLabel"],
    emits: ["click"],
    template:
      "<button v-bind='$attrs' :disabled='disabled' :aria-label='ariaLabel' @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("@/components/ui/dropdown-menu", () => ({
  DropdownMenu: { name: "DropdownMenu", template: "<div><slot /></div>" },
  DropdownMenuContent: { name: "DropdownMenuContent", template: "<div><slot /></div>" },
  DropdownMenuGroup: { name: "DropdownMenuGroup", template: "<div><slot /></div>" },
  DropdownMenuTrigger: { name: "DropdownMenuTrigger", template: "<div><slot /></div>" },
  DropdownMenuItem: {
    name: "DropdownMenuItem",
    props: ["disabled", "variant"],
    emits: ["click"],
    template:
      "<button v-bind='$attrs' :disabled='disabled' :data-variant='variant' @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("@/components/ui/dialog", () => ({
  Dialog: {
    name: "Dialog",
    props: ["open"],
    emits: ["update:open"],
    template: "<div><slot /></div>",
  },
  DialogClose: { name: "DialogClose", template: "<div><slot /></div>" },
  DialogContent: { name: "DialogContent", template: "<div><slot /></div>" },
  DialogDescription: { name: "DialogDescription", template: "<p><slot /></p>" },
  DialogFooter: { name: "DialogFooter", template: "<footer><slot /></footer>" },
  DialogHeader: { name: "DialogHeader", template: "<header><slot /></header>" },
  DialogTitle: { name: "DialogTitle", template: "<h3><slot /></h3>" },
  DialogTrigger: { name: "DialogTrigger", template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/input", () => ({
  Input: {
    name: "Input",
    props: ["modelValue"],
    emits: ["update:modelValue"],
    template: "<input :value='modelValue' @input=\"$emit('update:modelValue', $event.target.value)\" />",
  },
}))

vi.mock("@/components/ui/select", () => ({
  Select: {
    name: "Select",
    props: ["modelValue"],
    emits: ["update:modelValue"],
    template:
      "<div class='select-stub' :data-model-value='String(modelValue)'><slot /></div>",
  },
  SelectContent: { name: "SelectContent", template: "<div><slot /></div>" },
  SelectItem: { name: "SelectItem", props: ["value"], template: "<div><slot /></div>" },
  SelectTrigger: { name: "SelectTrigger", template: "<div><slot /></div>" },
  SelectValue: {
    name: "SelectValue",
    props: ["placeholder"],
    template: "<span><slot>{{ placeholder }}</slot></span>",
  },
}))

vi.mock("@/components/ui/switch", () => ({
  Switch: {
    name: "Switch",
    props: ["modelValue", "disabled"],
    emits: ["update:modelValue"],
    template:
      "<button class='switch-stub' :disabled='disabled' @click=\"$emit('update:modelValue', !modelValue)\"><slot /></button>",
  },
}))

function createComicServiceMock(
  overrides: Partial<TestComicService> = {},
): TestComicService {
  const service = {
    comics: computed(() => []),
    comicsLoaded: computed(() => true),
    loadError: computed(() => null),
    comicLibraryEnabled: computed(() => false),
    autoComicLibraryWatch: computed(() => true),
    comicLibraryPaths: computed(() => []),
    comicLibraryPathStorageStatuses: computed(() => []),
    defaultComicImportLibraryPathId: computed(() => ""),
    comicReader: computed(() => ({
      mode: "page" as const,
      fit: "contain" as const,
      direction: "rtl" as const,
    })),
    comicCache: computed(() => ({
      maxBytes: 2 * 1024 * 1024 * 1024,
    })),
    refreshSettings: vi.fn().mockResolvedValue(undefined),
    checkComicLibraryPathStorageStatus: vi.fn().mockResolvedValue(undefined),
    setComicLibraryEnabled: vi.fn().mockResolvedValue(undefined),
    setAutoComicLibraryWatch: vi.fn().mockResolvedValue(undefined),
    addComicLibraryPath: vi.fn().mockResolvedValue(null),
    updateComicLibraryPathTitle: vi.fn().mockResolvedValue(undefined),
    removeComicLibraryPath: vi.fn().mockResolvedValue(undefined),
    setDefaultComicImportLibraryPathId: vi.fn().mockResolvedValue(undefined),
    patchComicReader: vi.fn().mockResolvedValue(undefined),
    patchComicCache: vi.fn().mockResolvedValue(undefined),
    reloadComicsFromApi: vi.fn().mockResolvedValue(undefined),
    getComicById: vi.fn(),
    loadComicDetail: vi.fn().mockResolvedValue(undefined),
    patchComic: vi.fn().mockResolvedValue(undefined),
    deleteComic: vi.fn().mockResolvedValue(undefined),
    revealComicSource: vi.fn().mockResolvedValue(undefined),
    scanComics: vi.fn().mockResolvedValue(null),
    getComicProgress: vi.fn(),
    saveComicProgress: vi.fn(),
    resetComicProgress: vi.fn(),
    getComicPreferences: vi.fn(),
    saveComicPreferences: vi.fn(),
    getComicComment: vi.fn(),
    putComicComment: vi.fn(),
    getComicCacheStatus: vi.fn().mockResolvedValue({
      maxBytes: 2 * 1024 * 1024 * 1024,
      usedBytes: 0,
      entryCount: 0,
    }),
    cleanupComicCache: vi.fn().mockResolvedValue({
      maxBytes: 2 * 1024 * 1024 * 1024,
      usedBytes: 0,
      entryCount: 0,
    }),
    ...overrides,
  } as TestComicService
  return service
}

describe("SettingsComicLibrarySection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockState.comicService = createComicServiceMock()
  })

  it("keeps remote client controls without server administration", async () => {
    setDevRemoteSimulation(true)
    try {
      mockState.comicService = createComicServiceMock({ comicLibraryEnabled: computed(() => true) })
      const wrapper = mount(SettingsComicLibrarySection)
      expect(wrapper.find("[data-comic-beta-switch]").exists()).toBe(false)
      expect(wrapper.find("[data-comic-auto-watch-card]").exists()).toBe(false)
      expect(wrapper.find("[data-comic-auto-watch]").exists()).toBe(false)
      expect(wrapper.findComponent({ name: "SettingsComicCacheSection" }).exists()).toBe(false)
      wrapper.unmount()
    } finally { setDevRemoteSimulation(false) }
  })

  it("renders disabled state with an enable action", () => {
    const wrapper = mount(SettingsComicLibrarySection)

    expect(wrapper.text()).toContain("settings.comicLibraryEnable")
    expect(wrapper.text()).not.toContain("Beta")
    expect(wrapper.text()).not.toContain("settings.comicLibraryDisabledDesc")
    expect(wrapper.findAllComponents({ name: "SettingsHint" }).some(hint => hint.props("text") === "settings.comicLibraryDisabledDesc")).toBe(true)
    expect(wrapper.find("[data-comic-beta-switch]").exists()).toBe(true)
  })

  it("enables comic beta before paths are configured", async () => {
    const wrapper = mount(SettingsComicLibrarySection)

    await wrapper.get("[data-comic-beta-switch]").trigger("click")

    expect(wrapper.text()).not.toContain("settings.comicLibraryPathRequired")
    expect(mockState.comicService?.setComicLibraryEnabled).toHaveBeenCalledWith(true)
  })

  it("renders path, reader, and cache sections when enabled", () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      autoComicLibraryWatch: computed(() => true),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
      defaultComicImportLibraryPathId: computed(() => "comic-path-1"),
    })

    const wrapper = mount(SettingsComicLibrarySection)

    expect(wrapper.find("[data-comic-paths]").exists()).toBe(true)
    expect(wrapper.find("[data-comic-storage-settings]").find("[data-comic-auto-watch]").exists()).toBe(false)
    expect(wrapper.find("[data-comic-auto-watch-card]").exists()).toBe(true)
    expect(wrapper.find("[data-comic-auto-watch]").exists()).toBe(true)
    expect(wrapper.find("[data-comic-reader]").exists()).toBe(true)
    expect(wrapper.find("[data-comic-cache]").exists()).toBe(true)
    expect(wrapper.text()).toContain("settings.defaultImportPathLabel")
  })

  it("toggles automatic comic library watching independently", async () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      autoComicLibraryWatch: computed(() => false),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
    })
    const wrapper = mount(SettingsComicLibrarySection)

    await wrapper.get("[data-comic-auto-watch-switch]").trigger("click")

    expect(mockState.comicService?.setAutoComicLibraryWatch).toHaveBeenCalledWith(true)
    expect(mockState.comicService?.setComicLibraryEnabled).not.toHaveBeenCalled()
  })

  it("disables comic library without deleting comic data or cache", async () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
    })
    const wrapper = mount(SettingsComicLibrarySection)

    await wrapper.get("[data-comic-beta-switch]").trigger("click")

    expect(mockState.comicService?.setComicLibraryEnabled).toHaveBeenCalledWith(false)
    expect(mockState.comicService?.cleanupComicCache).not.toHaveBeenCalled()
  })

  it("offers expected comic cache size presets", () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
    })

    const wrapper = mount(SettingsComicLibrarySection)

    expect(wrapper.text()).toContain("settings.comicCachePreset1gb")
    expect(wrapper.text()).toContain("settings.comicCachePreset2gb")
    expect(wrapper.text()).toContain("settings.comicCachePreset5gb")
    expect(wrapper.text()).toContain("settings.comicCachePreset10gb")
    expect(wrapper.text()).toContain("settings.comicCachePreset20gb")
    expect(wrapper.text()).toContain("settings.comicCachePresetUnlimited")
  })

  it("starts a manual comic scan for the selected comic storage path", async () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
    })
    const wrapper = mount(SettingsComicLibrarySection)

    expect(wrapper.get("[data-comic-storage-settings]").text()).toContain("settings.storageCardTitle")
    await wrapper.get("[data-scan-comic-path='comic-path-1']").trigger("click")

    expect(mockState.comicService?.scanComics).toHaveBeenCalledWith(["D:/Comics"])
  })

  it("edits a comic path title inline and confirms removal before deleting", async () => {
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      comicLibraryPaths: computed(() => [
        {
          id: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
        },
      ]),
    })
    const wrapper = mount(SettingsComicLibrarySection)

    await wrapper.get("[data-edit-comic-path='comic-path-1']").trigger("click")
    await wrapper.get("#edit-title-comic-comic-path-1").setValue("Manga")
    await wrapper.get("[data-save-library-path-title='comic-path-1']").trigger("click")

    expect(mockState.comicService?.updateComicLibraryPathTitle).toHaveBeenCalledWith("comic-path-1", "Manga")

    await wrapper.get("[data-remove-comic-path='comic-path-1']").trigger("click")
    expect(mockState.comicService?.removeComicLibraryPath).not.toHaveBeenCalled()
    await wrapper.get("[data-remove-path-confirm]").trigger("click")

    expect(mockState.comicService?.removeComicLibraryPath).toHaveBeenCalledWith("comic-path-1")
    expect(mockState.comicService?.refreshSettings).toHaveBeenCalled()
  })

  it("displays comic storage statuses and triggers manual recheck", async () => {
    const checkMock = vi.fn().mockResolvedValue(undefined)
    mockState.comicService = createComicServiceMock({
      comicLibraryEnabled: computed(() => true),
      comicLibraryPaths: computed(() => [
        { id: "comic-path-1", path: "D:/Comics", title: "Comics" },
      ]),
      comicLibraryPathStorageStatuses: computed(() => [
        {
          libraryPathId: "comic-path-1",
          path: "D:/Comics",
          title: "Comics",
          status: "offline",
          message: "offline",
          checkedAt: "2026-12-25T00:00:00Z",
          canRescan: false,
          canImport: false,
        },
      ]),
      checkComicLibraryPathStorageStatus: checkMock,
    })
    const wrapper = mount(SettingsComicLibrarySection)

    expect(wrapper.get("[data-library-path='comic-path-1']").text()).toContain("settings.storageStatusOffline")
    expect(wrapper.get("[data-scan-comic-path='comic-path-1']").attributes("disabled")).toBeDefined()
    await wrapper.get("[data-check-storage-status]").trigger("click")
    expect(checkMock).toHaveBeenCalledWith(undefined)
  })
})
