import { flushPromises, mount } from "@vue/test-utils"
import { computed } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"
import type { PhotoBook } from "@/domain/photo/types"
import PhotosView from "./PhotosView.vue"

function makePhoto(overrides: Partial<PhotoBook> = {}): PhotoBook {
  const id = overrides.id ?? "photo-1"
  return {
    id,
    title: `Photo ${id}`,
    tags: [],
    rating: null,
    isFavorite: false,
    pageCount: 12,
    currentPageIndex: 0,
    sourceFileName: `${id}.cbz`,
    location: `D:/Photos/${id}.cbz`,
    addedAt: "2026-07-01T00:00:00.000Z",
    updatedAt: "2026-07-01T00:00:00.000Z",
    ...overrides,
  }
}

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  route: {
    fullPath: "/photos",
    name: "photos",
    query: {},
  },
}))

const serviceState = vi.hoisted(() => ({
  photos: [] as PhotoBook[],
  loadError: null as string | null,
}))

const serviceMocks = vi.hoisted(() => ({
  refreshSettings: vi.fn(),
  reloadPhotosFromApi: vi.fn(),
  ensurePhotosLoaded: vi.fn(),
  patchPhoto: vi.fn(),
  replacePhotoTags: vi.fn(),
  deletePhoto: vi.fn(),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key,
  }),
}))

vi.mock("vue-router", () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({
    push: routerMocks.push,
    replace: routerMocks.replace,
  }),
}))

vi.mock("@/services/photo-library-service", () => ({
  usePhotoLibraryService: () => ({
    photos: computed(() => serviceState.photos),
    photosLoaded: computed(() => true),
    loadError: computed(() => serviceState.loadError),
    refreshSettings: serviceMocks.refreshSettings,
    reloadPhotosFromApi: serviceMocks.reloadPhotosFromApi,
    ensurePhotosLoaded: serviceMocks.ensurePhotosLoaded,
    patchPhoto: serviceMocks.patchPhoto,
    replacePhotoTags: serviceMocks.replacePhotoTags,
    deletePhoto: serviceMocks.deletePhoto,
  }),
}))

vi.mock("@/components/jav-library/photos/PhotoLibraryPage.vue", () => ({
  default: {
    name: "PhotoLibraryPage",
    props: ["photos", "activeSort", "batchMode", "batchSelectedIds"],
    emits: ["openDetails", "openViewer", "update:sort", "enterBatchMode", "exitBatchMode", "selectAllVisibleInBatch", "toggleBatchSelect"],
    template: `
      <section data-photo-library-page :data-active-sort="activeSort" :data-batch-mode="batchMode ? 'true' : 'false'" :data-selected="(batchSelectedIds || []).join(',')">
        <button data-enter-batch @click="$emit('enterBatchMode')" />
        <button data-select-all @click="$emit('selectAllVisibleInBatch')" />
        <button v-for="photo in photos" :key="'select-' + photo.id" :data-select-photo="photo.id" @click="$emit('toggleBatchSelect', { id: photo.id, shiftKey: $event.shiftKey })" />
        <article v-for="photo in photos" :key="photo.id" :data-photo-id="photo.id">{{ photo.title }}</article>
        <button data-sort-filename @click="$emit('update:sort', 'fileName')" />
        <button v-for="photo in photos" :key="'open-' + photo.id" :data-open-photo="photo.id" @click="$emit('openDetails', photo.id)" />
        <button v-for="photo in photos" :key="'view-' + photo.id" :data-view-photo="photo.id" @click="$emit('openViewer', photo.id, photo.currentPageIndex)" />
      </section>
    `,
  },
}))

vi.mock("@/composables/use-app-toast", () => ({ pushAppToast: vi.fn() }))
vi.mock("@/components/jav-library/MediaBatchActionBar.vue", () => ({
  default: {
    name: "MediaBatchActionBar",
    props: ["selectedCount", "operationBusy"],
    emits: ["addFavorite", "removeFavorite", "addTag", "deleteSelection"],
    template: `<div data-photo-batch-bar :data-selected-count="selectedCount"><button data-batch-favorite @click="$emit('addFavorite')" /><button data-batch-tag @click="$emit('addTag', 'batch-tag')" /><button data-batch-delete @click="$emit('deleteSelection')" /></div>`,
  },
}))

