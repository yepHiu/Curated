import { mount, shallowMount } from "@vue/test-utils"
import { nextTick, reactive } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"
import AppShell from "./AppShell.vue"

const routerMocks = vi.hoisted(() => {
  const replace = vi.fn()
  const route = {
    fullPath: "/library",
    name: "library",
    params: {},
    path: "/library",
    query: {},
  }

  return { replace, route }
})

const mediaQueryMatches = vi.hoisted(() => ({ value: true, __v_isRef: true }))
const mobileHeaderMatches = vi.hoisted(() => ({ value: false, __v_isRef: true }))
const notificationUnreadCountMock = vi.hoisted(() => ({ value: 0, __v_isRef: true }))

vi.mock("@vueuse/core", async () => {
  const actual = await vi.importActual<typeof import("@vueuse/core")>("@vueuse/core")

  return {
    ...actual,
    useMediaQuery: (query: string) =>
      query.startsWith("(max-width: 767px)") ? mobileHeaderMatches : mediaQueryMatches,
  }
})

vi.mock("@/composables/use-notification-center", () => ({
  useNotificationCenter: () => ({
    unreadCount: notificationUnreadCountMock,
  }),
}))

// Task tracking has its own lifecycle tests; shell tests avoid provider/service initialization.
vi.mock("@/composables/use-tag-organization", async () => {
  const { ref } = await vi.importActual<typeof import("vue")>("vue")
  return {
    useTagOrganization: () => ({ active: ref(undefined), quiet: ref(false), dialogOpen: ref(false) }),
    startTagOrganizationTracking: vi.fn(), stopTagOrganizationTracking: vi.fn(),
  }
})
vi.mock("@/components/jav-library/TagOrganizationDialog.vue", () => ({ default: { template: "<div />" } }))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: { value: "zh-CN" },
    t: (key: string) => key,
  }),
}))

vi.mock("vue-router", () => ({
  RouterLink: {
    name: "RouterLink",
    props: ["to"],
    template: "<a :data-to=\"JSON.stringify(to)\"><slot /></a>",
  },
  RouterView: {
    name: "RouterView",
    template: "<div />",
  },
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    replace: routerMocks.replace,
  }),
}))

vi.mock("@/services/library-service", async () => {
  const { ref } = await vi.importActual<typeof import("vue")>("vue")

  return {
    useLibraryService: () => ({
      getMovieById: vi.fn(),
      movies: ref([]),
    }),
  }
})

vi.mock("@/composables/use-library-watch-toasts", () => ({
  useLibraryWatchToasts: vi.fn(),
}))

vi.mock("@/composables/use-library-storage-status-alerts", () => ({
  useLibraryStorageStatusAlerts: vi.fn(),
}))

vi.mock("@/composables/use-theme", () => ({
  useTheme: () => ({
    resolvedMode: { value: "light" },
    setThemePreference: vi.fn(),
  }),
}))


vi.mock("@/components/jav-library/AppSidebar.vue", () => ({
  default: {
    name: "AppSidebar",
    props: ["compact", "showCollapseToggle"],
    template: `
      <aside
        :data-compact="compact ? 'true' : 'false'"
        :data-show-collapse-toggle="showCollapseToggle ? 'true' : 'false'"
      />
    `,
  },
}))

vi.mock("@/components/dev/DevEnvironmentBadge.vue", () => ({
  __esModule: true,
  default: { name: "DevEnvironmentBadge", template: "<div />" },
}))

vi.mock("@/components/dev/DevDebugTools.vue", () => ({
  default: { name: "DevDebugTools", template: "<div />" },
}))

vi.mock("@/components/jav-library/ScanProgressDock.vue", () => ({
  default: { name: "ScanProgressDock", template: "<div />" },
}))

vi.mock("@/components/notification-center/NotificationCenter.vue", () => ({
  default: { name: "NotificationCenter", template: "<div data-notification-center />" },
}))

