import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import { HttpClientError } from "@/api/http-client"
import SettingsMovieMaintenance from "./SettingsMovieMaintenance.vue"

const repair = vi.hoisted(() => vi.fn())
vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({ repairMovieDirectory: repair }),
}))

afterEach(() => { repair.mockReset() })

it("requires a preview for the selected root and discards a stale confirmation", async () => {
  i18n.global.locale.value = "zh-CN"
  repair.mockResolvedValueOnce({
    previewId: "preview-a",
    items: [
      { source: "DEMO-123.mp4", target: "DEMO-123/DEMO-123 (2).mp4", status: "ready" },
      { source: "DEMO-124", status: "relink", images: 3 },
      { source: "unknown.mp4", status: "unknown" },
    ],
  }).mockRejectedValueOnce(new HttpClientError(409))
  const wrapper = mount(SettingsMovieMaintenance, {
    props: { paths: [{ id: "a", path: "/movies", title: "Movies" }], supported: true },
    attachTo: document.body,
    global: { plugins: [i18n] },
  })
  try {
    const button = (text: string) => Array.from(document.querySelectorAll("button"))
      .find((el) => el.textContent?.trim() === text)
    expect(repair).not.toHaveBeenCalled()
    button("预览修复")!.click()
    await flushPromises()
    expect(repair).toHaveBeenCalledExactlyOnceWith("a", undefined)
    expect(document.body.textContent).toContain("DEMO-123/DEMO-123 (2).mp4")
    expect(document.body.textContent).toContain("更新 3 条图片引用")
    button("确认修复")!.click()
    await flushPromises()
    expect(repair).toHaveBeenLastCalledWith("a", "preview-a")
    expect(wrapper.get("[role=alert]").text()).toContain("重新预览")
    expect(button("确认修复")).toBeUndefined()
  } finally {
    wrapper.unmount()
  }
})
