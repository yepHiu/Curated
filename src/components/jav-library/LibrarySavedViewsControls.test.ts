import { flushPromises, mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import type { Movie } from "@/domain/movie/types"
import { buildSavedViewFiltersV1 } from "@/lib/library-query"
import { createLibraryFilterResult } from "@/lib/library-saved-view-filter"
import LibrarySavedViewsControls from "./LibrarySavedViewsControls.vue"

const viewportMock = vi.hoisted(() => ({ wide: true }))
vi.mock("@vueuse/core", async (importOriginal) => {
  const { ref } = await import("vue")
  return {
    ...await importOriginal<typeof import("@vueuse/core")>(),
    useMediaQuery: () => ref(viewportMock.wide),
  }
})

const routeMock = vi.hoisted(() => ({
  name: "library",
  path: "/library",
  query: {
    q: "Mina",
    playState: "unwatched",
    resolution: "2160p",
    selected: "movie-1",
    autoplay: "1",
    t: "42",
  } as Record<string, string>,
}))

const routerMock = vi.hoisted(() => ({
  push: vi.fn().mockResolvedValue(undefined),
  replace: vi.fn().mockResolvedValue(undefined),
}))

const serviceMock = vi.hoisted(() => ({
  savedViews: {
    value: [
      {
        id: "view-1",
        name: "Five stars",
        filters: {
          schemaVersion: 1 as const,
          mode: "favorites" as const,
          tab: "top-rated" as const,
          userRating: 5,
        },
        sortOrder: 0,
        createdAt: "2026-07-20T00:00:00Z",
        updatedAt: "2026-07-20T00:00:00Z",
      },
    ],
  },
  refreshSavedViews: vi.fn().mockResolvedValue(undefined),
  createSavedView: vi.fn(),
  updateSavedView: vi.fn(),
  deleteSavedView: vi.fn(),
  reorderSavedViews: vi.fn(),
}))

vi.mock("vue-router", () => ({
  useRoute: () => routeMock,
  useRouter: () => routerMock,
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key,
    locale: { value: "en" },
  }),
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => serviceMock,
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: vi.fn(),
}))

const SlotStub = { template: "<div><slot /></div>" }
const ButtonStub = {
  inheritAttrs: false,
  props: ["disabled"],
  emits: ["click"],
  template:
    '<button v-bind="$attrs" :disabled="disabled" @click="$emit(\'click\', $event)"><slot /></button>',
}
const InputStub = {
  inheritAttrs: false,
  props: ["modelValue"],
  emits: ["update:modelValue"],
  template:
    '<input v-bind="$attrs" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const movie: Movie = {
  id: "m1", title: "First", code: "M-1", year: 2024, tags: ["soft"], userTags: ["fav"],
  actors: ["Mina"], studio: "Studio A", resolution: "2160p", runtimeMinutes: 100, rating: 4,
  addedAt: "2026-07-01", location: "m1.mp4", summary: "", isFavorite: false, tone: "", coverClass: "",
}

function filterResult(movies: Movie[]) {
  return createLibraryFilterResult(movies, buildSavedViewFiltersV1("library", routeMock.query), {
    getProgress: () => undefined,
    hasPlayedMovie: () => false,
  })
}

function mountControls(slots?: { default?: string }, movies: Movie[] = []) {
  return mount(LibrarySavedViewsControls, {
    props: { filterResult: filterResult(movies) },
    ...(slots ? { slots } : {}),
    global: {
      stubs: {
        teleport: true,
        Badge: SlotStub,
        Button: ButtonStub,
        Dialog: SlotStub,
        DialogClose: SlotStub,
        DialogContent: SlotStub,
        DialogDescription: SlotStub,
        DialogFooter: SlotStub,
        DialogHeader: SlotStub,
        DialogTitle: SlotStub,
        DropdownMenu: SlotStub,
        DropdownMenuContent: SlotStub,
        DropdownMenuGroup: SlotStub,
        DropdownMenuItem: ButtonStub,
        DropdownMenuCheckboxItem: ButtonStub,
        DropdownMenuLabel: SlotStub,
        DropdownMenuSeparator: SlotStub,
        DropdownMenuSub: SlotStub,
        DropdownMenuSubContent: SlotStub,
        DropdownMenuSubTrigger: SlotStub,
        DropdownMenuTrigger: SlotStub,
        Input: InputStub,
        Popover: SlotStub,
        PopoverContent: SlotStub,
        PopoverTrigger: SlotStub,
        Select: SlotStub,
        SelectContent: SlotStub,
        SelectGroup: SlotStub,
        SelectItem: SlotStub,
        SelectTrigger: SlotStub,
        SelectValue: SlotStub,
        Bookmark: true,
        ArrowUpDown: true,
        Check: true,
        Filter: true,
        LoaderCircle: true,
        Pencil: true,
        RefreshCw: true,
        Save: true,
        Tags: true,
        User: true,
        Building2: true,
        Trash2: true,
        X: true,
      },
    },
  })
}

