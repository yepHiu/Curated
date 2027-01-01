import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"

const getActorProfile = vi.fn()
const patchActorExternalLinks = vi.fn()
const patchActorUserTags = vi.fn()
const curationHistory = vi.fn()
const editCuration = vi.fn()
const routerPush = vi.fn()
const scrapeActorProfile = vi.fn()
const getTaskStatus = vi.fn()
const pushAppToastMock = vi.hoisted(() => vi.fn())

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("vue-router", () => ({
  useRouter: () => ({
    push: routerPush,
  }),
}))

vi.mock("@vueuse/core", () => ({
  useFocusWithin: () => ({ focused: ref(true) }),
  useResizeObserver: vi.fn(),
  onClickOutside: vi.fn(),
}))

vi.mock("lucide-vue-next", () => ({
  Tags: { template: "<span />" },
  Plus: { name: "Plus", template: "<span />" },
  X: { name: "X", template: "<span />" },
}))

vi.mock("@/api/http-client", () => ({
  HttpClientError: class HttpClientError extends Error {
    status: number
    apiError?: { code: string; message: string; retryable: boolean }

    constructor(
      status: number,
      apiError?: { code: string; message: string; retryable: boolean },
    ) {
      super(apiError?.message ?? `HTTP ${status}`)
      this.status = status
      this.apiError = apiError
    }
  },
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    getActorProfile,
    patchActorExternalLinks,
    patchActorUserTags,
    curationHistory,
    editCuration,
    scrapeActorProfile,
    getTaskStatus,
  }),
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: pushAppToastMock,
}))

vi.mock("@/composables/use-user-tag-suggest-keyboard", () => ({
  useUserTagSuggestKeyboard: () => ({
    highlightIndex: ref(-1),
    onTagSuggestKeydown: vi.fn(),
  }),
}))

vi.mock("@/lib/actors-route-query", () => ({
  ACTORS_SEARCH_QUERY_KEY: "actorsQ",
  mergeActorsQuery: vi.fn(() => ({})),
}))

vi.mock("@/lib/user-tag-suggestions", () => ({
  filterUserTagSuggestions: vi.fn(() => []),
}))

vi.mock("@/components/ui/avatar", () => ({
  Avatar: { template: "<div><slot /></div>" },
  AvatarFallback: { template: "<div><slot /></div>" },
  AvatarImage: { template: "<img />" },
}))

