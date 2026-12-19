import { mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { createLibraryFilterResult } from "@/lib/library-saved-view-filter"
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

vi.mock("@/components/jav-library/LibrarySavedViewsControls.vue", () => ({
  default: { template: '<div data-saved-view-controls><slot /></div>' },
}))

vi.mock("@/components/jav-library/VirtualMovieMasonry.vue", () => ({
  default: {
    template: '<div data-virtual-masonry><slot name="header" /></div>',
  },
}))

describe("LibraryPage", () => {
  const filterResult = createLibraryFilterResult([], { schemaVersion: 1 }, {
    getProgress: () => undefined,
    hasPlayedMovie: () => false,
  })
  let header: HTMLElement
  beforeEach(() => {
    header = document.createElement("div")
    header.innerHTML = '<div data-shell-movie-tools></div><div data-shell-movie-actions></div>'
    document.body.append(header)
  })
  afterEach(() => header.remove())

  it("keeps a compact toolbar without the old sort tabs", () => {
    const wrapper = mount(LibraryPage, {
      props: {
        mode: "library",
        visibleMovies: [],
        filterResult,
      },
    })

    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(false)
    expect(header.querySelector("[data-saved-view-controls]")).not.toBeNull()
    expect(wrapper.get("h1").classes()).toContain("sr-only")
    expect(wrapper.find("[data-library-filter-tabs]").exists()).toBe(false)
    expect(wrapper.find("[data-library-tab-trigger]").exists()).toBe(false)
    const batch = header.querySelector("[data-library-batch-toggle]")
    expect(batch?.getAttribute("aria-label")).toBe("library.batchManage")
    expect(batch?.getAttribute("title")).toBe("library.batchManage")
    expect(batch?.textContent).toBe("")
  })

  it.each(["fc2", "trash"] as const)("keeps %s batch actions in the header", async mode => {
    const wrapper = mount(LibraryPage, { props: { mode, visibleMovies: [], filterResult } })
    const group = mode === "trash" ? "[data-shell-movie-actions]" : "[data-saved-view-controls]"
    const toggle = header.querySelector<HTMLButtonElement>(`${group} [data-library-batch-toggle]`)!
    expect(toggle.getAttribute("aria-label")).toBe("library.batchManage")
    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(false)
    toggle.click()
    expect(wrapper.emitted("enterBatchMode")).toHaveLength(1)
    await wrapper.setProps({ batchMode: true })
    expect(header.querySelector("[data-library-batch-toggle]")).toBeNull()
    const actions = header.querySelectorAll<HTMLButtonElement>("[data-shell-movie-tools] [data-library-batch-actions] button")
    expect(actions).toHaveLength(2)
    actions[0]!.click()
    actions[1]!.click()
    expect(wrapper.emitted("selectAllVisibleInBatch")).toHaveLength(1)
    expect(wrapper.emitted("exitBatchMode")).toHaveLength(1)
    wrapper.unmount()
    expect(header.querySelector("button")).toBeNull()
  })
})
