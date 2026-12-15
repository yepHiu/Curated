import { mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import CuratedFrameLibraryToolbar from "./CuratedFrameLibraryToolbar.vue"

vi.mock("vue-i18n", () => ({ useI18n: () => ({ t: (key: string) => key }) }))

vi.mock("@/components/ui/tabs", () => ({
  TabsList: { template: "<div data-tabs-list><slot /></div>" },
  TabsTrigger: { template: "<button type='button' data-tabs-trigger><slot /></button>" },
}))

describe("CuratedFrameLibraryToolbar", () => {
  let header: HTMLElement
  beforeEach(() => {
    header = document.createElement("div")
    header.innerHTML = '<div data-shell-frame-tools></div><div data-shell-frame-tabs></div><div data-shell-frame-actions></div>'
    document.body.append(header)
  })
  afterEach(() => header.remove())

  it("keeps named view buttons, filters and the shared batch toggle in the header", () => {
    const wrapper = mount(CuratedFrameLibraryToolbar, {
      props: { batchMode: false, showSelectVisible: true, selectVisibleDisabled: false },
      slots: { "actions-start": '<button data-filter />' },
    })
    const tabs = header.querySelectorAll("[data-shell-frame-tabs] button")
    expect(Array.from(tabs, tab => tab.getAttribute("aria-label"))).toEqual([
      "curated.tabTimeline", "curated.tabActors", "curated.tabMovies",
    ])
    for (const tab of tabs) expect(tab.getAttribute("title")).toBe(tab.getAttribute("aria-label"))
    expect(header.querySelector("[data-shell-frame-actions] [data-filter]")).not.toBeNull()
    header.querySelector<HTMLButtonElement>("[data-shell-frame-actions] [data-library-batch-toggle]")!.click()
    expect(wrapper.emitted("enterBatchMode")).toEqual([[]])
    wrapper.unmount()
    expect(header.querySelector('button, [data-slot="separator"]')).toBeNull()
  })

  it("disables select visible for empty results and omits it in actor view", async () => {
    const wrapper = mount(CuratedFrameLibraryToolbar, {
      props: { batchMode: true, showSelectVisible: true, selectVisibleDisabled: true },
    })
    const actions = () => header.querySelectorAll<HTMLButtonElement>("[data-shell-frame-tools] button")
    expect(header.querySelector("[data-library-batch-toggle]")).toBeNull()
    expect(actions()).toHaveLength(2)
    expect(actions()[0]!.disabled).toBe(true)
    await wrapper.setProps({ selectVisibleDisabled: false })
    actions()[0]!.click()
    expect(wrapper.emitted("selectVisible")).toEqual([[]])
    await wrapper.setProps({ showSelectVisible: false })
    expect(actions()).toHaveLength(1)
    actions()[0]!.click()
    expect(wrapper.emitted("exitBatchMode")).toEqual([[]])
    wrapper.unmount()
  })
})