vi.mock("@/components/ui/badge", () => ({
  Badge: { template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    emits: ["click"],
    template: "<button @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("@/components/ui/card", () => ({
  Card: { template: "<div><slot /></div>" },
  CardContent: { template: "<div><slot /></div>" },
  CardHeader: { template: "<div><slot /></div>" },
  CardTitle: { template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/dialog", () => ({
  Dialog: {
    props: ["open"],
    emits: ["update:open"],
    template: "<div><slot /></div>",
  },
  DialogTrigger: { template: "<slot />" },
  DialogClose: {
    emits: ["click"],
    template: "<button @click=\"$emit('click', $event)\"><slot /></button>",
  },
  DialogContent: { template: "<div><slot /></div>" },
  DialogDescription: { template: "<div><slot /></div>" },
  DialogFooter: { template: "<div><slot /></div>" },
  DialogHeader: { template: "<div><slot /></div>" },
  DialogTitle: { template: "<div><slot /></div>" },
}))

async function mountComponent() {
  vi.resetModules()
  vi.stubEnv("VITE_USE_WEB_API", "true")
  const mod = await import("./ActorProfileCard.vue")
  return mount(mod.default, {
    props: {
      actorName: "Alpha Star",
      userTagSuggestions: [],
    },
    global: {
      stubs: {
        Teleport: false,
      },
    },
  })
}

async function mountComponentWithProps(props: Record<string, unknown>) {
  vi.resetModules()
  vi.stubEnv("VITE_USE_WEB_API", "true")
  const mod = await import("./ActorProfileCard.vue")
  return mount(mod.default, {
    props: {
      actorName: "Alpha Star",
      userTagSuggestions: [],
      ...props,
    },
    global: {
      stubs: {
        Teleport: false,
      },
    },
  })
}

describe("ActorProfileCard", () => {
  beforeEach(() => {
    getActorProfile.mockReset()
    patchActorExternalLinks.mockReset()
    patchActorUserTags.mockReset()
    curationHistory.mockReset()
    editCuration.mockReset()
    routerPush.mockReset()
    scrapeActorProfile.mockReset()
    getTaskStatus.mockReset()
    pushAppToastMock.mockReset()
  })

  it("resolves old actor names in Mock mode without auto scraping", async () => {
    vi.resetModules()
    vi.stubEnv("VITE_USE_WEB_API", "false")
    getActorProfile.mockResolvedValue({ name: "Canonical Actor" })
    const mod = await import("./ActorProfileCard.vue")
    const wrapper = mount(mod.default, { props: { actorName: "Old Alias" } })
    await flushPromises()
    expect(getActorProfile).toHaveBeenCalledWith("Old Alias")
    expect(wrapper.emitted("resolvedName")).toEqual([["Canonical Actor"]])
    expect(scrapeActorProfile).not.toHaveBeenCalled()
    wrapper.unmount()
    vi.unstubAllEnvs()
  })

  it("opens the actor edit dialog and replaces the saved external link", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: ["https://example.com/a"],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })
    patchActorExternalLinks.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: ["https://example.com/b"],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    expect(wrapper.text()).toContain("https://example.com/a")
    expect(wrapper.find("[data-actor-external-link-add]").exists()).toBe(false)

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    expect(wrapper.find("[data-actor-edit-dialog]").exists()).toBe(true)

    await wrapper.get("[data-actor-edit-external-link-input]").setValue("https://example.com/b")
    await wrapper.get("[data-actor-edit-save]").trigger("click")
    await flushPromises()

    expect(patchActorExternalLinks).toHaveBeenCalledWith("Alpha Star", ["https://example.com/b"])
    expect(wrapper.text()).not.toContain("https://example.com/a")
    expect(wrapper.text()).toContain("https://example.com/b")
  })

  it("shows a dialog validation error for invalid external links", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    await wrapper.get("[data-actor-edit-external-link-input]").setValue("ftp://example.com")
    await wrapper.get("[data-actor-edit-save]").trigger("click")

    expect(wrapper.text()).toContain("library.actorExternalLinksInvalid")
    expect(patchActorExternalLinks).not.toHaveBeenCalled()
  })

  it("discards external-link draft changes when the dialog is cancelled", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: ["https://example.com/a"],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    await wrapper.get("[data-actor-edit-external-link-input]").setValue("https://example.com/draft")
    await wrapper.get("[data-actor-edit-cancel]").trigger("click")

    expect(wrapper.find("[data-actor-edit-dialog]").exists()).toBe(false)
    expect(wrapper.text()).toContain("https://example.com/a")
    expect(wrapper.text()).not.toContain("https://example.com/draft")

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    const reopenedInput = wrapper.get("[data-actor-edit-external-link-input]")
    expect((reopenedInput.element as HTMLInputElement).value).toBe("https://example.com/a")
  })

  it("shows a friendly message instead of raw HTTP 404 when saving fails with not found", async () => {
    const { HttpClientError } = await import("@/api/http-client")

    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })
    patchActorExternalLinks.mockRejectedValue(new HttpClientError(404))

    const wrapper = await mountComponent()
    await flushPromises()

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    await wrapper.get("[data-actor-edit-external-link-input]").setValue("https://example.com/b")
    await wrapper.get("[data-actor-edit-save]").trigger("click")
    await flushPromises()

    expect(wrapper.text()).toContain("library.actorExternalLinksUnsupported")
    expect(wrapper.text()).not.toContain("HTTP 404")
  })

  it("shows actor not found only for structured actor-not-found responses", async () => {
    const { HttpClientError } = await import("@/api/http-client")

    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })
    patchActorExternalLinks.mockRejectedValue(
      new HttpClientError(404, {
        code: "COMMON_NOT_FOUND",
        message: "actor not found",
        retryable: false,
      }),
    )

    const wrapper = await mountComponent()
    await flushPromises()

    await wrapper.get("[data-actor-edit-open]").trigger("click")
    await wrapper.get("[data-actor-edit-external-link-input]").setValue("https://example.com/b")
    await wrapper.get("[data-actor-edit-save]").trigger("click")
    await flushPromises()

    expect(wrapper.text()).toContain("library.actorProfileNotFound")
  })

  it("hides the external links section when no saved external link exists", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    expect(wrapper.text()).not.toContain("library.actorExternalLinks")
    expect(wrapper.find("[data-actor-edit-open]").exists()).toBe(true)
  })

  it("renders the external links heading only once on the card when a link exists", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: ["https://example.com/a"],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    const text = wrapper.text()
    const count = text.split("library.actorExternalLinks").length - 1

    expect(count).toBe(1)
    expect(text).toContain("https://example.com/a")
  })

  it("shows actor tags without writing on load", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: ["Hidden Actor Tag"],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponent()
    await flushPromises()

    expect(wrapper.text()).toContain("Alpha Star")
    expect(wrapper.text()).toContain("Hidden Actor Tag")
    expect(wrapper.text()).not.toContain("common.add")
    expect(patchActorUserTags).not.toHaveBeenCalled()
  })

  it("filters the actor library by the clicked profile tag without writing", async () => {
    getActorProfile.mockResolvedValue({ name: "Alpha Star", summary: "Bio", userTags: ["A & B"] })
    const wrapper = await mountComponent()
    await flushPromises()
    await wrapper.get('button[aria-label="actors.ariaFilterActorTag"]').trigger("click")
    expect(routerPush).toHaveBeenCalledWith({ name: "actors", query: { actorTag: "A & B" } })
    expect(editCuration).not.toHaveBeenCalled()
  })

  it("removes one tag from the current revision, preserving newer tags without navigating", async () => {
    getActorProfile.mockResolvedValue({ name: "Alpha Star", summary: "Bio", userTags: ["Old"] })
    curationHistory.mockResolvedValue({ head: 5, current: { tags: ["Old", "New"] } })
    const wrapper = await mountComponent()
    await flushPromises()
    await wrapper.get('button[aria-label="detailPanel.ariaRemoveMyTag"]').trigger("click")
    await flushPromises()
    expect(editCuration).toHaveBeenCalledWith({ name: "Alpha Star", head: 5, tags: ["New"] })
    expect(wrapper.text()).toContain("New")
    expect(wrapper.text()).not.toContain("Old")
    expect(routerPush).not.toHaveBeenCalled()
  })

  it("keeps the profile tag if a conflicting write prevents removal", async () => {
    getActorProfile.mockResolvedValue({ name: "Alpha Star", summary: "Bio", userTags: ["Keep"] })
    curationHistory.mockResolvedValue({ head: 5, current: { tags: ["Keep"] } })
    editCuration.mockRejectedValue(new Error("conflict"))
    const wrapper = await mountComponent()
    await flushPromises()
    await wrapper.get('button[aria-label="detailPanel.ariaRemoveMyTag"]').trigger("click")
    await flushPromises()
    expect(wrapper.text()).toContain("Keep")
    expect(pushAppToastMock).toHaveBeenCalledWith("actors.tagsSaveError", { variant: "destructive" })
  })

  it("can hide the legacy clear-filter action on actor-owned pages", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "Bio",
      avatarUrl: "https://example.com/avatar.jpg",
    })

    const wrapper = await mountComponentWithProps({ showClearFilter: false })
    await flushPromises()

    expect(wrapper.text()).not.toContain("library.clearActorFilter")
  })

  it("persists a notification when automatic actor scraping completes", async () => {
    getActorProfile
      .mockResolvedValueOnce({
        name: "Alpha Star",
        externalLinks: [],
        userTags: [],
        summary: "",
        avatarUrl: "",
      })
      .mockResolvedValueOnce({
        name: "Alpha Star",
        externalLinks: [],
        userTags: [],
        summary: "Bio",
        avatarUrl: "https://example.com/avatar.jpg",
      })
    scrapeActorProfile.mockResolvedValue({ taskId: "actor-task-1" })
    getTaskStatus.mockResolvedValue({
      taskId: "actor-task-1",
      type: "scrape.actor",
      status: "completed",
      message: "done",
    })

    await mountComponent()
    await flushPromises()

    expect(pushAppToastMock).toHaveBeenCalledWith(
      "library.actorAutoScrapeToastDone",
      expect.objectContaining({
        variant: "success",
        durationMs: 4000,
        notification: expect.objectContaining({
          type: "scrape",
          title: "notificationCenter.titles.scrapeDone",
          source: { route: "/actors?actorsQ=Alpha%20Star" },
        }),
      }),
    )
  })

  it("persists a notification when automatic actor scraping fails", async () => {
    getActorProfile.mockResolvedValue({
      name: "Alpha Star",
      externalLinks: [],
      userTags: [],
      summary: "",
      avatarUrl: "",
    })
    scrapeActorProfile.mockResolvedValue({ taskId: "actor-task-1" })
    getTaskStatus.mockResolvedValue({
      taskId: "actor-task-1",
      type: "scrape.actor",
      status: "failed",
      errorMessage: "network unavailable",
    })

    await mountComponent()
    await flushPromises()

    expect(pushAppToastMock).toHaveBeenCalledWith(
      "library.actorAutoScrapeToastFail",
      expect.objectContaining({
        variant: "destructive",
        durationMs: 6000,
        notification: expect.objectContaining({
          type: "scrape",
          title: "notificationCenter.titles.scrapeFailed",
          source: { route: "/actors?actorsQ=Alpha%20Star" },
        }),
      }),
    )
  })
})
