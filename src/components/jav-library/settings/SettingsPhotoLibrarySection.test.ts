import { setDevRemoteSimulation } from "@/lib/dev-remote-simulation"
import { computed } from "vue"
import { mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import type { PhotoLibraryService } from "@/services/contracts/photo-library-service"
import SettingsPhotoLibrarySection from "./SettingsPhotoLibrarySection.vue"

type MockFunction = ReturnType<typeof vi.fn>
type TestPhotoService = PhotoLibraryService & {
  setPhotoLibraryEnabled: MockFunction
  setAutoPhotoLibraryWatch: MockFunction
  addPhotoLibraryPath: MockFunction
  updatePhotoLibraryPathTitle: MockFunction
  removePhotoLibraryPath: MockFunction
  setDefaultPhotoImportLibraryPathId: MockFunction
  patchPhotoViewer: MockFunction
  patchPhotoCache: MockFunction
  scanPhotos: MockFunction
}

const mockState = vi.hoisted<{
  photoService: TestPhotoService | null
}>(() => ({
  photoService: null,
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
  FolderArchive: { name: "FolderArchive", template: "<span />" },
  FolderOpen: { name: "FolderOpen", template: "<span />" },
  FolderPlus: { name: "FolderPlus", template: "<span />" },
  Images: { name: "Images", template: "<span />" },
  Layers: { name: "Layers", template: "<span />" },
  Database: { name: "Database", template: "<span />" },
  HardDrive: { name: "HardDrive", template: "<span />" },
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

vi.mock("@/services/library-service", () => ({ useLibraryService: () => ({ linkPhotoModels: vi.fn() }) }))

vi.mock("@/services/photo-library-service", () => ({
  usePhotoLibraryService: () => mockState.photoService,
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
  SelectItem: { name: "SelectItem", props: ["value"], template: "<button><slot /></button>" },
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

function createPhotoServiceMock(
  overrides: Partial<TestPhotoService> = {},
): TestPhotoService {
  return {
    photoLibraryEnabled: computed(() => false),
    autoPhotoLibraryWatch: computed(() => true),
    photoLibraryPaths: computed(() => []),
    photoLibraryPathStorageStatuses: computed(() => []),
    defaultPhotoImportLibraryPathId: computed(() => ""),
    photoViewer: computed(() => ({
      mode: "page" as const,
      fit: "contain" as const,
      direction: "ltr" as const,
    })),
    photoCache: computed(() => ({
      maxBytes: 5 * 1024 * 1024 * 1024,
    })),
    refreshSettings: vi.fn().mockResolvedValue(undefined),
    checkPhotoLibraryPathStorageStatus: vi.fn().mockResolvedValue(undefined),
    setPhotoLibraryEnabled: vi.fn().mockResolvedValue(undefined),
    setAutoPhotoLibraryWatch: vi.fn().mockResolvedValue(undefined),
    addPhotoLibraryPath: vi.fn().mockResolvedValue(null),
    updatePhotoLibraryPathTitle: vi.fn().mockResolvedValue(undefined),
    removePhotoLibraryPath: vi.fn().mockResolvedValue(undefined),
    setDefaultPhotoImportLibraryPathId: vi.fn().mockResolvedValue(undefined),
    patchPhotoViewer: vi.fn().mockResolvedValue(undefined),
    patchPhotoCache: vi.fn().mockResolvedValue(undefined),
    loadPhotoDetail: vi.fn().mockResolvedValue(undefined),
    getPhotoComment: vi.fn(),
    putPhotoComment: vi.fn(),
    patchPhoto: vi.fn().mockResolvedValue(undefined),
    scanPhotos: vi.fn().mockResolvedValue(null),
    ...overrides,
  } as TestPhotoService
}

describe("SettingsPhotoLibrarySection", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockState.photoService = createPhotoServiceMock()
  })

  it("keeps remote client controls without server administration", async () => {
    setDevRemoteSimulation(true)
    try {
      mockState.photoService = createPhotoServiceMock({ photoLibraryEnabled: computed(() => true) })
      const wrapper = mount(SettingsPhotoLibrarySection)
      expect(wrapper.find("[data-photo-auto-stitch]").exists()).toBe(true)
      expect(wrapper.find("[data-photo-beta-switch]").exists()).toBe(false)
      expect(wrapper.find("[data-photo-auto-watch-card]").exists()).toBe(false)
      expect(wrapper.find("[data-photo-auto-watch]").exists()).toBe(false)
      expect(wrapper.findComponent({ name: "SettingsPhotoCacheSection" }).exists()).toBe(false)
      wrapper.unmount()
    } finally { setDevRemoteSimulation(false) }
  })

  it("hides paths and viewer configuration until beta is enabled", () => {
    const wrapper = mount(SettingsPhotoLibrarySection)

    expect(wrapper.text()).toContain("settings.photoLibraryEnable")
    expect(wrapper.text()).not.toContain("Beta")
    expect(wrapper.text()).not.toContain("settings.photoLibraryDisabledDesc")
    expect(wrapper.findAllComponents({ name: "SettingsHint" }).some(hint => hint.props("text") === "settings.photoLibraryDisabledDesc")).toBe(true)
    expect(wrapper.text()).not.toContain("settings.photoLibraryPathsEmpty")
    expect(wrapper.find("[data-photo-viewer]").exists()).toBe(false)
    expect(wrapper.find("[data-photo-auto-stitch]").exists()).toBe(false)
    expect(wrapper.find("[data-photo-beta-switch]").exists()).toBe(true)
  })

  it("enables photo beta before paths are configured", async () => {
    const wrapper = mount(SettingsPhotoLibrarySection)

    await wrapper.get("[data-photo-beta-switch]").trigger("click")

    expect(wrapper.text()).not.toContain("settings.photoLibraryPathRequired")
    expect(mockState.photoService?.setPhotoLibraryEnabled).toHaveBeenCalledWith(true)
  })

  it("enables the photo library through photo settings when a path exists", async () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryPaths: computed(() => [
        {
          id: "photo-path-1",
          path: "D:/Photos",
          title: "Photos",
        },
      ]),
    })
    const wrapper = mount(SettingsPhotoLibrarySection)

    await wrapper.get("[data-photo-beta-switch]").trigger("click")

    expect(mockState.photoService?.setPhotoLibraryEnabled).toHaveBeenCalledWith(true)
  })

  it("renders photo path controls, edits title inline, and confirms before removing a path", async () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
      photoLibraryPaths: computed(() => [
        {
          id: "photo-path-1",
          path: "D:/Photos",
          title: "Photos",
        },
      ]),
      defaultPhotoImportLibraryPathId: computed(() => "photo-path-1"),
    })
    const wrapper = mount(SettingsPhotoLibrarySection)

    expect(wrapper.get("[data-photo-storage-settings]").text()).toContain("settings.storageCardTitle")
    expect(wrapper.text()).toContain("settings.defaultImportPathLabel")

    await wrapper.get("[data-edit-photo-path='photo-path-1']").trigger("click")
    await wrapper.get("#edit-title-photo-photo-path-1").setValue("Albums")
    await wrapper.get("[data-save-library-path-title='photo-path-1']").trigger("click")
    expect(mockState.photoService?.updatePhotoLibraryPathTitle).toHaveBeenCalledWith("photo-path-1", "Albums")

    await wrapper.get("[data-remove-photo-path='photo-path-1']").trigger("click")
    expect(mockState.photoService?.removePhotoLibraryPath).not.toHaveBeenCalled()
    await wrapper.get("[data-remove-path-confirm]").trigger("click")

    expect(mockState.photoService?.removePhotoLibraryPath).toHaveBeenCalledWith("photo-path-1")
    expect(mockState.photoService?.refreshSettings).toHaveBeenCalled()
  })

  it("scans a configured photo path from the path actions menu", async () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
      photoLibraryPaths: computed(() => [
        {
          id: "photo-path-1",
          path: "D:/Photos",
          title: "Photos",
        },
      ]),
      defaultPhotoImportLibraryPathId: computed(() => "photo-path-1"),
    })
    const wrapper = mount(SettingsPhotoLibrarySection)

    await wrapper.get("[data-scan-photo-path='photo-path-1']").trigger("click")

    expect(mockState.photoService?.scanPhotos).toHaveBeenCalledWith(["D:/Photos"])
  })

  it("toggles automatic photo library watching independently", async () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
      autoPhotoLibraryWatch: computed(() => false),
    })
    const wrapper = mount(SettingsPhotoLibrarySection)

    await wrapper.get("[data-photo-auto-watch-switch]").trigger("click")

    expect(mockState.photoService?.setAutoPhotoLibraryWatch).toHaveBeenCalledWith(true)
    expect(mockState.photoService?.setPhotoLibraryEnabled).not.toHaveBeenCalled()
  })

  it("shows viewer defaults when the photo library is enabled", () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
    })

    const wrapper = mount(SettingsPhotoLibrarySection)

    expect(wrapper.find("[data-photo-storage-settings]").find("[data-photo-auto-watch]").exists()).toBe(false)
    expect(wrapper.find("[data-photo-auto-watch-card]").exists()).toBe(true)
    expect(wrapper.find("[data-photo-viewer]").exists()).toBe(true)
    expect(wrapper.find("[data-photo-viewer-settings-list]").exists()).toBe(true)
    expect(wrapper.text()).toContain("settings.photoViewerMode")
    expect(wrapper.text()).toContain("settings.photoViewerFit")
    expect(wrapper.text()).toContain("settings.photoViewerDirection")
  })

  it("offers unified photo cache size presets", () => {
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
    })

    const wrapper = mount(SettingsPhotoLibrarySection)

    expect(wrapper.text()).toContain("settings.photoCachePreset1gb")
    expect(wrapper.text()).toContain("settings.photoCachePreset2gb")
    expect(wrapper.text()).toContain("settings.photoCachePreset5gb")
    expect(wrapper.text()).toContain("settings.photoCachePreset10gb")
    expect(wrapper.text()).toContain("settings.photoCachePreset20gb")
    expect(wrapper.text()).toContain("settings.photoCachePresetUnlimited")
  })

  it("displays photo storage statuses and triggers manual recheck", async () => {
    const checkMock = vi.fn().mockResolvedValue(undefined)
    mockState.photoService = createPhotoServiceMock({
      photoLibraryEnabled: computed(() => true),
      photoLibraryPaths: computed(() => [
        { id: "photo-path-1", path: "D:/Photos", title: "Photos" },
      ]),
      photoLibraryPathStorageStatuses: computed(() => [
        {
          libraryPathId: "photo-path-1",
          path: "D:/Photos",
          title: "Photos",
          status: "online",
          message: "online",
          checkedAt: "2026-12-25T00:00:00Z",
          canRescan: true,
          canImport: true,
        },
      ]),
      checkPhotoLibraryPathStorageStatus: checkMock,
    })
    const wrapper = mount(SettingsPhotoLibrarySection)

    expect(wrapper.get("[data-library-path='photo-path-1']").text()).toContain("settings.storageStatusOnline")
    await wrapper.get("[data-check-storage-status]").trigger("click")
    expect(checkMock).toHaveBeenCalledWith(undefined)
  })
})
