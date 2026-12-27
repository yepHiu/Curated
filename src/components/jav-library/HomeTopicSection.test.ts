import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import HomeTopicSection from "./HomeTopicSection.vue"

const mockLibrary = vi.hoisted(() => ({ getHomepageTopics: vi.fn() }))
vi.mock("@/services/library-service", () => ({ useLibraryService: () => mockLibrary }))
vi.mock("@/composables/use-tag-organization", () => ({
  useTagOrganization: () => ({ revision: ref(0) }),
}))
vi.mock("vue-router", () => ({ useRouter: () => ({ push: vi.fn() }) }))

beforeEach(() => {
  vi.clearAllMocks()
  i18n.global.locale.value = "zh-CN"
})

it("hides the topic section entirely when there are no topics", async () => {
  mockLibrary.getHomepageTopics.mockResolvedValue([])
  const wrapper = mount(HomeTopicSection, {
    global: { plugins: [i18n], stubs: { HomeSectionRow: true } },
  })
  await flushPromises()
  expect(wrapper.find("[data-home-topics]").exists()).toBe(false)
  expect(wrapper.emitted("loaded")).toEqual([[0]])
  wrapper.unmount()
})

it("renders topics without an AI organize button", async () => {
  mockLibrary.getHomepageTopics.mockResolvedValue([
    { topic: { id: "t1", name: "剧情", description: "", movieCount: 3, hidden: false }, movies: [] },
  ])
  const wrapper = mount(HomeTopicSection, {
    global: {
      plugins: [i18n],
      stubs: { HomeSectionRow: { props: ["title"], template: "<div data-row>{{ title }}<slot name='action' /></div>" } },
    },
  })
  await flushPromises()
  expect(wrapper.find("[data-home-topics]").exists()).toBe(true)
  expect(wrapper.text()).toContain("剧情")
  expect(wrapper.text()).not.toContain("AI 整理")
  wrapper.unmount()
})
