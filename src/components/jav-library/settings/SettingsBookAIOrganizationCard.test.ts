import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import SettingsBookAIOrganizationCard from "./SettingsBookAIOrganizationCard.vue"

const mockState = vi.hoisted(() => ({
  stats: null as { total: number; organized: number; unorganized: number; needsAttention: number } | null,
  statsLoading: false,
  statsError: false,
  active: undefined as { id: string; processed: number; total: number } | undefined,
  refreshStats: vi.fn(),
  refreshJobs: vi.fn(),
  openDialog: vi.fn(),
}))

vi.mock("@/composables/use-book-organization", () => ({
  useBookOrganization: () => ({
    stats: ref(mockState.stats),
    statsLoading: ref(mockState.statsLoading),
    statsError: ref(mockState.statsError),
    active: ref(mockState.active),
    refreshStats: mockState.refreshStats,
    refreshJobs: mockState.refreshJobs,
    openDialog: mockState.openDialog,
  }),
  bookOrganizationProgressValue: (j: { processed: number; total: number }) => j.total ? j.processed * 100 / j.total : 0,
}))

beforeEach(() => {
  vi.clearAllMocks()
  i18n.global.locale.value = "zh-CN"
  mockState.stats = { total: 12, organized: 7, unorganized: 4, needsAttention: 1 }
  mockState.statsLoading = false
  mockState.statsError = false
  mockState.active = undefined
})

it.each(["comic", "photo"] as const)("renders %s counts without pending review and opens the dialog", async kind => {
  const wrapper = mount(SettingsBookAIOrganizationCard, {
    props: { kind },
    global: {
      plugins: [i18n],
      stubs: {
        RouterLink: { props: ["to"], template: "<a :href='to'><slot /></a>" },
        SettingsHint: { template: "<div><slot /></div>" },
        BookOrganizationDialog: { props: ["kind"], template: "<div :data-stub-dialog='kind' />" },
      },
    },
  })
  await flushPromises()
  expect(mockState.refreshStats).toHaveBeenCalledOnce()
  expect(mockState.refreshJobs).toHaveBeenCalledOnce()
  expect(wrapper.get("[data-book-ai-count='organized']").text()).toBe("7")
  expect(wrapper.get("[data-book-ai-count='unorganized']").text()).toBe("4")
  expect(wrapper.get("[data-book-ai-count='needsAttention']").text()).toBe("1")
  expect(wrapper.text()).not.toContain("待确认")
  await wrapper.get(`[data-open-book-ai-organization='${kind}']`).trigger("click")
  expect(mockState.openDialog).toHaveBeenCalledOnce()
  wrapper.unmount()
})
