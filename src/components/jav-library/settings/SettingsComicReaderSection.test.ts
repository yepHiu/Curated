import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import SettingsComicReaderSection from "./SettingsComicReaderSection.vue"
import SettingsPhotoViewerSection from "./SettingsPhotoViewerSection.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("lucide-vue-next", () => ({
  PanelsTopLeft: { name: "PanelsTopLeft", template: "<span />" },
}))

vi.mock("@/components/ui/select", () => ({
  Select: {
    name: "Select",
    props: ["modelValue", "disabled"],
    emits: ["update:modelValue"],
    template:
      "<div class='select-stub' :data-model-value='modelValue' :data-disabled='String(!!disabled)'><slot /></div>",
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

const defaults = {
  mode: "page" as const,
  fit: "contain" as const,
  direction: "ltr" as const,
}

describe.each([
  {
    name: "SettingsComicReaderSection",
    mountSection: () => mount(SettingsComicReaderSection, {
      props: { reader: defaults, saving: false, error: "" },
    }),
    prefix: "comic-reader",
    labelPrefix: "settings.comicReader",
    eventName: "patchReader",
  },
  {
    name: "SettingsPhotoViewerSection",
    mountSection: () => mount(SettingsPhotoViewerSection, {
      props: { viewer: defaults, saving: false, error: "" },
    }),
    prefix: "photo-viewer",
    labelPrefix: "settings.photoViewer",
    eventName: "patchViewer",
  },
] as const)("$name", ({ mountSection, prefix, labelPrefix, eventName }) => {
  it("renders each viewer default in the unified boxed setting row layout", () => {
    const wrapper = mountSection()

    const list = wrapper.get(`[data-${prefix}-settings-list]`)
    expect(list.classes()).toEqual(expect.arrayContaining(["flex", "flex-col", "gap-3"]))

    const fields = [
      ["mode", `${labelPrefix}Mode`, "page"],
      ["fit", `${labelPrefix}Fit`, "contain"],
      ["direction", `${labelPrefix}Direction`, "ltr"],
    ] as const

    for (const [field, label, value] of fields) {
      const row = wrapper.get(`[data-${prefix}-setting-row="${field}"]`)
      const labelEl = row.get(`[data-${prefix}-setting-label]`)
      const trigger = row.get(`[data-${prefix}-setting-trigger]`)
      const select = row.get(".select-stub")

      expect(row.classes()).toEqual(
        expect.arrayContaining([
          "flex",
          "flex-col",
          "gap-3",
          "rounded-lg",
          "border",
          "border-border/50",
          "bg-muted/5",
          "p-4",
          "sm:flex-row",
          "sm:items-center",
          "sm:justify-between",
        ]),
      )
      expect(labelEl.classes()).toEqual(
        expect.arrayContaining(["text-sm", "font-semibold", "text-foreground"]),
      )
      expect(labelEl.text()).toBe(label)
      expect(trigger.classes()).toEqual(expect.arrayContaining(["h-9", "w-full", "sm:w-44"]))
      expect(select.attributes("data-model-value")).toBe(value)
    }
  })

  it("emits viewer preference patches from each select", () => {
    const wrapper = mountSection()
    const selects = wrapper.findAllComponents({ name: "Select" })

    selects[0].vm.$emit("update:modelValue", "scroll")
    selects[1].vm.$emit("update:modelValue", "width")
    selects[2].vm.$emit("update:modelValue", "rtl")

    expect(wrapper.emitted(eventName)).toEqual([
      [{ mode: "scroll" }],
      [{ fit: "width" }],
      [{ direction: "rtl" }],
    ])
  })
})
