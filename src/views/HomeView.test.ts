import { mount } from "@vue/test-utils"
import { computed, ref } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"
import HomeView from "./HomeView.vue"
import type { Movie } from "@/domain/movie/types"

function makeMovie(id: string, overrides: Partial<Movie> = {}): Movie {
  return {
    id,
    title: `Movie ${id}`,
    code: `CODE-${id}`,
    studio: "Studio A",
    actors: ["Actor A"],
    tags: ["tag-a"],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4.0,
    metadataRating: 4.0,
    userRating: undefined,
    summary: `Summary ${id}`,
    isFavorite: false,
    addedAt: "2026-04-01T00:00:00.000Z",
    location: `D:/Library/${id}.mp4`,
    resolution: "1080p",
    year: 2026,
    releaseDate: "2026-04-01",
    tone: "from-primary/35 via-primary/10 to-card",
    coverClass: "aspect-[4/5.6]",
    ...overrides,
  }
}

const defaultMockMovies = vi.hoisted(() => [
  makeMovie("m1", { isFavorite: true, rating: 4.9, userRating: 5, userTags: ["User Tag A"] }),
  makeMovie("m2", { rating: 4.8, actors: ["Actor B"], tags: ["tag-b"], studio: "Studio B" }),
  makeMovie("m3", { rating: 4.6 }),
  makeMovie("m4", { rating: 4.5 }),
  makeMovie("m5", { rating: 4.4 }),
  makeMovie("m6", { rating: 4.3 }),
  makeMovie("m7", { rating: 4.2 }),
  makeMovie("m8", { rating: 4.1 }),
  makeMovie("m9", { rating: 4.0 }),
  makeMovie("m10", { rating: 3.9 }),
  makeMovie("m11", { rating: 3.8 }),
])
const moviesState = vi.hoisted(() => ({ value: defaultMockMovies as Movie[] }))

const routerPushMock = vi.hoisted(() => vi.fn())
const armHomeDetailReturnRestoreMock = vi.hoisted(() => vi.fn())
const homepageSnapshotState = vi.hoisted(() => ({
  value: null as null | {
    dateUtc: string
    generatedAt: string
    generationVersion?: string
    heroMovieIds: string[]
    recommendationMovieIds: string[]
  },
}))
const homepageRecommendationsLoadingState = vi.hoisted(() => ({ value: false }))
const refreshRecommendationsOnlyMock = vi.hoisted(() => vi.fn())
const moviesLoadedState = vi.hoisted(() => ({ value: true }))
const playbackProgressRevisionRef = vi.hoisted(() => ({
  current: null as null | { value: number },
}))
const listSortedByUpdatedDescMock = vi.hoisted(() =>
  vi.fn(() => [
    {
      movieId: "m1",
      positionSec: 180,
      durationSec: 1200,
      updatedAt: "2026-04-12T08:00:00.000Z",
    },
    {
      movieId: "m2",
      positionSec: 300,
      durationSec: 1200,
      updatedAt: "2026-04-12T10:00:00.000Z",
    },
  ]),
)

// Topic tasks are tested separately; homepage model tests must not start service observers.
vi.mock("@/composables/use-tag-organization", () => ({
  useTagOrganization: () => ({ revision: ref(0), active: ref(undefined), connected: ref(true), dialogOpen: ref(false) }),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: ref("en"),
    t: (key: string) => key,
  }),
}))

vi.mock("vue-router", () => ({
  useRouter: () => ({
    push: routerPushMock,
  }),
}))

vi.mock("@/composables/use-home-scroll-preserve", () => ({
  armHomeDetailReturnRestore: armHomeDetailReturnRestoreMock,
  useHomeScrollPreserve: () => ({ persist: vi.fn() }),
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    movies: computed(() => moviesState.value),
    trashedMovies: computed(() => []),
    moviesLoaded: computed(() => moviesLoadedState.value),
  }),
}))

vi.mock("@/lib/playback-progress-storage", () => ({
  listSortedByUpdatedDesc: listSortedByUpdatedDescMock,
  getProgress: vi.fn(),
  playbackProgressRevision: (() => {
    const revision = ref(0)
    playbackProgressRevisionRef.current = revision
    return revision
  })(),
}))

vi.mock("@/composables/use-homepage-daily-recommendations", () => ({
  useHomepageDailyRecommendations: () => ({
    snapshot: homepageSnapshotState,
    loading: homepageRecommendationsLoadingState,
    error: ref<unknown>(null),
    refresh: vi.fn(),
    refreshRecommendationsOnly: refreshRecommendationsOnlyMock,
  }),
}))

vi.mock("@/components/jav-library/MovieCard.vue", () => ({
  default: {
    name: "MovieCard",
    props: ["movie"],
    template: "<article class='movie-card-stub'>{{ movie.title }}</article>",
  },
}))

vi.mock("@/components/jav-library/MediaStill.vue", () => ({
  default: {
    name: "MediaStill",
    template: "<div class='media-still-stub' />",
  },
}))

