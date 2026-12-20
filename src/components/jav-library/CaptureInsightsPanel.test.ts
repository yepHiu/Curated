import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { describe, expect, it, vi } from "vitest"
import CaptureInsightsPanel from "./CaptureInsightsPanel.vue"
import { isCaptureInsights } from "@/api/guards"

const service = vi.hoisted(() => ({ getCaptureInsights: vi.fn(), setCaptureRecommendations: vi.fn() }))
vi.mock("@/services/library-service", () => ({ useLibraryService: () => service }))
vi.mock("vue-i18n", () => ({ useI18n: () => ({ locale: ref("en"), t: (key: string) => key }) }))
const row = { name: "Sample", movies: 1, frames: 30, positions: 2, days: 1, watched: 1, covered: 1 }
const report = { total: row, movies: [row], actors: [], tags: [], enabled: false, canEdit: true }
function render() {
  return mount(CaptureInsightsPanel, { props: { range: "30d", timezone: "UTC" } })
}

describe("capture insights", () => {
  it("validates bounded reports", () => {
    expect(isCaptureInsights(report)).toBe(true)
    expect(isCaptureInsights({ ...report, actors: Array(26).fill(row) })).toBe(false)
    expect(isCaptureInsights({ ...report, tags: [{ ...row, positions: -1 }] })).toBe(false)
  })
  it("ignores stale ranges and keeps a rejected switch off", async () => {
    let resolve!: (value: unknown) => void
    service.getCaptureInsights.mockImplementationOnce(() => new Promise(done => { resolve = done })).mockResolvedValueOnce(report)
    const wrapper = render()
    await wrapper.setProps({ range: "90d" })
    await flushPromises()
    resolve({ ...report, movies: [] })
    await flushPromises()
    expect(wrapper.text()).toContain("Sample")
    service.setCaptureRecommendations.mockRejectedValueOnce(new Error("offline"))
    const toggle = wrapper.get('[role="switch"]')
    await toggle.trigger("click")
    await flushPromises()
    expect(wrapper.text()).toContain("captures.saveError")
    expect(toggle.attributes("aria-checked")).toBe("false")
    service.setCaptureRecommendations.mockResolvedValueOnce({ enabled: true })
    await toggle.trigger("click")
    await flushPromises()
    expect(toggle.attributes("aria-checked")).toBe("true")
    wrapper.unmount()
  })
  it("disables editing remotely and handles empty results", async () => {
    service.getCaptureInsights.mockResolvedValueOnce({ ...report, total: { ...row, frames: 0 }, canEdit: false })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain("captures.empty")
    expect(wrapper.get('[role="switch"]').attributes("disabled")).toBeDefined()
    wrapper.unmount()
  })
})
