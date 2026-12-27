import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { ComicBook } from "@/domain/comic/types"
import ComicLibraryPage from "./ComicLibraryPage.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key,
  }),
}))

vi.mock("./VirtualComicGrid.vue", () => ({
  default: {
    name: "VirtualComicGrid",
    props: ["comics", "batchMode", "batchSelectedIds"],
    emits: ["toggleBatchSelect"],
    template:
      "<div data-virtual-comic-grid :data-batch-mode=\"batchMode ? 'true' : 'false'\" :data-selected=\"(batchSelectedIds || []).join(',')\"><button v-for='comic in comics' :key='comic.id' data-comic-select @click=\"$emit('toggleBatchSelect', { id: comic.id, shiftKey: $event.shiftKey })\">{{ comic.title }}</button></div>",
  },
}))

function makeComic(id: string, title: string): ComicBook {
  return {
    id,
    title,
    tags: [],
    rating: null,
    isFavorite: false,
    readStatus: "unread",
    pageCount: 12,
    currentPageIndex: 0,
    sourceFileName: `${id}.cbz`,
    location: `D:/Comics/${id}.cbz`,
    addedAt: "2026-06-01T00:00:00.000Z",
    updatedAt: "2026-06-01T00:00:00.000Z",
  }
}

const header = document.createElement("header")
beforeEach(/* 使用与 AppShell 一致的顶栏挂载位置。 */ () => {
  header.innerHTML = '<div data-shell-movie-tools></div><div data-shell-movie-actions></div>'
  document.body.append(header)
})
afterEach(/* 清理当前用例投影的按钮和条件。 */ () => header.remove())

describe("ComicLibraryPage", () => {
  it("omits the page title and description from the comic wall header", () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [makeComic("comic-1", "Glass City Notebook")],
        activeSort: "addedAt",
      },
    })

    expect(wrapper.text()).toContain("nav.comics")
    expect(wrapper.text()).not.toContain("comics.subtitle")
    expect(wrapper.find("h1").exists()).toBe(true)
  })

  it("renders sample comics in the comic wall", () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [
          makeComic("comic-1", "Glass City Notebook"),
          makeComic("comic-2", "Rain Garden"),
        ],
        activeSort: "addedAt",
      },
    })

    expect(wrapper.text()).toContain("Glass City Notebook")
    expect(wrapper.text()).toContain("Rain Garden")
  })

  it("puts icon actions and removable filters in the shared header", /* 验证工具不再占用封面上方的第二行。 */ () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [makeComic("comic-1", "Glass City Notebook")],
        activeSort: "addedAt",
        searchQuery: "rain",
      },
    })

    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(false)
    expect(wrapper.find("[data-book-actions]").exists()).toBe(false)
    const sort = header.querySelector("[data-shell-movie-actions] [data-book-sort-trigger]")
    expect(sort?.textContent).toBe("")
    expect(sort?.getAttribute("title")).toBe("comics.sortByAdded")
    expect(sort?.getAttribute("aria-label")).toBe("library.savedViewSort")
    expect(header.querySelector("[data-book-filter-trigger]")).not.toBeNull()
    header.querySelector<HTMLButtonElement>("[data-shell-movie-tools] [data-library-filter-chip=q]")!.click()
    expect(wrapper.emitted("updateSearch")).toEqual([[""]])
    wrapper.unmount()
    expect(header.querySelector("button")).toBeNull()
  })

  it("uses the same scroll gutter as the movie grid area", () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [makeComic("comic-1", "Glass City Notebook")],
        activeSort: "addedAt",
      },
    })

    expect(wrapper.get("[data-comic-grid-scroll]").classes()).toEqual(
      expect.arrayContaining(["min-h-0", "flex-1"]),
    )
    expect(wrapper.get("[data-comic-grid-scroll]").classes()).not.toContain("overflow-y-auto")
    expect(wrapper.get("[data-comic-grid-scroll]").classes()).not.toContain("pr-2")
  })

  it("emits the selected comic sort when a sort tab is clicked", async () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [makeComic("comic-1", "Glass City Notebook")],
        activeSort: "addedAt",
      },
    })

    wrapper.findComponent({ name: "BookLibraryToolbar" }).vm.$emit("sort", "fileName")
    await flushPromises()

    expect(wrapper.emitted("update:sort")?.[0]).toEqual(["fileName"])
  })

  it("renders movie-style batch management controls for the comic wall", /* 进入和退出共用的批量选择态。 */ async () => {
    const wrapper = mount(ComicLibraryPage, {
      props: {
        comics: [makeComic("comic-1", "Glass City Notebook")],
        activeSort: "addedAt",
      },
    })

    header.querySelector<HTMLButtonElement>("[data-library-batch-toggle]")!.click()
    expect(wrapper.emitted("enterBatchMode")).toHaveLength(1)

    await wrapper.setProps({
      batchMode: true,
      batchSelectedIds: ["comic-1"],
    })

    expect(wrapper.get("[data-virtual-comic-grid]").attributes("data-batch-mode")).toBe("true")
    expect(wrapper.get("[data-virtual-comic-grid]").attributes("data-selected")).toBe("comic-1")
    expect(header.querySelector("[data-shell-movie-actions] *")).toBeNull()
    const actions = header.querySelectorAll<HTMLButtonElement>("[data-library-batch-actions] button")
    expect(actions).toHaveLength(2)
    actions[0]!.click()
    actions[1]!.click()
    await wrapper.get("[data-comic-select]").trigger("click")

    expect(wrapper.emitted("selectAllVisibleInBatch")).toHaveLength(1)
    expect(wrapper.emitted("exitBatchMode")).toHaveLength(1)
    expect(wrapper.emitted("toggleBatchSelect")).toEqual([[{ id: "comic-1", shiftKey: false }]])
  })
})

it("distinguishes an empty collection, filtered results, loading and errors", async () => {
  // 空库隐藏所有工具，无匹配结果时仍可解除筛选。
  const wrapper = mount(ComicLibraryPage, { props: { comics: [], activeSort: "addedAt" } })
  expect(header.querySelector("[data-shell-movie-actions] *")).toBeNull()
  expect(wrapper.text()).toContain("mediaEmpty.title")
  expect(wrapper.text()).toContain("comics.emptyDesc")
  await wrapper.setProps({ hasConstraints: true, tag: "missing" })
  expect(header.querySelector("[data-library-batch-toggle]")).toBeNull()
  header.querySelector<HTMLButtonElement>("[data-library-filter-chip=tag]")!.click()
  expect(wrapper.emitted("updateTag")).toEqual([[""]])
  expect(wrapper.text()).toContain("mediaEmpty.noResultsTitle")
  const action = wrapper.findAll("button").find(button => button.text().includes("bookBrowser.clearFilters"))!
  await action.trigger("click")
  expect(wrapper.emitted("clearFilters")).toHaveLength(1)
  await wrapper.setProps({ loading: true })
  expect(wrapper.find("[data-media-empty-state]").exists()).toBe(false)
  await wrapper.setProps({ loading: false, loadError: "offline" })
  expect(wrapper.find("[data-media-empty-state]").exists()).toBe(false)
  expect(wrapper.text()).toContain("offline")
  wrapper.unmount()
})