describe("HomeView", () => {
  beforeEach(() => {
    routerPushMock.mockReset()
    armHomeDetailReturnRestoreMock.mockReset()
    homepageSnapshotState.value = null
    homepageRecommendationsLoadingState.value = false
    refreshRecommendationsOnlyMock.mockReset()
    refreshRecommendationsOnlyMock.mockResolvedValue(homepageSnapshotState.value)
    moviesLoadedState.value = true
    moviesState.value = defaultMockMovies
    listSortedByUpdatedDescMock.mockClear()
    if (playbackProgressRevisionRef.current) {
      playbackProgressRevisionRef.current.value = 0
    }
  })

  it("renders homepage skeleton until movies are loaded", () => {
    moviesLoadedState.value = false

    const wrapper = mount(HomeView)

    expect(wrapper.find("[data-homepage-portal-skeleton]").exists()).toBe(true)
    expect(wrapper.findComponent({ name: "HomepagePortal" }).exists()).toBe(false)
    expect(wrapper.find("[data-home-hero]").exists()).toBe(false)
  })

  it("renders the homepage hero and section rows", () => {
    const wrapper = mount(HomeView)
    const heroFrame = wrapper.get("[data-home-hero-frame]")
    const heroProgressRail = wrapper.get("[data-home-hero-progress-rail]")

    expect(wrapper.find("[data-home-hero]").exists()).toBe(true)
    expect(wrapper.get("[data-home-hero-shell]").classes()).toContain("px-0")
    expect(wrapper.get("[data-home-scroll-region]").classes()).toContain("overflow-y-auto")
    expect(heroFrame.classes()).not.toContain("rounded-[2rem]")
    expect(heroFrame.classes()).not.toContain("bg-card/35")
    expect(heroProgressRail.classes()).toContain("glass-control")
    expect(heroProgressRail.classes()).toContain("mt-3")
    expect(heroProgressRail.classes()).toContain("mx-auto")
    expect(heroProgressRail.classes()).toContain("w-3/4")
    expect(heroProgressRail.classes()).toContain("max-w-[28rem]")
    expect(heroFrame.find("[data-home-hero-progress-rail]").exists()).toBe(false)
    expect(wrapper.get("[data-home-hero-stage]").classes()).toContain("aspect-[calc(1.5/var(--hero-card-fraction))]")
    const fill = heroProgressRail.get('[aria-current="true"] [data-hero-progress-fill]')
    expect(fill.classes()).toContain("bg-primary")
    expect(fill.attributes("style")).toContain("animation-duration: 6000ms")
    expect(wrapper.findAll("[data-hero-progress-item]")).toHaveLength(8)
    expect(wrapper.text()).toContain("home.sectionRecentTitle")
    expect(wrapper.text()).toContain("home.sectionRecommendTitle")
    expect(wrapper.text()).toContain("home.sectionContinueTitle")
    expect(wrapper.text()).not.toContain("home.sectionTasteTitle")
    expect(wrapper.get("[data-home-browse-library]").text()).toContain("home.browseLibraryNext")
    expect(wrapper.getComponent({ name: "HomeContinueRow" }).findAll(".movie-card-stub")).toHaveLength(2)
  })

  it("stays on home during wheel and touch scrolling and opens the library with the footer action", async () => {
    const wrapper = mount(HomeView)
    const scrollRegion = wrapper.get("[data-home-scroll-region]").element as HTMLElement
    Object.defineProperties(scrollRegion, {
      clientHeight: { configurable: true, value: 400 },
      scrollHeight: { configurable: true, value: 1200 },
    })

    scrollRegion.dispatchEvent(new WheelEvent("wheel", { bubbles: true, deltaY: 120 }))
    expect(routerPushMock).not.toHaveBeenCalledWith({ name: "library" })

    scrollRegion.scrollTop = 800
    scrollRegion.dispatchEvent(new WheelEvent("wheel", { bubbles: true, deltaY: 50 }))
    expect(routerPushMock).not.toHaveBeenCalledWith({ name: "library" })

    scrollRegion.dispatchEvent(new WheelEvent("wheel", { bubbles: true, deltaY: 35 }))
    scrollRegion.dispatchEvent(new WheelEvent("wheel", { bubbles: true, deltaY: 120 }))
    scrollRegion.dispatchEvent(new TouchEvent("touchstart", {
      bubbles: true,
      touches: [{ clientY: 200 } as Touch],
    }))
    scrollRegion.dispatchEvent(new TouchEvent("touchmove", {
      bubbles: true,
      touches: [{ clientY: 80 } as Touch],
    }))
    expect(routerPushMock).not.toHaveBeenCalled()

    await wrapper.get("[data-home-browse-library]").trigger("click")
    expect(routerPushMock).toHaveBeenCalledWith({ name: "library" })
    wrapper.unmount()
  })

  it("renders dedicated empty state after movies finish loading with no results", () => {
    moviesState.value = []

    const wrapper = mount(HomeView)

    expect(wrapper.find("[data-homepage-empty-state]").exists()).toBe(true)
    expect(wrapper.findComponent({ name: "HomepagePortal" }).exists()).toBe(false)
    expect(wrapper.find("[data-homepage-portal-skeleton]").exists()).toBe(false)
    expect(wrapper.text()).toContain("mediaEmpty.title")
    expect(wrapper.text()).toContain("home.emptyBody")
  })

  it("prefers backend daily snapshot ids for hero and recommendations", () => {
    homepageSnapshotState.value = {
      dateUtc: "2026-04-15",
      generatedAt: "2026-04-15T00:00:01Z",
      generationVersion: "v1",
      heroMovieIds: ["m9", "m8", "m7", "m6", "m5", "m4", "m3", "m2"],
      recommendationMovieIds: ["m11", "m10", "m1"],
    }

    const wrapper = mount(HomeView)
    const portal = wrapper.getComponent({ name: "HomepagePortal" })
    const model = portal.props("model") as {
      heroMovies: Movie[]
      recommendations: { movie: Movie }[]
    }

    expect(model.heroMovies.map((movie) => movie.id)).toEqual([
      "m9",
      "m8",
      "m7",
      "m6",
      "m5",
      "m4",
      "m3",
      "m2",
    ])
    expect(model.recommendations.map((entry) => entry.movie.id)).toEqual(["m11", "m10", "m1"])
  })

  it("refreshes today's recommendation row while preserving the current hero ids", async () => {
    const heroMovieIds = ["m9", "m8", "m7", "m6", "m5", "m4", "m3", "m2"]
    const recommendationMovieIds = ["m11", "m10", "m1"]
    homepageSnapshotState.value = {
      dateUtc: "2026-04-15",
      generatedAt: "2026-04-15T00:00:01Z",
      generationVersion: "v1",
      heroMovieIds,
      recommendationMovieIds,
    }

    const wrapper = mount(HomeView)

    const refreshButton = wrapper.get("[data-home-refresh-recommendations]")
    expect(refreshButton.attributes("data-variant")).toBe("ghost")
    expect(refreshButton.attributes("data-size")).toBe("icon-sm")

    await wrapper.get("[data-home-refresh-recommendations]").trigger("click")

    expect(refreshRecommendationsOnlyMock).toHaveBeenCalledTimes(1)
    expect(refreshRecommendationsOnlyMock).toHaveBeenCalledWith({
      preserveHeroMovieIds: heroMovieIds,
      excludeRecommendationMovieIds: recommendationMovieIds,
    })
  })

  it("uses a slower refresh icon spin while today's recommendation row is refreshing", () => {
    homepageRecommendationsLoadingState.value = true

    const wrapper = mount(HomeView)
    const refreshButton = wrapper.get("[data-home-refresh-recommendations]")
    const loadingIcon = refreshButton.get("svg")

    expect(loadingIcon.classes()).toContain("motion-safe:animate-spin")
    expect(loadingIcon.attributes("style")).toContain("animation-duration: 4s")
  })

  it("debounces portal model rebuilds caused only by playback progress revision changes", async () => {
    vi.useFakeTimers()
    try {
      const wrapper = mount(HomeView)
      expect(wrapper.getComponent({ name: "HomepagePortal" }).props("model")).toBeTruthy()
      const initialReadCount = listSortedByUpdatedDescMock.mock.calls.length
      expect(initialReadCount).toBeGreaterThan(0)

      expect(playbackProgressRevisionRef.current).toBeTruthy()
      if (!playbackProgressRevisionRef.current) return

      playbackProgressRevisionRef.current.value += 1
      await wrapper.vm.$nextTick()
      playbackProgressRevisionRef.current.value += 1
      await wrapper.vm.$nextTick()
      playbackProgressRevisionRef.current.value += 1
      await wrapper.vm.$nextTick()

      expect(listSortedByUpdatedDescMock).toHaveBeenCalledTimes(initialReadCount)

      await vi.advanceTimersByTimeAsync(4_999)
      await wrapper.vm.$nextTick()
      expect(listSortedByUpdatedDescMock).toHaveBeenCalledTimes(initialReadCount)

      await vi.advanceTimersByTimeAsync(1)
      await wrapper.vm.$nextTick()
      expect(wrapper.getComponent({ name: "HomepagePortal" }).props("model")).toBeTruthy()
      expect(listSortedByUpdatedDescMock.mock.calls.length).toBeGreaterThan(initialReadCount)
    } finally {
      vi.useRealTimers()
    }
  })

  it("arms homepage restore before opening detail", async () => {
    const wrapper = mount(HomeView)

    wrapper.getComponent({ name: "HomepagePortal" }).vm.$emit("openDetails", "m1")
    await wrapper.vm.$nextTick()

    expect(armHomeDetailReturnRestoreMock).toHaveBeenCalledTimes(1)
    expect(routerPushMock).toHaveBeenCalledWith({
      name: "detail",
      params: { id: "m1" },
      query: { back: "home" },
    })
  })
})
