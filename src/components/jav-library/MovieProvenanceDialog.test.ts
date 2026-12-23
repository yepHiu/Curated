import { mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createI18n } from "vue-i18n"
import zhCN from "@/locales/zh-CN.json"
import MovieProvenanceDialog from "./MovieProvenanceDialog.vue"
import type { Movie } from "@/domain/movie/types"

const setMovieFieldProtection = vi.fn()

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    setMovieFieldProtection,
  }),
}))

const i18n = createI18n({
  legacy: false,
  locale: "zh-CN",
  messages: { "zh-CN": zhCN },
})

const sampleMovie: Movie = {
  id: "m-1",
  title: "Sample",
  code: "ABC-001",
  studio: "Studio",
  actors: ["Actor A"],
  tags: ["Drama"],
  userTags: [],
  runtimeMinutes: 120,
  rating: 4.5,
  summary: "Sum",
  isFavorite: false,
  addedAt: "2026-12-21T00:00:00Z",
  location: "/media/ABC-001.mp4",
  resolution: "1080p",
  year: 2026,
  tone: "",
  coverClass: "",
  fieldProvenance: [
    { fieldName: "title", sourceKind: "manual", protected: true, valueCleared: false, revision: 2 },
    { fieldName: "studio", sourceKind: "scraper", sourceDetail: "mocksrc", protected: false, valueCleared: false, revision: 1 },
  ],
}

describe("MovieProvenanceDialog", () => {
  beforeEach(() => {
    setMovieFieldProtection.mockReset()
  })

  it("renders all 9 tracked scraped metadata fields and triggers confirm/unlock/clear", async () => {
    setMovieFieldProtection.mockResolvedValue({ ...sampleMovie })
    const wrapper = mount(MovieProvenanceDialog, {
      props: { open: true, movie: sampleMovie },
      global: {
        plugins: [i18n],
        stubs: {
          Dialog: { template: "<div><slot /></div>" },
          DialogContent: { template: "<div><slot /></div>" },
          DialogHeader: { template: "<div><slot /></div>" },
          DialogTitle: { template: "<div><slot /></div>" },
          DialogDescription: { template: "<div><slot /></div>" },
        },
      },
    })

    const rows = wrapper.findAll("[data-provenance-field]")
    expect(rows).toHaveLength(9)

    const studioRow = wrapper.find("[data-provenance-field='studio']")
    await studioRow.findAll("button")[0]!.trigger("click")
    expect(setMovieFieldProtection).toHaveBeenCalledWith("m-1", {
      fieldName: "studio",
      action: "confirm",
    })

    const titleRow = wrapper.find("[data-provenance-field='title']")
    await titleRow.findAll("button")[0]!.trigger("click")
    expect(setMovieFieldProtection).toHaveBeenCalledWith("m-1", {
      fieldName: "title",
      action: "unlock",
    })
  })
})