function buttonByText(wrapper: ReturnType<typeof mountControls>, text: string) {
  const button = wrapper.findAll("button").find((candidate) => candidate.text().trim() === text)
  if (!button) {
    throw new Error(`button not found: ${text}`)
  }
  return button
}

beforeEach(() => {
  viewportMock.wide = true
  routeMock.query = {
    q: "Mina",
    playState: "unwatched",
    resolution: "2160p",
    selected: "movie-1",
    autoplay: "1",
    t: "42",
  }
  serviceMock.refreshSavedViews.mockClear()
  serviceMock.createSavedView.mockReset()
  serviceMock.updateSavedView.mockReset()
  serviceMock.deleteSavedView.mockReset()
  serviceMock.reorderSavedViews.mockReset()
  routerMock.push.mockClear()
  routerMock.replace.mockClear()
})

describe("LibrarySavedViewsControls", () => {
  it("loads views and saves only canonical persistent filters", async () => {
    serviceMock.createSavedView.mockResolvedValue({
      id: "view-created",
      name: "Mina 4K",
      filters: { schemaVersion: 1 },
      sortOrder: 1,
      createdAt: "2026-07-20T00:00:00Z",
      updatedAt: "2026-07-20T00:00:00Z",
    })
    const wrapper = mountControls()
    await flushPromises()
    expect(serviceMock.refreshSavedViews).toHaveBeenCalledTimes(1)
    expect(wrapper.find("[data-library-saved-view-create-panel]").exists()).toBe(true)
    expect(wrapper.text()).toContain("library.savedViewSaveCurrent")
    expect(wrapper.text()).not.toContain("library.savedViewCreateTitle")

    await wrapper.get("[data-library-saved-view-create-name]").setValue("Mina 4K")
    await wrapper.get("[data-library-saved-view-create-panel] form").trigger("submit")
    await flushPromises()

    expect(serviceMock.createSavedView).toHaveBeenCalledWith(
      "Mina 4K",
      expect.objectContaining({
        schemaVersion: 1,
        mode: "library",
        q: "Mina",
        playState: "unwatched",
        resolution: "4k",
      }),
    )
    const filters = serviceMock.createSavedView.mock.calls[0]?.[1]
    expect(filters).not.toHaveProperty("selected")
    expect(filters).not.toHaveProperty("autoplay")
    expect(filters).not.toHaveProperty("t")
  })

  it("applies a Saved View by rebuilding a transient-free route target", async () => {
    const wrapper = mountControls()
    await buttonByText(wrapper, "library.savedViewApply").trigger("click")
    await flushPromises()

    expect(routerMock.push).toHaveBeenCalledWith({
      name: "favorites",
      query: {
        tab: "top-rated",
        userRating: "5",
      },
    })
  })

  it("keeps the draft after a failed save and prevents duplicate submissions", async () => {
    let rejectSave: (reason: Error) => void = () => {}
    serviceMock.createSavedView.mockImplementation(() => new Promise((_, reject) => {
      rejectSave = reject
    }))
    const wrapper = mountControls()
    const form = wrapper.get("[data-library-saved-view-create-panel] form")
    await form.trigger("submit")
    expect(serviceMock.createSavedView).not.toHaveBeenCalled()
    await wrapper.get("[data-library-saved-view-create-name]").setValue("Retry bookmark")
    await form.trigger("submit")
    await form.trigger("submit")
    expect(serviceMock.createSavedView).toHaveBeenCalledTimes(1)
    expect(buttonByText(wrapper, "library.savedViewSave").attributes("disabled")).toBeDefined()
    rejectSave(new Error("Save failed"))
    await flushPromises()
    expect((wrapper.get("[data-library-saved-view-create-name]").element as HTMLInputElement).value).toBe("Retry bookmark")
    expect(buttonByText(wrapper, "library.savedViewSave").attributes("disabled")).toBeUndefined()
  })

  it("opens a standalone form on narrow screens and closes it with Escape", async () => {
    viewportMock.wide = false
    const wrapper = mountControls()
    expect(wrapper.find("[data-library-saved-view-create-panel]").exists()).toBe(false)
    await wrapper.get("[data-library-saved-view-create-trigger]").trigger("select")
    const input = wrapper.get("[data-library-saved-view-create-name]")
    await input.setValue("Mobile bookmark")
    await input.trigger("keydown", { key: "Escape" })
    expect(wrapper.find("[data-library-saved-view-create-name]").exists()).toBe(false)
    expect(serviceMock.createSavedView).not.toHaveBeenCalled()
  })

  it("applies a Saved View when its menu option is double-clicked", async () => {
    const wrapper = mountControls()
    await wrapper.get("[data-library-saved-view-item=view-1]").trigger("dblclick")
    await flushPromises()

    expect(routerMock.push).toHaveBeenCalledWith({
      name: "favorites",
      query: {
        tab: "top-rated",
        userRating: "5",
      },
    })
  })

  it("shows dismissible chips for active URL filters", () => {
    const wrapper = mountControls()
    expect(wrapper.find("[data-library-filter-chips]").exists()).toBe(true)
    expect(wrapper.find("[data-library-filter-chip=playState]").exists()).toBe(true)
    expect(wrapper.find("[data-library-filter-chip=resolution]").exists()).toBe(true)
  })

  // 旧链接带入的系统标签与普通标签可分别取消，也能一起清空。
  it("clears LTX with tags and preserves unrelated filters", async () => {
    routeMock.query = { ltxOnly: "1", tag: "soft", studio: "Studio A" }
    const wrapper = mountControls(undefined, [{ ...movie, hasLtx: true, fileCount: 3 }])
    const button = wrapper.get("[data-library-tag-filter-toggle]")
    expect(button.attributes("aria-pressed")).toBe("true")
    await button.trigger("click")
    const option = wrapper.get('[data-library-tag-filter-kind="system"]')
    expect(option.get("[data-library-tag-filter-count]").text()).toBe("1")
    await option.trigger("click")
    expect(routerMock.replace).toHaveBeenLastCalledWith({
      name: "library", query: { tag: "soft", studio: "Studio A" },
    })
    await wrapper.get("[data-library-tag-filter-clear]").trigger("click")
    expect(routerMock.replace).toHaveBeenLastCalledWith({ name: "library", query: { studio: "Studio A" } })
  })

  it("opens one left-aligned facet picker at a time for tags actors and studios", async () => {
    const wrapper = mountControls(undefined, [movie])
    const layout = wrapper.get("[data-library-filter-popover]")
    expect(layout.classes()).toEqual(expect.arrayContaining(["flex", "flex-wrap", "items-start", "gap-3"]))
    expect(wrapper.find("[data-library-tag-filter-menu]").exists()).toBe(false)
    expect(wrapper.find("[data-library-facet-picker=library-actor-filter]").exists()).toBe(false)

    await wrapper.get("[data-library-tag-filter-toggle]").trigger("click")
    expect(wrapper.text()).toContain("soft")
    expect(wrapper.text()).toContain("fav")
    expect(wrapper.find("[data-library-facet-picker=library-actor-filter]").exists()).toBe(false)

    await wrapper.get("[data-library-actor-filter-toggle]").trigger("click")
    expect(wrapper.find("[data-library-tag-filter-option]").exists()).toBe(false)
    expect(wrapper.text()).toContain("Mina")

    await wrapper.get("[data-library-studio-filter-toggle]").trigger("click")
    expect(wrapper.find("[data-library-facet-picker=library-actor-filter]").exists()).toBe(false)
    expect(wrapper.text()).toContain("Studio A")
  })

  it("updates actors, tags, counts and years when narrowing or clearing studios", async () => {
    const movies = [
      movie,
      { ...movie, id: "m2", actors: ["Mina", "June"], studio: "Studio B", year: 2021,
        tags: ["Drama"], userTags: ["Watch"], resolution: "720p" },
    ]
    routeMock.query = { studio: "Studio A" }
    const wrapper = mountControls(undefined, movies)
    await wrapper.get("[data-library-actor-filter-toggle]").trigger("click")
    const names = () => wrapper.findAll("[data-library-facet-picker-option]")
      .map(row => row.attributes("data-library-facet-picker-option"))
    expect(names()).toEqual(["Mina"])
    expect(wrapper.get("[data-library-tag-filter-count]").text()).toBe("1")
    expect(wrapper.text()).not.toContain("2021")
    expect(wrapper.text()).not.toContain("720p")
    await wrapper.get("[data-library-tag-filter-toggle]").trigger("click")
    expect(names()).toEqual(["fav", "soft"])
    await wrapper.get("[data-library-studio-filter-toggle]").trigger("click")
    expect(names()).toEqual(["Studio A", "Studio B"])
    await wrapper.get("[data-library-actor-filter-toggle]").trigger("click")
    routeMock.query = {}
    await wrapper.setProps({ filterResult: filterResult(movies) })
    expect(names()).toEqual(["Mina", "June"])
    expect(wrapper.get("[data-library-tag-filter-count]").text()).toBe("2")
    expect(wrapper.text()).toContain("2021")
    expect(wrapper.text()).toContain("720p")
  })

  it("renders a separate sort control that highlights the active sort without chips", async () => {
    const idle = mountControls()
    const idleToggle = idle.get("[data-library-sort-toggle]")
    expect(idleToggle.text()).toBe("")
    expect(idleToggle.attributes("title")).toBe("library.savedViewSort")
    expect(idleToggle.attributes("aria-pressed")).toBe("false")
    expect(idle.find("[data-library-filter-chip=sort]").exists()).toBe(false)
    expect(idle.find("[data-library-sort-select]").exists()).toBe(false)

    await idle.get('[data-library-sort-option="code"]').trigger("click")
    await flushPromises()
    expect(routerMock.replace).toHaveBeenCalledWith({
      name: "library",
      query: expect.objectContaining({
        sort: "code",
      }),
    })

    routeMock.query = { ...routeMock.query, sort: "code" }
    const active = mountControls()
    const activeToggle = active.get("[data-library-sort-toggle]")
    expect(activeToggle.text()).toBe("")
    expect(activeToggle.attributes("title")).toBe("library.savedViewSortValue.code")
    expect(activeToggle.attributes("aria-pressed")).toBe("true")
    expect(active.find("[data-library-filter-chip=sort]").exists()).toBe(false)
  })

  it("defaults sort to code in series-only view and allows explicit added override", async () => {
    routeMock.query = { series: "SONE" }
    const seriesDefault = mountControls()
    const toggle = seriesDefault.get("[data-library-sort-toggle]")
    expect(toggle.attributes("title")).toBe("library.savedViewSort")
    expect(toggle.attributes("aria-pressed")).toBe("false")

    await seriesDefault.get('[data-library-sort-option="added"]').trigger("click")
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({
      name: "library",
      query: { series: "SONE", sort: "added" },
    })

    routeMock.query = { series: "SONE", sort: "added" }
    const overridden = mountControls()
    const overriddenToggle = overridden.get("[data-library-sort-toggle]")
    expect(overriddenToggle.attributes("title")).toBe("library.savedViewSortValue.added")
    expect(overriddenToggle.attributes("aria-pressed")).toBe("true")

    await overridden.get('[data-library-sort-option="code"]').trigger("click")
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({
      name: "library",
      query: { series: "SONE" },
    })
  })

  it("keeps the icon actions together outside the scrollable filter chips", () => {
    const wrapper = mountControls({
      default: '<button data-trailing-action type="button">batch</button>',
    })
    const row = wrapper.get("[data-library-saved-view-actions]")
    expect(row.find("[data-trailing-action]").exists()).toBe(true)
    for (const key of ["savedViewFilters", "savedViewSort", "savedViews"]) {
      const button = row.get(`button[aria-label="library.${key}"]`)
      expect(button.attributes("title")).toBe(`library.${key}`)
      expect(button.text()).toBe(key === "savedViewFilters" ? "2" : "")
    }
    expect(row.find("[data-library-filter-chips]").exists()).toBe(false)
    expect(wrapper.get("[data-library-filter-chips]").classes()).toEqual(
      expect.arrayContaining(["flex-nowrap", "overflow-x-auto"]),
    )
  })

  it("does not expose move up or move down actions for saved views", () => {
    const wrapper = mountControls()
    const text = wrapper.get("[data-library-saved-view-item-menu]").text()
    expect(text).toContain("library.savedViewApply")
    expect(text).toContain("library.savedViewDelete")
    expect(text).not.toContain("library.savedViewMoveUp")
    expect(text).not.toContain("library.savedViewMoveDown")
  })

  it("uses the filter popover radius on sort and saved-view menus", () => {
    const wrapper = mountControls()
    const filterMenu = wrapper.get("[data-library-filter-menu]")
    const sortMenu = wrapper.get("[data-library-sort-menu]")
    const savedViewsMenu = wrapper.get("[data-library-saved-views-menu]")
    const savedViewItemMenu = wrapper.get("[data-library-saved-view-item-menu]")
    const createPanel = wrapper.get("[data-library-saved-view-create-panel]")

    expect(filterMenu.classes()).toContain("rounded-2xl")
    expect(sortMenu.classes()).toContain("rounded-2xl")
    expect(savedViewsMenu.classes()).toContain("rounded-2xl")
    expect(savedViewItemMenu.classes()).toContain("rounded-2xl")
    expect(createPanel.classes()).toContain("rounded-2xl")
  })

  it("keeps the save-bookmark action as a trailing capsule button", () => {
    const wrapper = mountControls()
    const saveButton = buttonByText(wrapper, "library.savedViewSave")
    expect(saveButton.classes()).toEqual(expect.arrayContaining(["rounded-full", "px-4"]))
    expect(saveButton.classes()).not.toContain("w-full")
    expect(saveButton.element.parentElement?.classList.contains("justify-end")).toBe(true)
  })
})
