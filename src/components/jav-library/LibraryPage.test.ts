import { mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import LibraryPage from "./LibraryPage.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
    locale: { value: "zh-CN" },
  }),
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    emits: ["click"],
    template: "<button @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("lucide-vue-next", () => ({
  CheckSquare: { template: "<span />" },
  ListChecks: { template: "<span />" },
  X: { template: "<span />" },
}))

vi.mock("@/components/jav-library/ActorProfileCard.vue", () => ({
  default: {
    props: ["actorName"],
    template: "<div data-actor-profile-card>{{ actorName }}</div>",
  },
}))

vi.mock("@/components/jav-library/LibrarySavedViewsControls.vue", () => ({
  default: { template: '<div data-saved-view-controls><slot /></div>' },
}))

vi.mock("@/components/jav-library/VirtualMovieMasonry.vue", () => ({
  default: {
    template: `
      <div data-virtual-masonry>
        <div data-virtual-masonry-header><slot name="header" /></div>
        <div data-virtual-masonry-grid />
      </div>
    `,
  },
}))

describe("LibraryPage", () => {
  let header: HTMLElement
  beforeEach(() => {
    header = document.createElement("div")
    header.setAttribute("data-shell-movie-tools", "")
    document.body.append(header)
  })
  afterEach(() => header.remove())

  it("passes actor profile card into masonry header in normal library mode", () => {
    const wrapper = mount(LibraryPage, {
      props: {
        mode: "library",
        visibleMovies: [],
        activeActorFilter: "Alpha Star",
        actorUserTagSuggestions: [],
      },
    })

    const html = wrapper.html()
    const headerIndex = html.indexOf("data-virtual-masonry-header")
    const actorCardIndex = html.indexOf("data-actor-profile-card")
    const gridIndex = html.indexOf("data-virtual-masonry-grid")

    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(false)
    expect(header.querySelector("[data-saved-view-controls]")).not.toBeNull()
    expect(headerIndex).toBeGreaterThanOrEqual(0)
    expect(actorCardIndex).toBeGreaterThan(headerIndex)
    expect(gridIndex).toBeGreaterThan(actorCardIndex)
    expect(wrapper.find("[data-virtual-masonry-header] [data-actor-profile-card]").exists()).toBe(true)
  })

  it("keeps a compact toolbar without the old sort tabs", () => {
    const wrapper = mount(LibraryPage, {
      props: {
        mode: "library",
        visibleMovies: [],
      },
    })

    expect(wrapper.get("h1").classes()).toContain("sr-only")
    expect(wrapper.find("[data-library-filter-tabs]").exists()).toBe(false)
    expect(wrapper.find("[data-library-tab-trigger]").exists()).toBe(false)
    const batch = header.querySelector("[data-library-batch-toggle]")
    expect(batch?.getAttribute("aria-label")).toBe("library.batchManage")
    expect(batch?.getAttribute("title")).toBe("library.batchManage")
    expect(batch?.textContent).toBe("")
  })

  it("keeps batch actions in the header and removes them when leaving the list", async () => {
    const wrapper = mount(LibraryPage, { props: { mode: "fc2", visibleMovies: [] } })
    header.querySelector<HTMLButtonElement>("[data-saved-view-controls] [data-library-batch-toggle]")!.click()
    expect(wrapper.emitted("enterBatchMode")).toHaveLength(1)
    await wrapper.setProps({ batchMode: true })
    expect(header.querySelectorAll("[data-library-batch-actions] button")).toHaveLength(2)
    await wrapper.setProps({ mode: "trash" })
    expect(header.children).toHaveLength(0)
    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(true)
    wrapper.unmount()
  })
})
