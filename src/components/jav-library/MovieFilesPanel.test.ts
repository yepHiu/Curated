import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import { ref } from "vue"
import { createI18n } from "vue-i18n"
import MovieFilesPanel from "./MovieFilesPanel.vue"
import zhCN from "@/locales/zh-CN.json"
import en from "@/locales/en.json"
import ja from "@/locales/ja.json"
import type { Movie, MovieFile } from "@/domain/movie/types"

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    libraryPathStorageStatuses: ref([]),
    loadMovieDetail: vi.fn(),
    listTrashedMovieFiles: vi.fn(async () => ({ items: [], hasMore: false })),
    changeMovieFile: vi.fn(),
  }),
}))

vi.mock("@/composables/use-playback-host", () => ({
  usePlaybackHost: () => null,
}))

function makeMovie(files: MovieFile[]): Movie {
  return {
    id: "movie-1",
    code: "ABC-001",
    title: "Test movie",
    studio: "Studio",
    summary: "",
    actors: [],
    tags: [],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4,
    isFavorite: false,
    addedAt: "2026-01-01T00:00:00Z",
    location: files[0]?.location ?? "",
    resolution: "",
    year: 2026,
    tone: "",
    coverClass: "",
    files,
  }
}

function mountPanel(files: MovieFile[], locale = "zh-CN") {
  const i18n = createI18n({
    legacy: false,
    locale,
    messages: { "zh-CN": zhCN, en, ja },
  })
  return mount(MovieFilesPanel, {
    props: { movie: makeMovie(files) },
    global: { plugins: [i18n] },
  })
}

describe("MovieFilesPanel", () => {
  it("uses updated media file management title in all locales", () => {
    expect(zhCN.movieFiles.title).toBe("媒体文件管理")
    expect(en.movieFiles.title).toBe("Media file management")
    expect(ja.movieFiles.title).toBe("メディアファイル管理")
  })

  it("displays formatted resolution, file size (GB/MB/KB/B), and duration", () => {
    const wrapper = mountPanel([
      {
        id: "f-gb",
        location: "/media/ABC-001-CD1.mp4",
        fileName: "ABC-001-CD1.mp4",
        partIndex: 1,
        fileSize: 2 * 1024 ** 3,
        durationSec: 3723,
        resolution: "1920×1080",
      },
      {
        id: "f-mb",
        location: "/media/ABC-001-CD2.mp4",
        fileName: "ABC-001-CD2.mp4",
        partIndex: 2,
        fileSize: 25 * 1024 ** 2,
        durationSec: 125,
        resolution: "1280×720",
      },
      {
        id: "f-kb",
        location: "/media/ABC-001-CD3.mp4",
        fileName: "ABC-001-CD3.mp4",
        partIndex: 3,
        fileSize: 512 * 1024,
        durationSec: 0.4,
        resolution: "640×360",
      },
      {
        id: "f-b",
        location: "/media/ABC-001-CD4.mp4",
        fileName: "ABC-001-CD4.mp4",
        partIndex: 4,
        fileSize: 800,
        durationSec: 1,
        resolution: "320×240",
      },
    ])

    const rows = wrapper.findAll("[data-movie-file]")
    expect(rows).toHaveLength(4)
    expect(rows[0].text()).toContain("1920×1080 · 2 GB · 01:02:03")
    expect(rows[1].text()).toContain("1280×720 · 25 MB · 00:02:05")
    expect(rows[2].text()).toContain("640×360 · 512 KB · 00:00:01")
    expect(rows[3].text()).toContain("320×240 · 800 B · 00:00:01")
  })

  it("falls back to unknown labels when metadata fields are missing or zero", () => {
    const wrapper = mountPanel([
      {
        id: "f-empty",
        location: "/media/ABC-001.mp4",
        fileName: "ABC-001.mp4",
        partIndex: 0,
      },
      {
        id: "f-zero",
        location: "/media/ABC-001-CD2.mp4",
        fileName: "ABC-001-CD2.mp4",
        partIndex: 2,
        fileSize: 0,
        durationSec: 0,
        resolution: "",
      },
    ])

    const rows = wrapper.findAll("[data-movie-file]")
    expect(rows[0].text()).toContain("分辨率未知 · 大小未知 · 时长未知")
    expect(rows[1].text()).toContain("分辨率未知 · 大小未知 · 时长未知")
  })
})
