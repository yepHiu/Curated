import { computed } from "vue"
import { mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import SettingsLibraryPathsSection from "./SettingsLibraryPathsSection.vue"

/** 目录卡片测试隔离后台任务服务，交互由迁移窗口测试覆盖。 */
vi.mock("./MovieTransferDialog.vue", () => ({ default: { template: "<span />" } }))

const access = vi.hoisted(() => ({ allowed: true }))
vi.mock("@/composables/use-library-path-access", () => ({
  useLibraryPathAccess: () => ({ canManagePaths: computed(() => access.allowed) }),
}))
beforeEach(() => { access.allowed = true })

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("lucide-vue-next", () => ({
  Database: { name: "Database", template: "<span />" },
  Download: { name: "Download", template: "<span />" },
  RefreshCw: { name: "RefreshCw", template: "<span />" },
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
    props: ["disabled"],
    emits: ["click"],
    template: "<button :disabled='disabled' @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("./SettingsLibraryPathRemoveDialog.vue", () => ({
  default: {
    name: "SettingsLibraryPathRemoveDialog",
    props: ["open", "pending", "busy", "contentClass"],
    emits: ["update:open", "confirm"],
    template:
      "<div data-remove-dialog><button data-remove-open @click=\"$emit('update:open', false)\">close</button><button data-remove-confirm @click=\"$emit('confirm')\">confirm</button></div>",
  },
}))

vi.mock("./SettingsLibraryPathList.vue", () => ({
  default: {
    name: "SettingsLibraryPathList",
    props: [
      "readOnly",
      "paths",
      "storageStatuses",
      "storageBindingBusy",
      "defaultImportLibraryPathId",
      "defaultImportPathSaving",
      "editingLibraryPathId",
      "editLibraryTitleDraft",
      "editTitleBusy",
      "editTitleError",
      "revealPathBusy",
      "scanPathBusy",
    ],
    emits: [
      "update:editLibraryTitleDraft",
      "saveTitle",
      "changeDefaultImportLibraryPath",
      "cancelEdit",
      "reveal",
      "edit",
      "rescan",
      "rebindStorage",
      "remove",
    ],
    template:
      "<div data-list><template v-if='readOnly'><span v-for='path in paths' :key='path.id'>{{ path.path }}</span></template><template v-else><button data-draft @click=\"$emit('update:editLibraryTitleDraft', 'Renamed')\">draft</button><button data-save @click=\"$emit('saveTitle', paths[0].id)\">save</button><button data-cancel @click=\"$emit('cancelEdit')\">cancel</button><button data-reveal @click=\"$emit('reveal', paths[0])\">reveal</button><button data-edit @click=\"$emit('edit', paths[0])\">edit</button><button data-rescan @click=\"$emit('rescan', paths[0])\">rescan</button><button data-rebind @click=\"$emit('rebindStorage', paths[0])\">rebind</button><button data-remove @click=\"$emit('remove', paths[0])\">remove</button></template></div>",
  },
}))

vi.mock("./SettingsLibraryPathAddDialog.vue", () => ({
  default: {
    name: "SettingsLibraryPathAddDialog",
    props: [
      "open",
      "newPath",
      "newPathTitle",
      "pickDirectoryBusy",
      "directoryHintDisplay",
      "pathAddError",
      "addBusy",
      "canSaveNewPath",
      "contentClass",
    ],
    emits: [
      "update:open",
      "update:newPath",
      "update:newPathTitle",
      "clearError",
      "browse",
      "submit",
    ],
    template:
      "<div data-add-dialog><button data-add-open @click=\"$emit('update:open', true)\">open</button><button data-new-path @click=\"$emit('update:newPath', 'E:/Movies')\">path</button><button data-new-title @click=\"$emit('update:newPathTitle', 'Movies')\">title</button><button data-clear-error @click=\"$emit('clearError')\">clear</button><button data-browse @click=\"$emit('browse')\">browse</button><button data-submit @click=\"$emit('submit')\">submit</button></div>",
  },
}))

const libraryPath = {
  id: "library-a",
  title: "Primary archive",
  path: "D:/Media/JAV/Main",
}

const secondaryLibraryPath = {
  id: "library-b",
  title: "Downloads",
  path: "E:/Inbox/Movies",
}

const baseProps = {
  scanFeedbackError: "",
  paths: [libraryPath, secondaryLibraryPath],
  storageStatuses: [],
  storageStatusBusy: false,
  storageStatusError: "",
  storageBindingBusy: null,
  defaultImportLibraryPathId: "library-a",
  defaultImportPathSaving: false,
  defaultImportPathError: "",
  removePathDialogOpen: false,
  removePathPending: libraryPath,
  removePathBusy: false,
  editingLibraryPathId: null,
  editLibraryTitleDraft: "",
  editTitleBusy: false,
  editTitleError: "",
  revealPathBusy: null,
  scanPathBusy: null,
  addPathDialogOpen: false,
  newPath: "",
  newPathTitle: "",
  pickDirectoryBusy: false,
  directoryHintDisplay: "",
  pathAddError: "",
  addBusy: false,
  canSaveNewPath: false,
  dialogContentClass: "dialog-content",
  movieCsvExportBusy: false,
  movieCsvExportError: "",
}

describe("SettingsLibraryPathsSection", () => {
  it("renders storage copy and path feedback states", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: {
        ...baseProps,
        scanFeedbackError: "scan failed",
        defaultImportPathError: "default path failed",
        storageStatusError: "storage failed",
      },
    })

    expect(wrapper.text()).toContain("settings.storageCardTitle")
    expect(wrapper.text()).not.toContain("settings.storageCardDesc")
    expect(wrapper.text()).not.toContain("settings.defaultImportPathLabel")
    expect(wrapper.text()).not.toContain("settings.libraryPaths")
    expect(wrapper.find("[data-toolbar], [role=combobox]").exists()).toBe(false)
    expect(wrapper.text()).not.toContain("settings.defaultImportPathDesc")
    expect(wrapper.text()).toContain("scan failed")
    expect(wrapper.text()).toContain("default path failed")
    expect(wrapper.text()).toContain("storage failed")
  })

  it("emits default import path changes", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: baseProps,
    })

    wrapper.getComponent({ name: "SettingsLibraryPathList" }).vm.$emit("changeDefaultImportLibraryPath", "library-b")

    expect(wrapper.getComponent({ name: "SettingsLibraryPathList" }).props("defaultImportLibraryPathId")).toBe("library-a")
    expect(wrapper.emitted("changeDefaultImportLibraryPath")).toEqual([["library-b"]])
  })

  it("forwards list, remove dialog, and add dialog events", async () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: baseProps,
    })

    await wrapper.get("[data-export-movie-csv]").trigger("click")
    await wrapper.get("[data-check-storage-status]").trigger("click")
    await wrapper.get("[data-remove-open]").trigger("click")
    await wrapper.get("[data-remove-confirm]").trigger("click")
    await wrapper.get("[data-draft]").trigger("click")
    await wrapper.get("[data-save]").trigger("click")
    await wrapper.get("[data-cancel]").trigger("click")
    await wrapper.get("[data-reveal]").trigger("click")
    await wrapper.get("[data-edit]").trigger("click")
    await wrapper.get("[data-rescan]").trigger("click")
    await wrapper.get("[data-rebind]").trigger("click")
    await wrapper.get("[data-remove]").trigger("click")
    await wrapper.get("[data-add-open]").trigger("click")
    await wrapper.get("[data-new-path]").trigger("click")
    await wrapper.get("[data-new-title]").trigger("click")
    await wrapper.get("[data-clear-error]").trigger("click")
    await wrapper.get("[data-browse]").trigger("click")
    await wrapper.get("[data-submit]").trigger("click")

    expect(wrapper.emitted("exportMoviesCsv")).toHaveLength(1)
    expect(wrapper.emitted("checkStorage")).toHaveLength(1)
    expect(wrapper.emitted("update:removePathDialogOpen")).toEqual([[false]])
    expect(wrapper.emitted("confirmRemove")).toHaveLength(1)
    expect(wrapper.emitted("update:editLibraryTitleDraft")).toEqual([["Renamed"]])
    expect(wrapper.emitted("saveTitle")).toEqual([["library-a"]])
    expect(wrapper.emitted("cancelEdit")).toHaveLength(1)
    expect(wrapper.emitted("reveal")).toEqual([[libraryPath]])
    expect(wrapper.emitted("edit")).toEqual([[libraryPath]])
    expect(wrapper.emitted("rescan")).toEqual([[libraryPath]])
    expect(wrapper.emitted("rebindStorage")).toEqual([[libraryPath]])
    expect(wrapper.emitted("remove")).toEqual([[libraryPath]])
    expect(wrapper.emitted("update:addPathDialogOpen")).toEqual([[true]])
    expect(wrapper.emitted("update:newPath")).toEqual([["E:/Movies"]])
    expect(wrapper.emitted("update:newPathTitle")).toEqual([["Movies"]])
    expect(wrapper.emitted("clearError")).toHaveLength(1)
    expect(wrapper.emitted("browse")).toHaveLength(1)
    expect(wrapper.emitted("submit")).toHaveLength(1)
  })

  it("places the storage check action next to the add path action", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: baseProps,
    })

    const addActionParent = wrapper.get("[data-add-dialog]").element.parentElement
    const checkActionParent = wrapper.get("[data-check-storage-status]").element.parentElement

    expect(checkActionParent).toBe(addActionParent)
  })

  it("places the movie CSV export action next to the storage actions", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: baseProps,
    })

    const addActionParent = wrapper.get("[data-add-dialog]").element.parentElement
    const exportActionParent = wrapper.get("[data-export-movie-csv]").element.parentElement

    expect(exportActionParent).toBe(addActionParent)
  })

  it("uses the standard storage action button size for the storage check action", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: baseProps,
    })

    const checkStorageClass = wrapper.get("[data-check-storage-status]").attributes("class")

    expect(checkStorageClass).toContain("h-8")
    expect(checkStorageClass).toContain("min-w-28")
    expect(checkStorageClass).toContain("px-3")
  })

  it("disables the movie CSV export action while export is running", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: {
        ...baseProps,
        movieCsvExportBusy: true,
      },
    })

    const button = wrapper.get("[data-export-movie-csv]")

    expect(button.attributes("disabled")).toBeDefined()
    expect(button.text()).toContain("settings.movieCsvExporting")
  })

  it("renders movie CSV export errors", () => {
    const wrapper = mount(SettingsLibraryPathsSection, {
      props: {
        ...baseProps,
        movieCsvExportError: "export failed",
      },
    })

    expect(wrapper.text()).toContain("export failed")
  })
})


it("shows only server path information remotely even when edit dialogs were open", () => {
  access.allowed = false
  const wrapper = mount(SettingsLibraryPathsSection, {
    props: { ...baseProps, addPathDialogOpen: true, removePathDialogOpen: true, editingLibraryPathId: libraryPath.id },
  })
  expect(wrapper.findComponent({ name: "Card" }).exists()).toBe(true)
  expect(wrapper.getComponent({ name: "SettingsLibraryPathList" }).props("readOnly")).toBe(true)
  expect(wrapper.find("button, input, select, [role=combobox]").exists()).toBe(false)
  for (const path of baseProps.paths) expect(wrapper.text()).toContain(path.path)
  expect(wrapper.text()).toContain("settings.storageCardTitle")
  expect(wrapper.emitted()).toEqual({})
  wrapper.unmount()
})
