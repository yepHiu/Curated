import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { PhotoBook } from "@/domain/photo/types"
import PhotoLibraryPage from "./PhotoLibraryPage.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key,
  }),
}))

vi.mock("./VirtualPhotoGrid.vue", () => ({
  default: {
    name: "VirtualPhotoGrid",
    props: ["photos"],
    template: "<div data-virtual-photo-grid><article v-for='photo in photos' :key='photo.id'>{{ photo.title }}</article></div>",
  },
}))

function makePhoto(id: string, title: string): PhotoBook {
  return {
    id,
    title,
    tags: [],
    rating: null,
    isFavorite: false,
    pageCount: 12,
    currentPageIndex: 0,
    sourceFileName: `${id}.cbz`,
    location: `D:/Photos/${id}.cbz`,
    addedAt: "2026-07-01T00:00:00.000Z",
    updatedAt: "2026-07-01T00:00:00.000Z",
  }
}

const header = document.createElement("header")
beforeEach(/* 使用与 AppShell 一致的顶栏挂载位置。 */ () => {
  header.innerHTML = '<div data-shell-movie-tools></div><div data-shell-movie-actions></div>'
  document.body.append(header)
})
afterEach(/* 清理当前用例投影的按钮和条件。 */ () => header.remove())

describe("PhotoLibraryPage", () => {
  it("puts icon actions and removable filters in the shared header", /* 验证工具不再占用封面上方的第二行。 */ () => {
    const wrapper = mount(PhotoLibraryPage, {
      props: {
        photos: [makePhoto("photo-1", "Summer Frame")],
        activeSort: "addedAt",
        searchQuery: "summer",
        tagOptions: [{ tag: "portrait", count: 1 }],
      },
    })

    expect(wrapper.find("h1").exists()).toBe(true)
    expect(wrapper.find("[data-page-toolbar]").exists()).toBe(false)
    expect(wrapper.find("[data-book-actions]").exists()).toBe(false)
    const sort = header.querySelector("[data-shell-movie-actions] [data-book-sort-trigger]")
    expect(sort?.textContent).toBe("")
    expect(sort?.getAttribute("title")).toBe("photos.sortByAdded")
    expect(sort?.getAttribute("aria-label")).toBe("library.savedViewSort")
    expect(header.querySelector("[data-book-filter-trigger]")).not.toBeNull()
    header.querySelector<HTMLButtonElement>("[data-shell-movie-tools] [data-library-filter-chip=q]")!.click()
    expect(wrapper.emitted("updateSearch")).toEqual([[""]])
    wrapper.unmount()
    expect(header.querySelector("button")).toBeNull()
  })

  it("renders photo books in the photo wall", () => {
    const wrapper = mount(PhotoLibraryPage, {
      props: {
        photos: [
          makePhoto("photo-1", "Summer Frame"),
          makePhoto("photo-2", "Night Portrait"),
        ],
        activeSort: "addedAt",
      },
    })

    expect(wrapper.text()).toContain("Summer Frame")
    expect(wrapper.text()).toContain("Night Portrait")
  })

  it("emits the selected photo sort when a sort tab is clicked", async () => {
    const wrapper = mount(PhotoLibraryPage, {
      props: {
        photos: [makePhoto("photo-1", "Summer Frame")],
        activeSort: "addedAt",
      },
    })

    wrapper.findComponent({ name: "BookLibraryToolbar" }).vm.$emit("sort", "fileName")
    await flushPromises()

    expect(wrapper.emitted("update:sort")?.[0]).toEqual(["fileName"])
  })
})

it("distinguishes an empty collection, filtered results, loading and errors", async () => {
  // 空库隐藏所有工具，无匹配结果时仍可解除筛选。
  const wrapper = mount(PhotoLibraryPage, { props: { photos: [], activeSort: "addedAt" } })
  expect(header.querySelector("[data-shell-movie-actions] *")).toBeNull()
  expect(wrapper.text()).toContain("mediaEmpty.title")
  expect(wrapper.text()).toContain("photos.emptyDesc")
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
