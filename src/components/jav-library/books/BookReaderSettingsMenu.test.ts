import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { DropdownMenuContent } from "@/components/ui/dropdown-menu"
import BookReaderSettingsMenu from "./BookReaderSettingsMenu.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

describe("BookReaderSettingsMenu", () => {
  afterEach(() => {
    document.body.innerHTML = ""
  })

  it("does not show stitch actions for photos", async () => {
    const wrapper = mount(BookReaderSettingsMenu, {
      attachTo: document.body,
      props: {
        kind: "photos",
        mode: "page",
        fit: "contain",
        direction: "ltr",
      },
    })

    await wrapper.get("[data-reader-settings-trigger]").trigger("click")
    await flushPromises()

    expect(document.querySelector("[data-reader-stitch-previous]")).toBeNull()
    expect(document.querySelector("[data-reader-stitch-next]")).toBeNull()
    wrapper.unmount()
  })

  it("opens above the reader toolbar with a gap instead of covering it", async () => {
    const chrome = document.createElement("div")
    chrome.setAttribute("data-book-reader-chrome", "")
    document.body.appendChild(chrome)

    const wrapper = mount(BookReaderSettingsMenu, {
      attachTo: chrome,
      props: {
        anchor: chrome,
        kind: "photos",
        mode: "page",
        fit: "contain",
        direction: "ltr",
      },
    })

    await wrapper.get("[data-reader-settings-trigger]").trigger("click")
    await flushPromises()

    const menu = document.querySelector("[data-reader-settings-menu]")
    const content = wrapper.findComponent(DropdownMenuContent)

    expect(menu?.getAttribute("data-side")).toBe("top")
    expect(content.props("side")).toBe("top")
    expect(content.props("sideOffset")).toBe(8)
    expect(content.props("sideFlip")).toBe(false)
    expect(content.props("collisionPadding")).toBe(8)
    expect(content.props("reference")).toBe(chrome)
    wrapper.unmount()
  })
})
