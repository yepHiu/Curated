import { mount } from "@vue/test-utils"
import { ref } from "vue"
import { describe, expect, it, vi } from "vitest"
import LibraryBatchActionBar from "./LibraryBatchActionBar.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("@/components/ui/button", () => ({
  Button: { name: "Button", template: "<button><slot /></button>" },
}))

vi.mock("@/components/ui/dialog", () => ({
  Dialog: { name: "Dialog", template: "<div><slot /></div>" },
  DialogClose: { name: "DialogClose", template: "<div><slot /></div>" },
  DialogContent: { name: "DialogContent", template: "<div><slot /></div>" },
  DialogDescription: { name: "DialogDescription", template: "<div><slot /></div>" },
  DialogFooter: { name: "DialogFooter", template: "<div><slot /></div>" },
  DialogHeader: { name: "DialogHeader", template: "<div><slot /></div>" },
  DialogTitle: { name: "DialogTitle", template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/input", () => ({
  Input: {
    name: "Input",
    props: ["modelValue"],
    emits: ["update:modelValue"],
    template: "<input :value=\"modelValue\" @input=\"$emit('update:modelValue', $event.target.value)\" />",
  },
}))

vi.mock("@vueuse/core", () => ({
  useFocusWithin: () => ({
    focused: ref(true),
  }),
}))

describe("LibraryBatchActionBar layout", () => {
  it.each(["library", "fc2", "favorites", "trash"] as const)("keeps select-all and exit in the %s header only", async mode => {
    const wrapper = mount(LibraryBatchActionBar, {
      props: {
        mode,
        selectedCount: 2,
        useWebApi: true,
        scrapeProgress: null,
        scrapeBusy: false,
        operationBusy: false,
      },
    })

    const toolbar = wrapper.get('[role="toolbar"]')
    expect(toolbar.text()).not.toContain("library.batchSelectVisible")
    expect(toolbar.text()).not.toContain("library.batchExit")
    expect(toolbar.text()).toContain(mode === "trash" ? "library.batchRestore" : "library.batchAddFavorite")
    await toolbar.get("[data-batch-clear]").trigger("click")
    expect(wrapper.emitted("clearSelection")).toHaveLength(1)
    await wrapper.setProps({ operationBusy: true })
    expect(toolbar.findAll("button").every(button => button.element.disabled)).toBe(true)
  })

  it("supports fuzzy suggestion selection for batch tag append", async () => {
    const wrapper = mount(LibraryBatchActionBar, {
      props: {
        mode: "library",
        selectedCount: 2,
        useWebApi: true,
        scrapeProgress: null,
        scrapeBusy: false,
        operationBusy: false,
        userTagSuggestions: ["alpha", "beta", "gamma"],
      },
    })

    const openDialogButton = wrapper
      .findAll("button")
      .find((button) => button.text().includes("library.batchAddTag"))

    expect(openDialogButton).toBeDefined()

    await openDialogButton!.trigger("click")
    await wrapper.get('input[role="combobox"]').setValue("alp")

    const suggestion = wrapper
      .findAll('[role="option"]')
      .find((option) => option.text() === "alpha")

    expect(suggestion).toBeDefined()

    await suggestion!.trigger("mousedown")

    expect(wrapper.emitted("addUserTag")).toEqual([["alpha"]])
  })
})

vi.mock("@/composables/use-tag-organization", async () => {
  const { ref } = await import("vue")
  return { useTagOrganization: () => ({ busy: ref(false), active: ref(undefined), jobs: ref([]), connected: ref(true), dialogOpen: ref(false), openSelected: vi.fn() }), organizationProgressText: () => "", organizationProgressValue: () => 0 }
})