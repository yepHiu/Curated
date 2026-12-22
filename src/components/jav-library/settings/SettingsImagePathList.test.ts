import { computed } from "vue"
import { mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import SettingsImagePathList from "./SettingsImagePathList.vue"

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
  Check: { name: "Check", template: "<span />" },
  Download: { name: "Download", template: "<span />" },
  FolderArchive: { name: "FolderArchive", template: "<span />" },
  MoreVertical: { name: "MoreVertical", template: "<span />" },
  RefreshCw: { name: "RefreshCw", template: "<span />" },
  Trash2: { name: "Trash2", template: "<span />" },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    name: "Button",
    props: ["disabled", "ariaLabel"],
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

const comicPath = {
  id: "comic-path-a",
  title: "Main comics",
  path: "D:/Comics",
}

const secondaryComicPath = {
  id: "comic-path-b",
  title: "Inbox",
  path: "E:/Inbox/Comics",
}

const baseProps = {
  paths: [comicPath, secondaryComicPath],
  defaultImportLibraryPathId: "comic-path-a",
  defaultSaving: false,
  scanPathBusy: null,
}

describe.each(["comic", "photo"] as const)("%s storage directories", (kind) => {
  it("renders the default import path with title and disk path like video storage", () => {
    const wrapper = mount(SettingsImagePathList, {
      props: { ...baseProps, kind },
    })

    expect(wrapper.find("[role=combobox], .select-stub").exists()).toBe(false)
    expect(wrapper.findAll("[data-default-import-path]")).toHaveLength(1)
    expect(wrapper.get("[data-default-import-path]").attributes("data-library-path")).toBe("comic-path-a")
    expect(wrapper.get("[data-default-import-path]").text()).toContain("settings.defaultImportPathLabel")
    expect(wrapper.text()).toContain("E:/Inbox/Comics")
  })

  it("forwards default selection, scan, and remove events", async () => {
    const wrapper = mount(SettingsImagePathList, {
      props: { ...baseProps, kind },
    })

    await wrapper.get("[data-library-path='comic-path-b'] [data-set-default-import-path]").trigger("click")
    await wrapper.get(`[data-scan-${kind}-path='comic-path-a']`).trigger("click")
    await wrapper.get(`[data-remove-${kind}-path='comic-path-a']`).trigger("click")

    expect(wrapper.emitted("changeDefaultImportPath")).toEqual([["comic-path-b"]])
    expect(wrapper.emitted("scanPath")).toEqual([[comicPath]])
    expect(wrapper.emitted("removePath")).toEqual([["comic-path-a"]])
  })

  it("blocks redundant and concurrent default changes and updates the selected row", async () => {
    const wrapper = mount(SettingsImagePathList, { props: { ...baseProps, kind } })
    const defaultAction = "[data-library-path='comic-path-a'] [data-set-default-import-path]"
    const otherAction = "[data-library-path='comic-path-b'] [data-set-default-import-path]"
    expect(wrapper.get(defaultAction).attributes("disabled")).toBeDefined()
    await wrapper.setProps({ defaultSaving: true })
    expect(wrapper.get(otherAction).attributes("disabled")).toBeDefined()
    await wrapper.get(otherAction).trigger("click")
    expect(wrapper.emitted("changeDefaultImportPath")).toBeUndefined()
    await wrapper.setProps({ defaultSaving: false, defaultImportLibraryPathId: "comic-path-b" })
    expect(wrapper.get("[data-default-import-path]").attributes("data-library-path")).toBe("comic-path-b")
    expect(wrapper.get(defaultAction).attributes("disabled")).toBeUndefined()
    wrapper.unmount()
  })

  it("uses the more-actions menu instead of a visible remove button for comic paths", () => {
    const wrapper = mount(SettingsImagePathList, {
      props: { ...baseProps, kind },
    })

    expect(wrapper.find('button[aria-label="settings.moreActions"]').exists()).toBe(true)
    expect(wrapper.find(`[data-scan-${kind}-path='comic-path-a']`).exists()).toBe(true)
    expect(wrapper.find(`[data-remove-${kind}-path='comic-path-a']`).exists()).toBe(true)
  })
})


it("shows only server path information remotely", () => {
  access.allowed = false
  const wrapper = mount(SettingsImagePathList, {
    props: { ...baseProps, kind: "comic" },
  })
  expect(wrapper.find("[data-comic-paths]").exists()).toBe(true)
  expect(wrapper.find("button, input, select, [role=combobox]").exists()).toBe(false)
  for (const path of baseProps.paths) expect(wrapper.text()).toContain(path.path)
  expect(wrapper.findAll("[data-library-path]")).toHaveLength(baseProps.paths.length)
  expect(wrapper.emitted()).toEqual({})
  wrapper.unmount()
})


it("also makes photo directories and the default import target read-only remotely", () => {
  access.allowed = false
  const wrapper = mount(SettingsImagePathList, { props: { ...baseProps, kind: "photo" } })
  expect(wrapper.find("[data-photo-paths]").exists()).toBe(true)
  expect(wrapper.find("button, input, select, [role=combobox]").exists()).toBe(false)
  for (const path of baseProps.paths) expect(wrapper.text()).toContain(path.path)
  wrapper.unmount()
})
