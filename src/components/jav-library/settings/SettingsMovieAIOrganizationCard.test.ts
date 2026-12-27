import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import SettingsMovieAIOrganizationCard from "./SettingsMovieAIOrganizationCard.vue"

const mockState = vi.hoisted(() => ({
  stats: null as { total: number; organized: number; unorganized: number; outdated: number; unresolved: number; needsAttention: number } | null,
  statsLoading: false,
  statsError: false,
  active: undefined as { id: string; status: string; stage: string; total: number; processed: number } | undefined,
  refreshStats: vi.fn(),
  refresh: vi.fn(),
  openAll: vi.fn(),
}))

vi.mock("@/composables/use-tag-organization", () => ({
  useTagOrganization: () => ({
    stats: ref(mockState.stats),
    statsLoading: ref(mockState.statsLoading),
    statsError: ref(mockState.statsError),
    active: ref(mockState.active),
    refreshStats: mockState.refreshStats,
    refresh: mockState.refresh,
    openAll: mockState.openAll,
  }),
  organizationProgressText: (j: { processed: number; total: number }) => `${j.processed}/${j.total}`,
  organizationProgressValue: (j: { processed: number; total: number }) => j.total ? j.processed * 100 / j.total : 0,
}))

beforeEach(() => {
  vi.clearAllMocks()
  i18n.global.locale.value = "zh-CN"
  mockState.stats = { total: 10, organized: 6, unorganized: 2, outdated: 1, unresolved: 0, needsAttention: 1 }
  mockState.statsLoading = false
  mockState.statsError = false
  mockState.active = undefined
})

it("renders movie AI organization counts and opens the organization dialog", async () => {
  const wrapper = mount(SettingsMovieAIOrganizationCard, {
    global: {
      plugins: [i18n],
      stubs: { RouterLink: { props: ["to"], template: "<a :href='to'><slot /></a>" }, SettingsHint: { template: "<div><slot /></div>" } },
    },
  })
  await flushPromises()
  expect(mockState.refreshStats).toHaveBeenCalledOnce()
  expect(mockState.refresh).toHaveBeenCalledOnce()
  expect(wrapper.get("[data-movie-ai-count='organized']").text()).toBe("6")
  expect(wrapper.get("[data-movie-ai-count='unorganized']").text()).toBe("2")
  expect(wrapper.get("[data-movie-ai-count='outdated']").text()).toBe("1")
  expect(wrapper.get("[data-movie-ai-count='needsAttention']").text()).toBe("1")
  await wrapper.get("[data-open-movie-ai-organization]").trigger("click")
  expect(mockState.openAll).toHaveBeenCalledOnce()
  wrapper.unmount()
})
