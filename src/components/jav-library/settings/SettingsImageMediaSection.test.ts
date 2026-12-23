import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"
import SettingsImageMediaSection from "./SettingsImageMediaSection.vue"

const local = ref(true)
const hasComicPaths = ref(false)
const hasPhotoPaths = ref(false)
const actions = {
  refresh: vi.fn(), setAutoWatch: vi.fn(), setReader: vi.fn(), setDiskLimit: vi.fn(), cacheStatus: vi.fn(),
}
vi.mock("vue-i18n", () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock("@/composables/use-server-local-access", () => ({ useServerLocalAccess: () => ({ isServerLocal: local }) }))
vi.mock("@/services/image-settings-service", () => ({ useImageSettingsService: () => actions }))
vi.mock("@/services/comic-library-service", () => ({ useComicLibraryService: () => ({
  hasComicPaths, autoComicLibraryWatch: ref(true), comicCache: ref({ maxBytes: 2 * 1024 ** 3 }),
  comicReader: ref({ mode: "page", direction: "rtl", fit: "contain" }),
}) }))
vi.mock("@/services/photo-library-service", () => ({ usePhotoLibraryService: () => ({
  hasPhotoPaths, autoPhotoLibraryWatch: ref(true), photoViewer: ref({ mode: "page", direction: "ltr", fit: "contain" }),
}) }))

beforeEach(() => {
  vi.resetAllMocks()
  local.value = true
  hasComicPaths.value = false
  hasPhotoPaths.value = false
  actions.cacheStatus.mockResolvedValue({ disk: { usedBytes: 1234 }, memory: { usedBytes: 1024 } })
})

function render() {
  return mount(SettingsImageMediaSection, { global: { stubs: {
    SettingsHint: { template: "<span><slot /></span>" }, SettingsScopeBadge: true,
  } } })
}

describe("shared image media settings", () => {
  it.each([[true, false, false], [false, true, true]])("hides local controls when inaccessible or empty", async (isLocal, comic, photo) => {
    local.value = isLocal
    hasComicPaths.value = comic
    hasPhotoPaths.value = photo
    const wrapper = render()
    await flushPromises()
    expect(actions.refresh).toHaveBeenCalledOnce()
    expect(actions.cacheStatus).not.toHaveBeenCalled()
    expect(wrapper.find("[data-image-settings]").exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([[false, true], [true, false], [true, true]])("shows one expanded group with a disk limit only for disk-backed media", async (comic, photo) => {
    hasComicPaths.value = comic
    hasPhotoPaths.value = photo
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll("[data-image-settings]")).toHaveLength(1)
    expect(wrapper.find("details").exists()).toBe(false)
    for (const field of ["mode", "fit", "direction"]) {
      expect(wrapper.findAll("[data-image-field=" + field + "]")).toHaveLength(1)
    }
    expect(wrapper.find("[data-image-field=limit]").exists()).toBe(comic)
    expect(actions.setReader).not.toHaveBeenCalled()
    await wrapper.get("[data-image-watch]").trigger("click")
    await flushPromises()
    expect(actions.setAutoWatch).toHaveBeenCalledWith(false)
    await wrapper.get("[data-image-cleanup]").trigger("click")
    await flushPromises()
    expect(actions.cacheStatus.mock.calls).toEqual([[false], [true]])
    wrapper.unmount()
  })

  it("reports failed writes and re-enables controls", async () => {
    hasPhotoPaths.value = true
    actions.setAutoWatch.mockRejectedValueOnce(new Error("Save failed"))
    actions.cacheStatus.mockRejectedValueOnce(new Error("Status failed"))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain("Status failed")
    await wrapper.get("[data-image-watch]").trigger("click")
    await flushPromises()
    expect(wrapper.text()).toContain("Save failed")
    expect(wrapper.get("[data-image-watch]").attributes("disabled")).toBeUndefined()
    wrapper.unmount()
  })
})
