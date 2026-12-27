import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import CuratedFramesBatchActionBar from "./CuratedFramesBatchActionBar.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

describe("CuratedFramesBatchActionBar", () => {
  it("allows copying selected IDs unless the selection is empty or busy", async () => {
    const wrapper = mount(CuratedFramesBatchActionBar, {
      props: { selectedCount: 0, exportBusy: false, deleteBusy: false, useWebApi: true, exportError: "" },
    })
    const copy = wrapper.findAll("button").find(button => button.text() === "curated.copySelectedFrameIds")!
    expect(copy.element.disabled).toBe(true)
    await wrapper.setProps({ selectedCount: 2 })
    await copy.trigger("click")
    expect(wrapper.emitted("copyIds")).toHaveLength(1)
    await wrapper.setProps({ exportBusy: true })
    expect(copy.element.disabled).toBe(true)
    await wrapper.setProps({ exportBusy: false, deleteBusy: true })
    expect(copy.element.disabled).toBe(true)
  })

  it("renders raw and watermarked export buttons", async () => {
    const wrapper = mount(CuratedFramesBatchActionBar, {
      props: {
        selectedCount: 2,
        exportBusy: false,
        deleteBusy: false,
        useWebApi: true,
        exportError: "",
      },
    })

    expect(wrapper.text()).not.toContain("library.batchSelectVisible")
    expect(wrapper.text()).not.toContain("library.batchExit")
    const buttons = wrapper.findAll("button")
    const exportButtons = buttons.filter((button) => button.text().includes("curated.export"))

    expect(exportButtons).toHaveLength(2)
    await exportButtons[1]!.trigger("click")
    expect(wrapper.emitted("exportWatermarked")).toHaveLength(1)
    expect(wrapper.text()).not.toContain("curated.exportWebp")
    expect(wrapper.text()).not.toContain("curated.exportPng")
    await wrapper.setProps({ exportError: "Export failed" })
    expect(wrapper.get('[role="alert"]').text()).toBe("Export failed")
  })

  it("keeps raw export disabled without Web API while allowing watermarked export", async () => {
    const wrapper = mount(CuratedFramesBatchActionBar, {
      props: {
        selectedCount: 2,
        exportBusy: false,
        deleteBusy: false,
        useWebApi: false,
        exportError: "",
      },
    })

    const exportButtons = wrapper.findAll("button").filter((button) => button.text().includes("curated.export"))
    expect(exportButtons[0]?.element.disabled).toBe(true)
    expect(exportButtons[1]?.element.disabled).toBe(false)
    await exportButtons[1]!.trigger("click")
    expect(wrapper.emitted("exportWatermarked")).toHaveLength(1)
  })
})
