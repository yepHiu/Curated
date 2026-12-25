import { flushPromises, mount } from "@vue/test-utils"
import { computed, ref } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"
import LibraryView from "./LibraryView.vue"

const pushAppToastMock = vi.hoisted(() => vi.fn())
const pushAppToastLoadingMock = vi.hoisted(() => vi.fn(() => "loading-toast-1"))
const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
}))
const routeState = vi.hoisted(() => ({
  name: "library",
  path: "/library",
  query: {} as Record<string, unknown>,
}))
const serviceState = vi.hoisted(() => ({
  loadError: null as string | null,
  movies: [] as import("@/domain/movie/types").Movie[],
}))
const serviceMocks = vi.hoisted(() => ({
  toggleFavorite: vi.fn(),
  ensureTrashLoaded: vi.fn(),
  reloadMoviesFromApi: vi.fn(),
  refreshMovieMetadata: vi.fn(),
  getActorProfile: vi.fn(),
}))
const scanTrackerStartMock = vi.hoisted(() => vi.fn())

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: ref("zh-CN"),
    t: (key: string) => key,
  }),
}))

vi.mock("vue-router", () => ({
  useRoute: () => routeState,
  useRouter: () => routerMocks,
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: pushAppToastMock,
  pushAppToastLoading: pushAppToastLoadingMock,
}))

vi.mock("@/composables/use-scan-task-tracker", () => ({
  useScanTaskTracker: () => ({
    activeTask: ref(null),
    start: scanTrackerStartMock,
  }),
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    moviesLoaded: computed(() => true),
    movies: computed(() => serviceState.movies),
    trashedMovies: computed(() => []),
    loadError: computed(() => serviceState.loadError),
    ensureTrashLoaded: serviceMocks.ensureTrashLoaded,
    reloadMoviesFromApi: serviceMocks.reloadMoviesFromApi,
    toggleFavorite: serviceMocks.toggleFavorite,
    refreshMovieMetadata: serviceMocks.refreshMovieMetadata,
    getActorProfile: serviceMocks.getActorProfile,
  }),
}))

vi.mock("@/components/jav-library/LibraryPage.vue", () => ({
  default: {
    name: "LibraryPage",
    props: ["visibleMovies", "hasConstraints"],
    emits: ["toggleFavorite", "contextMenu"],
    template: `
      <div data-library-page :data-visible-ids="visibleMovies.map((movie) => movie.id).join(',')">
        <button type="button" data-toggle-favorite @click="$emit('toggleFavorite', { movieId: 'movie-1', nextValue: true })">Favorite</button>
        <button
          type="button"
          data-open-context-menu
          @click="$emit('contextMenu', {
            event: { clientX: 24, clientY: 24 },
            movie: { id: 'movie-1', title: 'Movie 1', code: 'M-1' }
          })"
        >Context</button>
      </div>
    `,
  },
}))

vi.mock("@/components/jav-library/LibraryBatchActionBar.vue", () => ({
  default: { name: "LibraryBatchActionBar", template: "<div />" },
}))

vi.mock("@/components/jav-library/MovieDeleteConfirmDialog.vue", () => ({
  default: { name: "MovieDeleteConfirmDialog", template: "<div />" },
}))

vi.mock("@/components/jav-library/MovieEditDialog.vue", () => ({
  default: { name: "MovieEditDialog", template: "<div />" },
}))

vi.mock("@/components/jav-library/MovieLibraryContextMenu.vue", () => ({
  default: {
    name: "MovieLibraryContextMenu",
    emits: ["refreshMetadata"],
    template: "<button type=\"button\" data-context-refresh-metadata @click=\"$emit('refreshMetadata')\">Refresh</button>",
  },
}))

afterEach(() => {
  routeState.name = "library"
  routeState.path = "/library"
  routeState.query = {}
  serviceState.loadError = null
  serviceState.movies = []
  serviceMocks.toggleFavorite.mockReset()
  serviceMocks.ensureTrashLoaded.mockReset()
  serviceMocks.reloadMoviesFromApi.mockReset()
  serviceMocks.refreshMovieMetadata.mockReset()
  serviceMocks.getActorProfile.mockReset()
  scanTrackerStartMock.mockReset()
  pushAppToastMock.mockReset()
  pushAppToastLoadingMock.mockReset()
  routerMocks.push.mockReset()
  routerMocks.replace.mockReset()
  vi.restoreAllMocks()
  pushAppToastLoadingMock.mockReturnValue("loading-toast-1")
})

