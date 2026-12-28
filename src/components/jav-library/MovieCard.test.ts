import { mount, type VueWrapper } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { Movie } from "@/domain/movie/types"

import MovieCard, { MOVIE_CARD_OPEN_DETAILS_DELAY_MS } from "./MovieCard.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

function makeMovie(overrides: Partial<Movie> = {}): Movie {
  return {
    id: "movie-card-1",
    code: "MOV-001",
    title: "Movie 1",
    studio: "Studio",
    actors: ["Actor"],
    tags: [],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4,
    summary: "",
    isFavorite: false,
    addedAt: "2026-05-03",
    location: "D:/Media/MOV-001.mp4",
    resolution: "1080p",
    year: 2026,
    tone: "",
    coverClass: "",
    thumbUrl: "/api/library/movies/movie-card-1/asset/thumb?v=test-movie-card",
    ...overrides,
  }
}

function dispatchCardClick(wrapper: VueWrapper, detail: number) {
  wrapper.get("[data-movie-card-id] button").element.dispatchEvent(
    new MouseEvent("click", { bubbles: true, cancelable: true, detail }),
  )
}

describe("MovieCard", () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it("prefers the card thumbnail over the detail cover", () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie({
          coverUrl: "/api/library/movies/movie-card-1/asset/cover?v=cover",
          thumbUrl: "/api/library/movies/movie-card-1/asset/thumb?v=thumb",
        }),
      },
    })

    expect(wrapper.get("img").attributes("src")).toContain("/asset/thumb")
  })

  it("keeps the poster overlay visible when a loaded poster card is remounted", async () => {
    const movie = makeMovie()
    const first = mount(MovieCard, {
      props: {
        movie,
      },
    })

    await first.get("img").trigger("load")
    expect(first.find(".bg-gradient-to-t").exists()).toBe(true)
    first.unmount()

    const second = mount(MovieCard, {
      props: {
        movie,
      },
    })

    expect(second.find(".bg-gradient-to-t").exists()).toBe(true)
  })

  it("shows the add hint only when both tag sources are empty", /* 两类标签都为空时沿用整卡的详情入口。 */ async () => {
    const wrapper = mount(MovieCard, { props: { movie: makeMovie() } })
    const row = wrapper.get("[data-movie-tag-row]")
    expect(row.text()).toBe("common.addTag")
    const hint = row.get('[data-slot="badge"]')
    expect(hint.classes()).toContain("border-dashed")
    expect(hint.find("svg").exists()).toBe(true)
    await hint.trigger("click")
    expect(wrapper.emitted("openDetails")).toEqual([["movie-card-1"]])

    await wrapper.setProps({ movie: makeMovie({ userTags: [" "], tags: [""] }) })
    expect(row.text()).toBe("common.addTag")
    await wrapper.setProps({ movie: makeMovie({ tags: ["drama"] }) })
    expect(row.text()).toBe("drama")
    await wrapper.setProps({ movie: makeMovie({ userTags: ["favorite"] }) })
    expect(row.text()).toBe("favorite")
    await wrapper.setProps({ maxTags: 0 })
    expect(row.text()).toBe("+1")
  })

  it("reserves visible space for the tag overflow badge on narrow cards", async () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie({
          userTags: ["favorite", "performer"],
          tags: ["subtitle", "collection"],
        }),
        showFavorite: true,
      },
    })

    expect(wrapper.get("[data-movie-tag-row]").classes()).toEqual(
      expect.arrayContaining(["min-w-0", "overflow-hidden"]),
    )
    for (const tag of wrapper.findAll("[data-movie-card-tag]")) {
      expect(tag.classes()).toEqual(expect.arrayContaining(["min-w-0", "shrink"]))
    }
    const overflow = wrapper.get("[data-movie-tag-overflow]")
    expect(overflow.text()).toBe("+1")
    expect(overflow.classes()).toContain("shrink-0")
    expect(wrapper.get("[data-movie-favorite-toggle]").classes()).toContain("size-11")

    await wrapper.setProps({ maxTags: 2 })
    expect(wrapper.findAll("[data-movie-card-tag]").map((tag) => tag.text())).toEqual([
      "favorite", "performer",
    ])
    expect(wrapper.get("[data-movie-tag-overflow]").text()).toBe("+2")
  })

  it("opens the code search separately from the card action", async () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie({ code: "ABC 123" }),
      },
    })

    const link = wrapper.get("[data-movie-code-link]")
    expect(link.element.tagName).toBe("A")
    expect(link.attributes("href")).toBe("https://javdb.com/search?q=ABC%20123&f=all")
    expect(link.attributes("target")).toBe("_blank")
    expect(link.attributes("rel")).toBe("noopener noreferrer")
    expect(wrapper.get("[data-movie-card-id] button").element.contains(link.element)).toBe(false)

    link.element.addEventListener("click", (event) => event.preventDefault())
    await link.trigger("click")
    expect(wrapper.emitted("openDetails")).toBeUndefined()
    expect(wrapper.emitted("openPlayer")).toBeUndefined()
  })

  it("uses a theme border instead of a checkbox for batch selection", async () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie(),
        batchMode: true,
        batchChecked: true,
      },
    })

    expect(wrapper.find("input[type=checkbox]").exists()).toBe(false)
    expect(wrapper.get("[data-movie-card-selected]").classes()).toEqual(
      expect.arrayContaining(["border-2", "border-primary"]),
    )
    const toggle = wrapper.get("[data-movie-batch-toggle]")
    expect(toggle.attributes("aria-pressed")).toBe("true")
    expect(wrapper.get("[data-movie-code-link]").element.tagName).toBe("SPAN")
    expect(wrapper.get("[data-movie-code-link]").attributes("href")).toBeUndefined()
    await toggle.trigger("click")
    expect(wrapper.emitted("toggleBatchSelect")).toEqual([
      [{ movieId: "movie-card-1", shiftKey: false }],
    ])
  })

  it("emits a shift-click batch selection payload", async () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie(),
        batchMode: true,
      },
    })

    await wrapper.get("[data-movie-batch-toggle]").trigger("click", { shiftKey: true })
    expect(wrapper.emitted("toggleBatchSelect")).toEqual([
      [{ movieId: "movie-card-1", shiftKey: true }],
    ])
  })

  it("opens details after a delayed single click", async () => {
    vi.useFakeTimers()
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie(),
      },
    })

    dispatchCardClick(wrapper, 1)
    expect(wrapper.emitted("openDetails")).toBeUndefined()
    await vi.advanceTimersByTimeAsync(MOVIE_CARD_OPEN_DETAILS_DELAY_MS)
    expect(wrapper.emitted("openDetails")).toEqual([["movie-card-1"]])
    expect(wrapper.emitted("openPlayer")).toBeUndefined()
  })

  it("opens the player on double-click without opening details", async () => {
    vi.useFakeTimers()
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie(),
      },
    })

    dispatchCardClick(wrapper, 1)
    dispatchCardClick(wrapper, 2)
    await vi.runOnlyPendingTimersAsync()
    expect(wrapper.emitted("openPlayer")).toEqual([["movie-card-1"]])
    expect(wrapper.emitted("openDetails")).toBeUndefined()
  })

  it("opens details immediately from a keyboard activation", async () => {
    const wrapper = mount(MovieCard, {
      props: {
        movie: makeMovie(),
      },
    })

    dispatchCardClick(wrapper, 0)
    expect(wrapper.emitted("openDetails")).toEqual([["movie-card-1"]])
    expect(wrapper.emitted("openPlayer")).toBeUndefined()
  })
})