vi.mock("@/components/jav-library/MovieImportDialog.vue", () => ({
  default: { name: "MovieImportDialog", template: "<button data-movie-import>import.trigger</button>" },
}))

vi.mock("@/components/jav-library/ImportMenu.vue", () => ({
  default: { name: "ImportMenu", template: "<div data-import-menu />" },
}))

vi.mock("@/components/ui/sonner", () => ({
  Toaster: { name: "Toaster", template: "<div />" },
}))

vi.mock("@/components/ui/button", () => ({
  Button: { name: "Button", template: "<button><slot /></button>" },
}))

vi.mock("@/components/ui/input", () => ({
  Input: {
    name: "Input",
    props: ["modelValue"],
    emits: ["update:modelValue"],
    template:
      "<input :value=\"modelValue\" @input=\"$emit('update:modelValue', $event.target.value)\" />",
  },
}))

vi.mock("@/components/ui/scroll-area", () => ({
  ScrollArea: { name: "ScrollArea", template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/separator", () => ({
  Separator: { name: "Separator", template: "<hr />" },
}))

describe("AppShell library search route sync", () => {
  beforeEach(() => {
    vi.useFakeTimers()
    mediaQueryMatches.value = true
    mobileHeaderMatches.value = false
    notificationUnreadCountMock.value = 0
    routerMocks.replace.mockClear()
    routerMocks.route = reactive({
      fullPath: "/library",
      name: "library",
      params: {},
      path: "/library",
      query: {},
    })
  })

  it("keeps an active tag filter instead of rewriting it into a text search", async () => {
    shallowMount(AppShell)

    await nextTick()
    routerMocks.replace.mockClear()
    routerMocks.route.fullPath = "/library?tag=Drama"
    routerMocks.route.query = { tag: "Drama" }

    await nextTick()
    await vi.advanceTimersByTimeAsync(300)

    expect(routerMocks.replace).not.toHaveBeenCalled()
  })

  it("renders a split shell instead of the previous rounded workspace container", () => {
    const wrapper = shallowMount(AppShell)

    expect(wrapper.find('[data-shell-layout="split"]').exists()).toBe(true)
    expect(wrapper.html()).not.toContain(
      "rounded-[1.75rem] border border-border/60 bg-background/95",
    )
  })

  it("moves the desktop sidebar collapse toggle into the content header", () => {
    const wrapper = shallowMount(AppShell)

    expect(wrapper.find('[data-sidebar-toggle="desktop"]').exists()).toBe(true)
    expect(wrapper.find('[data-show-collapse-toggle="true"]').exists()).toBe(false)
  })

  it("renders the import menu near the header actions", () => {
    const wrapper = shallowMount(AppShell)

    expect(wrapper.findComponent({ name: "ImportMenu" }).exists()).toBe(true)
  })

  it("shows a detail back link on primary browse drill-down routes", () => {
    routerMocks.route.fullPath =
      "/library?actor=Actor%20A&back=detail&browse=favorites&selected=movie-1"
    routerMocks.route.name = "library"
    routerMocks.route.path = "/library"
    routerMocks.route.query = {
      actor: "Actor A",
      back: "detail",
      browse: "favorites",
      selected: "movie-1",
    }

    const wrapper = mount(AppShell)

    expect(wrapper.text()).toContain("shell.backDetail")
    expect(JSON.parse(wrapper.get("a[data-to]").attributes("data-to") ?? "{}")).toEqual(
      {
        name: "detail",
        params: { id: "movie-1" },
        query: {
          actor: "Actor A",
          browse: "favorites",
          selected: "movie-1",
        },
      },
    )
  })

  it("does not show the global back-to-library link on the comic library root", () => {
    routerMocks.route.fullPath = "/comics"
    routerMocks.route.name = "comics"
    routerMocks.route.path = "/comics"
    routerMocks.route.query = {}

    const wrapper = mount(AppShell)

    expect(wrapper.text()).not.toContain("shell.backLibrary")
    expect(wrapper.find('a[data-to*="\\"name\\":\\"library\\""]').exists()).toBe(false)
  })

  it("returns from comic detail pages to the comic library", () => {
    routerMocks.route.fullPath = "/comics/comic-1"
    routerMocks.route.name = "comic-detail"
    routerMocks.route.params = { id: "comic-1" }
    routerMocks.route.path = "/comics/comic-1"
    routerMocks.route.query = {}

    const wrapper = mount(AppShell)

    expect(wrapper.text()).toContain("shell.backComics")
    expect(JSON.parse(wrapper.get("a[data-to]").attributes("data-to") ?? "{}")).toEqual({
      name: "comics",
    })
  })

  it("returns from comic reader pages with a flush workspace and no shell header", () => {
    routerMocks.route.fullPath =
      "/comics/comic-1/read/3?returnTo=%2Fcomics%2Fcomic-1"
    routerMocks.route.name = "comic-reader"
    routerMocks.route.params = { id: "comic-1", pageIndex: "3" }
    routerMocks.route.path = "/comics/comic-1/read/3"
    routerMocks.route.query = { returnTo: "/comics/comic-1" }

    const wrapper = mount(AppShell)
    const contentFrame = wrapper.get("[data-router-view-frame]")

    expect(wrapper.find("[data-shell-header]").exists()).toBe(false)
    expect(wrapper.find("[data-shell-sidebar]").exists()).toBe(false)
    expect(contentFrame.classes().join(" ")).not.toContain("px-(--app-page-gutter)")
    expect(contentFrame.classes().join(" ")).not.toContain("py-[var(--app-page-py)]")
  })

  it("uses the tightened desktop sidebar grid transition", () => {
    const wrapper = shallowMount(AppShell)
    const split = wrapper.get('[data-shell-layout="split"]')

    expect(split.classes().join(" ")).toContain("lg:duration-200")
    expect(split.classes().join(" ")).not.toContain("lg:duration-300")
  })

  it("uses density variables for desktop shell dimensions", () => {
    const wrapper = shallowMount(AppShell)
    const split = wrapper.get('[data-shell-layout="split"]')
    const header = wrapper.get("[data-shell-header]")
    const splitClasses = split.classes().join(" ")
    const headerClasses = header.classes().join(" ")

    expect(splitClasses).toContain("lg:grid-cols-[var(--app-sidebar-width)_minmax(0,1fr)]")
    expect(splitClasses).not.toContain("lg:grid-cols-[304px_minmax(0,1fr)]")
    expect(headerClasses).toContain("min-h-[var(--app-header-min-height)]")
    expect(headerClasses).not.toContain("min-h-[4.5rem]")
  })

  it.each(["library", "comics", "photos", "comic-reader", "photo-viewer"])(
    "does not wrap %s routes in the global workspace padding",
    (routeName) => {
      routerMocks.route.name = routeName
      routerMocks.route.path = `/${routeName}`
      routerMocks.route.fullPath = `/${routeName}`
      routerMocks.route.query = {}

      const wrapper = shallowMount(AppShell)

      const contentFrame = wrapper.get("[data-router-view-frame]")
      const contentFrameClasses = contentFrame.classes().join(" ")

      expect(contentFrameClasses).not.toContain("px-(--app-page-gutter)")
      expect(contentFrameClasses).not.toContain("py-[var(--app-page-py)]")
    },
  )

  it.each([
    ["actors", "actorsQ", "Mina"],
    ["comics", "q", "rain"],
    ["photos", "q", "beach"],
    ["curated-frames", "cfq", "frame"],
    ["wishlist", "q", "wish"],
  ])("opens the shared search with the current %s query", /* 核对各库的搜索范围与工具挂载点。 */ (name, key, value) => {
    Object.assign(routerMocks.route, { name, path: `/${name}`, fullPath: `/${name}?${key}=${value}`, query: { [key]: value } })
    const wrapper = shallowMount(AppShell)
    expect(wrapper.getComponent({ name: "LibrarySpotlight" }).props("page")).toMatchObject({ scope: name, keyword: value })
    expect(wrapper.find("[data-shell-header] input").exists()).toBe(false)
    expect(wrapper.find("[data-shell-actions] [data-shell-actor-actions]").exists()).toBe(name === "actors")
    const isBookLibrary = name === "comics" || name === "photos"
    expect(wrapper.find("[data-shell-movie-actions]").exists()).toBe(isBookLibrary)
    expect(wrapper.find("[data-shell-movie-tools]").exists()).toBe(isBookLibrary)
  })

  it("treats actor detail as an owned page with actor-library back navigation", () => {
    routerMocks.route.fullPath = "/actors/Mina%20Kaze"
    routerMocks.route.name = "actor-detail"
    routerMocks.route.path = "/actors/Mina%20Kaze"
    routerMocks.route.params = { actorName: "Mina Kaze" }
    routerMocks.route.query = {}

    const wrapper = mount(AppShell)
    const contentFrame = wrapper.get("[data-router-view-frame]")

    expect(wrapper.text()).toContain("shell.backActors")
    expect(JSON.parse(wrapper.get("a[data-to]").attributes("data-to") ?? "{}")).toEqual({
      name: "actors",
    })
    expect(contentFrame.classes().join(" ")).not.toContain("px-4")
    expect(contentFrame.classes().join(" ")).not.toContain("py-4")
  })

  it("keeps detail-origin actor pages wired back to the originating detail", () => {
    routerMocks.route.fullPath =
      "/actors/Mina%20Kaze?back=detail&browse=favorites&selected=movie-1"
    routerMocks.route.name = "actor-detail"
    routerMocks.route.path = "/actors/Mina%20Kaze"
    routerMocks.route.params = { actorName: "Mina Kaze" }
    routerMocks.route.query = {
      back: "detail",
      browse: "favorites",
      selected: "movie-1",
    }

    const wrapper = mount(AppShell)

    expect(wrapper.text()).toContain("shell.backDetail")
    expect(JSON.parse(wrapper.get("a[data-to]").attributes("data-to") ?? "{}")).toEqual({
      name: "detail",
      params: { id: "movie-1" },
      query: {
        browse: "favorites",
        selected: "movie-1",
      },
    })
  })

  it("folds theme toggle and import trigger behind the mobile overflow menu with unread badge", () => {
    mediaQueryMatches.value = false
    mobileHeaderMatches.value = true
    notificationUnreadCountMock.value = 3
    const wrapper = mount(AppShell)

    expect(wrapper.find("[data-theme-toggle]").exists()).toBe(false)
    expect(wrapper.find("[data-shell-mobile-more-trigger]").exists()).toBe(true)
    expect(wrapper.get("[data-shell-mobile-more-trigger]").text()).toContain("3")
    expect(wrapper.find("[data-shell-mobile-chips]").exists()).toBe(true)
  })

  it("hides the mobile menu trigger on the mobile player route to maximize video space", () => {
    mediaQueryMatches.value = false
    mobileHeaderMatches.value = true
    routerMocks.route.name = "player"
    routerMocks.route.path = "/movies/m1/play"
    routerMocks.route.fullPath = "/movies/m1/play"
    routerMocks.route.params = { id: "m1" }
    routerMocks.route.query = {}
    const wrapper = mount(AppShell)

    expect(wrapper.find("[data-mobile-menu-trigger]").exists()).toBe(false)
    expect(wrapper.find("[data-header-back]").exists()).toBe(true)
    expect(wrapper.get("[data-shell-header]").classes()).toContain("player-mobile-header")
  })
})

vi.mock("@/composables/use-task-center", async () => {
  const { ref } = await import("vue")
  return { startTaskCenterTracking: vi.fn(), stopTaskCenterTracking: vi.fn(), useTaskCenter: () => ({ summary: ref({ total: 0, running: 0, queued: 0, waiting: 0, attention: 0, history: 0 }), connected: ref(true), loaded: ref(true) }) }
})

vi.mock("@/i18n", () => ({ i18n: { global: { t: (key: string) => key } } }))