describe("LibraryView feedback", () => {
  it("shows a library load error banner when the service reports one", async () => {
    // 保留可见错误，并验证重试按钮执行显式刷新。
    serviceState.loadError = "Failed to load library"

    const wrapper = mount(LibraryView)

    expect(wrapper.get("[data-library-load-error]").text()).toContain("Failed to load library")
    await wrapper.get("[data-library-load-error] button").trigger("click")
    expect(serviceMocks.reloadMoviesFromApi).toHaveBeenCalledOnce()
  })

  it("shows a destructive toast when favorite toggling fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined)
    serviceMocks.toggleFavorite.mockRejectedValueOnce(new Error("favorite failed"))
    const wrapper = mount(LibraryView)

    await wrapper.get("[data-toggle-favorite]").trigger("click")
    await flushPromises()

    expect(pushAppToastMock).toHaveBeenCalledWith("favorite failed", {
      variant: "destructive",
    })
  })

  it("announces a manual batch exactly once even if every request fails", async () => {
    serviceMocks.refreshMovieMetadata.mockRejectedValue(new Error("unavailable"))
    const wrapper = mount(LibraryView)
    const page = wrapper.getComponent({ name: "LibraryPage" })
    page.vm.$emit("enter-batch-mode")
    for (const movieId of ["one", "two"]) page.vm.$emit("toggle-batch-select", { movieId })
    await flushPromises()
    wrapper.getComponent({ name: "LibraryBatchActionBar" }).vm.$emit("refresh-metadata")
    await flushPromises()
    expect(serviceMocks.refreshMovieMetadata).toHaveBeenCalledTimes(2)
    expect(pushAppToastMock).toHaveBeenCalledTimes(1)
    expect(pushAppToastMock).toHaveBeenCalledWith("library.batchScrapeSummary", expect.objectContaining({
      notification: expect.objectContaining({ messageId: "MSG-0029" }),
    }))
    wrapper.unmount()
  })

  it("opts single context metadata refresh tasks into scrape notifications", async () => {
    serviceMocks.refreshMovieMetadata.mockResolvedValueOnce({
      taskId: "task-1",
      type: "scrape.movie",
      status: "pending",
      createdAt: "2026-04-01T00:00:00.000Z",
      progress: 0,
    })
    const wrapper = mount(LibraryView)

    await wrapper.get("[data-open-context-menu]").trigger("click")
    await wrapper.get("[data-context-refresh-metadata]").trigger("click")
    await flushPromises()

    expect(serviceMocks.refreshMovieMetadata).toHaveBeenCalledWith("movie-1")
    expect(pushAppToastLoadingMock).toHaveBeenCalledWith("toasts.manualMovieScrapeStarted")
    expect(scanTrackerStartMock).toHaveBeenCalledWith("task-1", {
      notifyMovieScrape: true,
      hideProgressDock: true,
      loadingToastId: "loading-toast-1",
      scrapeCode: "M-1",
    })
  })

  it("resolves an actor alias to the canonical route and local movie filter", async () => {
    routeState.query = { actor: "Old Actor" }
    serviceState.movies = [
      {
        id: "movie-1",
        title: "Movie 1",
        code: "M-1",
        studio: "Studio",
        actors: ["Canonical Actor"],
        tags: [],
        userTags: [],
        runtimeMinutes: 100,
        rating: 4,
        isFavorite: false,
        addedAt: "2026-07-21",
        location: "D:/movie-1.mp4",
        resolution: "1080p",
        year: 2026,
        summary: "",
        tone: "",
        coverClass: "",
      },
    ]
    serviceMocks.getActorProfile.mockResolvedValueOnce({ name: "Canonical Actor" })

    const wrapper = mount(LibraryView)
    await flushPromises()

    expect(serviceMocks.getActorProfile).toHaveBeenCalledWith("Old Actor")
    expect(routerMocks.replace).toHaveBeenCalledWith({
      name: "library",
      query: { actor: "Canonical Actor" },
    })
    expect(wrapper.get("[data-library-page]").attributes("data-visible-ids")).toBe("movie-1")
  })
})

it.each([
  [{}, false], [{ sort: "rating" }, false], [{ tab: "new" }, false],
  [{ q: "missing" }, true], [{ tag: "missing" }, true], [{ playState: "unwatched" }, true],
  [{ unrated: "1" }, true], [{ year: "2026" }, true],
])("classifies actual content filters separately from ordering: %j", (query, constrained) => {
  routeState.query = query
  const wrapper = mount(LibraryView)
  expect(wrapper.findComponent({ name: "LibraryPage" }).props("hasConstraints")).toBe(constrained)
  wrapper.unmount()
})

vi.mock("@/composables/use-tag-organization", async () => {
  const { ref } = await import("vue")
  return { useTagOrganization: () => ({ busy: ref(false), active: ref(undefined), jobs: ref([]), connected: ref(true), dialogOpen: ref(false), openSelected: vi.fn() }), organizationProgressText: () => "", organizationProgressValue: () => 0 }
})
