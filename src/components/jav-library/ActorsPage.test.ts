import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import { reactive } from "vue"
import type { ActorsListDTO } from "@/api/types"

const routeState = reactive({ query: {} as Record<string, unknown> })
const replace = vi.fn(({ query }) => { routeState.query = query })

const listActors = vi.hoisted(() => vi.fn())

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params?.tag != null ? `${key}:${params.tag}` : key,
  }),
}))

vi.mock("vue-router", () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    replace,
  }),
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    movies: { value: [] },
    listActors,
  }),
}))

vi.mock("@/components/jav-library/ActorLibraryCard.vue", () => ({
  default: {
    props: ["actor", "compact"],
    template: '<article data-actor-card :data-compact="compact">{{ actor.name }}</article>',
  },
}))

afterEach(() => {
  listActors.mockReset()
  replace.mockClear()
  routeState.query = {}
})

describe("ActorsPage", () => {
  it("defaults to the portrait wall ordered by movie count and changes layout without fetching again", async () => {
    routeState.query = { actorsQ: "Star" }
    listActors.mockResolvedValueOnce({ total: 1, actors: [{ name: "Alpha Star", movieCount: 12 }] })
    const { default: ActorsPage } = await import("./ActorsPage.vue")
    const wrapper = mount(ActorsPage, { global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(listActors).toHaveBeenCalledWith({ q: "Star", sort: "movieCount", limit: 48, offset: 0 })
    expect(wrapper.get("h1").classes()).toContain("sr-only")
    expect(wrapper.get("[data-actor-sort-toggle]").attributes("title")).toBe("actors.sortMovieCount")
    expect(wrapper.get("[data-actor-grid]").attributes("data-actor-layout")).toBe("wall")
    await wrapper.get('input[value="compact"]').setValue(true)
    expect(routeState.query).toEqual({ actorsQ: "Star", actorView: "compact" })
    expect(wrapper.get("[data-actor-card]").attributes("data-compact")).toBe("true")
    await wrapper.get('input[value="wall"]').setValue(true)
    expect(routeState.query.actorView).toBeUndefined()
    expect(listActors).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it("resorts the whole search, ignores stale pages and retains the directory view", async () => {
    routeState.query = { actorsQ: "Star", actorView: "compact" }
    let finishOldPage!: (result: ActorsListDTO) => void
    listActors
      .mockResolvedValueOnce({ total: 2, actors: [{ name: "Z Star", movieCount: 12 }] })
      .mockReturnValueOnce(new Promise<ActorsListDTO>(resolve => { finishOldPage = resolve }))
      .mockResolvedValueOnce({ total: 2, actors: [{ name: "A Star", movieCount: 1 }] })
      .mockResolvedValueOnce({ total: 2, actors: [{ name: "Z Star", movieCount: 12 }] })
    const { default: ActorsPage } = await import("./ActorsPage.vue")
    const wrapper = mount(ActorsPage, { global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(listActors).toHaveBeenLastCalledWith({ q: "Star", sort: "movieCount", limit: 48, offset: 1 })
    routeState.query = { ...routeState.query, actorSort: "name" }
    await flushPromises()
    expect(wrapper.get("[data-actor-grid]").attributes("data-actor-layout")).toBe("compact")
    expect(listActors).toHaveBeenNthCalledWith(3, { q: "Star", sort: "name", limit: 48, offset: 0 })
    expect(listActors).toHaveBeenLastCalledWith({ q: "Star", sort: "name", limit: 48, offset: 1 })
    finishOldPage({ total: 2, actors: [{ name: "stale", movieCount: 2 }] })
    await flushPromises()
    expect(wrapper.findAll("[data-actor-card]").map(card => card.text())).toEqual(["A Star", "Z Star"])
    wrapper.unmount()
  })

  it("applies actor tags before pagination and clears without changing the layout", async () => {
    routeState.query = { actorTag: "Hidden Actor Tag" }
    listActors.mockResolvedValueOnce({
      total: 1,
      actors: [
        {
          name: "Alpha Star",
          movieCount: 12,
          userTags: ["Hidden Actor Tag"],
        },
      ],
    })
    const { default: ActorsPage } = await import("./ActorsPage.vue")

    const wrapper = mount(ActorsPage, { global: { stubs: { teleport: true } } })
    await flushPromises()

    expect(listActors).toHaveBeenCalledWith(
      expect.objectContaining({ actorTags: ["Hidden Actor Tag"] }),
    )
    expect(wrapper.text()).toContain("Alpha Star")
    expect(wrapper.text()).toContain("Hidden Actor Tag")
    expect(wrapper.text()).toContain("actors.clearTagFilter")
    listActors.mockResolvedValueOnce({ actors: [], total: 0 })
    await wrapper.get("[data-library-filter-chip]").trigger("click")
    await flushPromises()
    expect(routeState.query.actorTag).toBeUndefined()
    wrapper.unmount()
  })
})

it("uses collection copy only without a search", async () => {
  const { default: ActorsPage } = await import("./ActorsPage.vue")
  listActors.mockResolvedValue({ actors: [], total: 0 })
  routeState.query = {}
  const empty = mount(ActorsPage, { global: { stubs: { teleport: true } } })
  await flushPromises()
  expect(empty.text()).toContain("mediaEmpty.title")
  empty.unmount()
  routeState.query = { actorsQ: "missing" }
  const searched = mount(ActorsPage, { global: { stubs: { teleport: true } } })
  await flushPromises()
  expect(searched.text()).toContain("mediaEmpty.noResultsTitle")
  searched.unmount()
  routeState.query = {}
})