describe("PhotosView", () => {
  beforeEach(() => {
    routerMocks.push.mockReset()
    routerMocks.replace.mockReset()
    routerMocks.route.fullPath = "/photos"
    routerMocks.route.query = {}
    serviceState.photos = [
      makePhoto({ id: "photo-1", title: "Summer Frame", sourceFileName: "b.cbz" }),
      makePhoto({ id: "photo-2", title: "Night Portrait", sourceFileName: "a.cbz" }),
    ]
    serviceState.loadError = null
    serviceMocks.refreshSettings.mockReset()
    serviceMocks.refreshSettings.mockResolvedValue(undefined)
    serviceMocks.reloadPhotosFromApi.mockReset()
    serviceMocks.reloadPhotosFromApi.mockResolvedValue(undefined)
    serviceMocks.ensurePhotosLoaded.mockReset()
    serviceMocks.ensurePhotosLoaded.mockResolvedValue(undefined)
    serviceMocks.patchPhoto.mockReset()
    serviceMocks.patchPhoto.mockResolvedValue(undefined)
    serviceMocks.replacePhotoTags.mockReset()
    serviceMocks.replacePhotoTags.mockResolvedValue(undefined)
    serviceMocks.deletePhoto.mockReset()
    serviceMocks.deletePhoto.mockResolvedValue(undefined)
  })

  it("selects visible photos and applies favorite, tag and delete operations", async () => {
    const wrapper = mount(PhotosView)
    await flushPromises()
    await wrapper.get("[data-enter-batch]").trigger("click")
    await wrapper.get("[data-select-all]").trigger("click")
    expect(wrapper.get("[data-photo-batch-bar]").attributes("data-selected-count")).toBe("2")
    await wrapper.get("[data-batch-favorite]").trigger("click")
    await flushPromises()
    expect(serviceMocks.patchPhoto).toHaveBeenCalledWith("photo-1", { favorite: true })
    expect(serviceMocks.patchPhoto).toHaveBeenCalledWith("photo-2", { favorite: true })
    await wrapper.get("[data-batch-tag]").trigger("click")
    await flushPromises()
    expect(serviceMocks.replacePhotoTags).toHaveBeenCalledWith("photo-1", ["batch-tag"])
    expect(serviceMocks.replacePhotoTags).toHaveBeenCalledWith("photo-2", ["batch-tag"])
    await wrapper.get("[data-batch-delete]").trigger("click")
    await flushPromises()
    expect(serviceMocks.deletePhoto).toHaveBeenCalledWith("photo-1")
    expect(serviceMocks.deletePhoto).toHaveBeenCalledWith("photo-2")
    expect(wrapper.get("[data-photo-library-page]").attributes("data-batch-mode")).toBe("false")
  })

  it("keeps failed deletes selected for retry", async () => {
    serviceMocks.deletePhoto.mockImplementation(async (id: string) => {
      if (id === "photo-2") throw new Error("delete failed")
    })
    const wrapper = mount(PhotosView)
    await flushPromises()
    await wrapper.get("[data-enter-batch]").trigger("click")
    await wrapper.get("[data-select-all]").trigger("click")
    await wrapper.get("[data-batch-delete]").trigger("click")
    await flushPromises()
    expect(wrapper.get("[data-photo-library-page]").attributes("data-batch-mode")).toBe("true")
    expect(wrapper.get("[data-photo-library-page]").attributes("data-selected")).toBe("photo-2")
  })

  it("hydrates the photo wall through ensurePhotosLoaded instead of forcing a reload", async () => {
    const wrapper = mount(PhotosView)
    await flushPromises()

    expect(serviceMocks.ensurePhotosLoaded).toHaveBeenCalled()
    expect(serviceMocks.refreshSettings).not.toHaveBeenCalled()
    expect(serviceMocks.reloadPhotosFromApi).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain("Summer Frame")
    expect(wrapper.text()).toContain("Night Portrait")
  })

  it("filters by shell query and sorts by filename query", async () => {
    routerMocks.route.query = { q: "night", sort: "fileName" }
    const wrapper = mount(PhotosView)
    await flushPromises()

    expect(wrapper.text()).not.toContain("Summer Frame")
    expect(wrapper.text()).toContain("Night Portrait")
    expect(wrapper.get("[data-photo-library-page]").attributes("data-active-sort")).toBe("fileName")
  })

  it("updates the sort query and opens photo detail/viewer routes", async () => {
    const wrapper = mount(PhotosView)
    await flushPromises()

    await wrapper.get("[data-sort-filename]").trigger("click")
    await wrapper.get('[data-open-photo="photo-1"]').trigger("click")
    await wrapper.get('[data-view-photo="photo-1"]').trigger("click")

    expect(routerMocks.replace).toHaveBeenCalledWith({
      name: "photos",
      query: {
        sort: "fileName",
      },
    })
    expect(routerMocks.push).toHaveBeenNthCalledWith(1, {
      name: "photo-detail",
      params: { id: "photo-1" },
    })
    expect(routerMocks.push).toHaveBeenNthCalledWith(2, {
      name: "photo-viewer",
      params: { id: "photo-1", pageIndex: "0" },
      query: { returnTo: "/photos" },
    })
  })
})
