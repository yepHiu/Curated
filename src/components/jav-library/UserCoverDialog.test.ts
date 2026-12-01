import { flushPromises, mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import { ref } from "vue"
import UserCoverDialog from "./UserCoverDialog.vue"
import type { Movie } from "@/domain/movie/types"

const listCuratedFramesPage = vi.hoisted(() => vi.fn())

vi.mock("@/lib/curated-frames/db", () => ({
  listCuratedFramesPage,
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    previewMovieUserCover: vi.fn(),
    setMovieUserCover: vi.fn(),
    restoreMovieUserCover: vi.fn(),
  }),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
    locale: ref("zh-CN"),
  }),
}))

/** 构造打开封面对话框所需的最小作品。 */
function movie(): Movie {
  return {
    id: "fc2-1",
    title: "FC2",
    code: "FC2-1",
    studio: "",
    actors: [],
    tags: [],
    userTags: [],
    runtimeMinutes: 0,
    rating: 0,
    summary: "",
    isFavorite: false,
    addedAt: "2026-12-01",
    location: "",
    resolution: "",
    year: 2026,
    tone: "",
    coverClass: "",
  }
}

describe("UserCoverDialog", () => {
  it("tells the user to capture frames when the title has none", async () => {
    listCuratedFramesPage.mockResolvedValue({ items: [], total: 0, limit: 100, offset: 0 })
    const wrapper = mount(UserCoverDialog, { props: { movie: movie(), open: true }, attachTo: document.body })
    await flushPromises()
    expect(document.body.textContent).toContain("userCover.empty")
    wrapper.unmount()
  })
})