// 同名标签只在卡片合并，取消最后一份文件标记后继续显示个人标签。
it("shows the LTX system tag first and counts it once within the tag limit", async () => {
  const wrapper = mount(MovieCard, { props: { movie: makeMovie({ hasLtx: true, fileCount: 1 }) } })
  const row = wrapper.get("[data-movie-tag-row]")
  expect(row.text()).toBe("LTX")
  expect(wrapper.find("[data-movie-file-count]").exists()).toBe(false)
  const movie = makeMovie({ hasLtx: true, fileCount: 3, userTags: ["mine", " ltx "], tags: ["LTX", "film"] })
  await wrapper.setProps({ movie, maxTags: 2 })
  expect(wrapper.get("[data-movie-file-count]").isVisible()).toBe(true)
  expect(row.get("[data-movie-card-tag]").attributes("data-movie-ltx")).toBeDefined()
  const visible = row.findAll("[data-movie-card-tag]")
  expect(visible.map(/* 忽略标签之间的布局空白。 */ tag => tag.text())).toEqual(["LTX", "mine"])
  expect(row.get("[data-movie-tag-overflow]").text()).toBe("+1")
  await wrapper.setProps({ maxTags: 0 })
  expect(row.text()).toBe("+3")
  await wrapper.setProps({ movie: makeMovie({ hasLtx: false, userTags: ["LTX"] }), maxTags: 2 })
  expect(wrapper.find("[data-movie-ltx]").exists()).toBe(false)
  expect(row.text()).toBe("LTX")
})

it("keeps compact cards identifiable after a poster fails, without edit controls", async () => {
  const wrapper = mount(MovieCard, { props: { compact: true, showFavorite: false, movie: makeMovie() } })
  expect(wrapper.find("[data-movie-tag-row]").exists()).toBe(false)
  expect(wrapper.find("[data-movie-favorite-toggle]").exists()).toBe(false)
  await wrapper.get("img").trigger("error")
  expect(wrapper.find("img").exists()).toBe(false)
  expect(wrapper.text()).toContain("MOV-001")
  expect(wrapper.text()).toContain("Actor")
  await wrapper.setProps({ movie: makeMovie({ thumbUrl: "/api/new-poster" }) })
  expect(wrapper.get("img").attributes("src")).toContain("/api/new-poster")
  wrapper.unmount()
})
