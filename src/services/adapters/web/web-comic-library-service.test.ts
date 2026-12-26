import { beforeEach, describe, expect, it, vi } from "vitest"
import type {
  ComicBookDetailDTO,
  ComicBookListItemDTO,
  ComicBooksPageDTO,
  ComicReadingPreferencesDTO,
  ComicReadingProgressDTO,
  SettingsDTO,
} from "@/api/types"

const comicApiMocks = vi.hoisted(() => ({
  getSettings: vi.fn(),
  patchComicSettings: vi.fn(),
  listComicLibraryPaths: vi.fn(),
  checkComicLibraryPathStorageStatus: vi.fn(),
  addComicLibraryPath: vi.fn(),
  updateComicLibraryPathTitle: vi.fn(),
  deleteComicLibraryPath: vi.fn(),
  startComicScan: vi.fn(),
  importComics: vi.fn(),
  listComics: vi.fn(),
  getComic: vi.fn(),
  patchComic: vi.fn(),
  deleteComic: vi.fn(),
  revealComicSource: vi.fn(),
  listComicPages: vi.fn(),
  getComicProgress: vi.fn(),
  putComicProgress: vi.fn(),
  deleteComicProgress: vi.fn(),
  getComicPreferences: vi.fn(),
  putComicPreferences: vi.fn(),
  getComicComment: vi.fn(),
  putComicComment: vi.fn(),
  getComicCacheStatus: vi.fn(),
  cleanupComicCache: vi.fn(),
}))

const movieApiMocks = vi.hoisted(() => ({
  listMovies: vi.fn(),
  patchMovie: vi.fn(),
  getMovie: vi.fn(),
}))

vi.mock("@/api/comic-endpoints", () => ({
  comicApi: comicApiMocks,
}))

vi.mock("@/api/endpoints", () => ({
  api: movieApiMocks,
}))

function comicListItem(id: string, overrides: Partial<ComicBookListItemDTO> = {}): ComicBookListItemDTO {
  return {
    id,
    title: `Comic ${id}`,
    tags: ["author:manual"],
    rating: null,
    isFavorite: false,
    readStatus: "unread",
    pageCount: 3,
    currentPageIndex: 0,
    coverUrl: `/api/library/comics/books/${id}/pages/0/thumbnail`,
    sourceFileName: `${id}.cbz`,
    location: `D:/Comics/${id}.cbz`,
    addedAt: "2026-06-28T00:00:00Z",
    updatedAt: "2026-06-28T00:00:00Z",
    ...overrides,
  }
}

function comicDetail(id: string, overrides: Partial<ComicBookDetailDTO> = {}): ComicBookDetailDTO {
  return {
    ...comicListItem(id),
    pages: [
      {
        comicId: id,
        index: 0,
        entryPath: "001.jpg",
        fileName: "001.jpg",
        imageExt: ".jpg",
        imageUrl: `/api/library/comics/books/${id}/pages/0/image`,
        thumbUrl: `/api/library/comics/books/${id}/pages/0/thumbnail`,
      },
    ],
    ...overrides,
  }
}

function comicsPage(items: ComicBookListItemDTO[]): ComicBooksPageDTO {
  return {
    items,
    total: items.length,
    limit: 500,
    offset: 0,
  }
}

function settingsDto(overrides: Partial<SettingsDTO> = {}): SettingsDTO {
  return {
    libraryPaths: [],
    backupDirectory: "",
    comicLibraryEnabled: true,
    autoComicLibraryWatch: true,
    comicLibraryPaths: [
      {
        id: "comic-path-1",
        path: "D:/Comics",
        title: "Comics",
        firstLibraryScanPending: false,
      },
    ],
    defaultComicImportLibraryPathId: "comic-path-1",
    comicReader: {
      mode: "page",
      fit: "contain",
      direction: "rtl",
    },
    comicCache: {
      maxBytes: 2 * 1024 * 1024 * 1024,
    },
    photoLibraryEnabled: false,
    autoPhotoLibraryWatch: true,
    photoLibraryPaths: [],
    photoViewer: {
      mode: "page",
      fit: "contain",
      direction: "ltr",
    },
    photoCache: {
      maxBytes: 5 * 1024 * 1024 * 1024,
    },
    player: {
      hardwareDecode: true,
      nativePlayerEnabled: false,
      streamPushEnabled: true,
      preferNativePlayer: false,
      seekForwardStepSec: 10,
      seekBackwardStepSec: 10,
    },
    organizeLibrary: true,
    autoLibraryWatch: true,
    autoActorProfileScrape: false,
    autoDownloadUpdates: false,
    launchAtLogin: false,
    launchAtLoginSupported: false,
    lanEnabled: false,
    lanListening: false,
    lanAccessUrls: [],
    curatedFrameExportFormat: "jpg",
    curatedFrameExportMode: "raw",
    metadataMovieProvider: "",
    metadataMovieProviders: [],
    metadataMovieProviderChain: [],
    proxy: { enabled: false },
    aiProvider: { kind: "openai-compatible", baseUrl: "", model: "" },
    backendLog: {
      logDir: "",
      logLevel: "info",
    },
    ...overrides,
  }
}

beforeEach(() => {
  vi.resetModules()
  for (const mock of Object.values(comicApiMocks)) {
    mock.mockReset()
  }
  for (const mock of Object.values(movieApiMocks)) {
    mock.mockReset()
  }
})

describe("webComicLibraryService", () => {
  it("loads comics through comic endpoints and never calls movie endpoints", async () => {
    comicApiMocks.listComics.mockResolvedValueOnce(comicsPage([comicListItem("comic-1")]))

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.reloadComicsFromApi({ q: "manual" })

    expect(comicApiMocks.listComics).toHaveBeenCalledWith(
      expect.objectContaining({
        q: "manual",
        limit: 500,
        offset: 0,
      }),
    )
    expect(webComicLibraryService.comics.value.map((comic) => comic.id)).toEqual(["comic-1"])
    expect(movieApiMocks.listMovies).not.toHaveBeenCalled()
    expect(movieApiMocks.getMovie).not.toHaveBeenCalled()
    expect(movieApiMocks.patchMovie).not.toHaveBeenCalled()
  })

  it("patches comic metadata through the comic patch endpoint and updates the cache", async () => {
    comicApiMocks.listComics.mockResolvedValueOnce(comicsPage([comicListItem("comic-1")]))
    comicApiMocks.patchComic.mockResolvedValueOnce(
      comicDetail("comic-1", {
        title: "Patched title",
        tags: ["author:manual", "favorite"],
        rating: 4.5,
        isFavorite: true,
      }),
    )

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.reloadComicsFromApi()
    const updated = await webComicLibraryService.patchComic(" comic-1 ", {
      title: "Patched title",
      tags: ["author:manual", "favorite"],
      favorite: true,
      rating: 4.5,
    })

    expect(comicApiMocks.patchComic).toHaveBeenCalledWith("comic-1", {
      title: "Patched title",
      tags: ["author:manual", "favorite"],
      favorite: true,
      ratingSet: true,
      rating: 4.5,
    })
    expect(updated?.title).toBe("Patched title")
    expect(webComicLibraryService.getComicById("comic-1")?.isFavorite).toBe(true)
    expect(movieApiMocks.patchMovie).not.toHaveBeenCalled()
  })

  it("clears a comic rating by sending ratingSet and ratingClear together", async () => {
    // Go 仓储只有 ratingSet 时才处理 user_rating，清除必须同时带上。
    comicApiMocks.listComics.mockResolvedValueOnce(comicsPage([comicListItem("comic-1")]))
    comicApiMocks.patchComic.mockResolvedValueOnce(
      comicDetail("comic-1", { rating: undefined }),
    )
    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.reloadComicsFromApi()
    await webComicLibraryService.patchComic("comic-1", { rating: null })
    expect(comicApiMocks.patchComic).toHaveBeenCalledWith("comic-1", {
      ratingSet: true,
      ratingClear: true,
    })
  })

  it("reads detail after the final queued turn even if the preceding save fails", async () => {
    const { webComicLibraryService: service } = await import("./web-comic-library-service")
    let rejectFirst!: (error: Error) => void
    comicApiMocks.putComicProgress
      .mockImplementationOnce(() => new Promise((_, reject) => { rejectFirst = reject }))
      .mockResolvedValueOnce({ comicId: "book", pageIndex: 2, completed: true })
    comicApiMocks.getComic.mockResolvedValueOnce(comicDetail("book", { currentPageIndex: 2 }))
    const first = service.saveComicProgress("book", 1, false)
    const last = service.saveComicProgress("book", 2, true)
    const detail = service.loadComicDetail("book")
    expect(comicApiMocks.putComicProgress).toHaveBeenCalledTimes(1)
    expect(comicApiMocks.getComic).not.toHaveBeenCalled()
    rejectFirst(new Error("offline"))
    await expect(first).rejects.toThrow("offline")
    await last
    expect((await detail)?.currentPageIndex).toBe(2)
    expect(comicApiMocks.putComicProgress.mock.invocationCallOrder[1]).toBeLessThan(comicApiMocks.getComic.mock.invocationCallOrder[0]!)
  })

  it("syncs progress and reading preferences through comic book subresource endpoints", async () => {
    const progress: ComicReadingProgressDTO = {
      comicId: "comic-1",
      pageIndex: 2,
      completed: false,
      updatedAt: "2026-06-28T00:00:00Z",
    }
    const prefs: ComicReadingPreferencesDTO = {
      comicId: "comic-1",
      mode: "scroll",
      fit: "width",
      direction: "rtl",
      updatedAt: "2026-06-28T00:00:00Z",
    }
    comicApiMocks.putComicProgress.mockResolvedValueOnce(progress)
    comicApiMocks.putComicPreferences.mockResolvedValueOnce(prefs)

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await expect(webComicLibraryService.saveComicProgress(" comic-1 ", 2, false)).resolves.toEqual(progress)
    await expect(
      webComicLibraryService.saveComicPreferences(" comic-1 ", {
        mode: "scroll",
        fit: "width",
        direction: "rtl",
      }),
    ).resolves.toEqual(prefs)

    expect(comicApiMocks.putComicProgress).toHaveBeenCalledWith("comic-1", {
      pageIndex: 2,
      completed: false,
    })
    expect(comicApiMocks.putComicPreferences).toHaveBeenCalledWith("comic-1", {
      mode: "scroll",
      fit: "width",
      direction: "rtl",
    })
  })

  it("reads and saves comic comments through the comic book endpoint", async () => {
    comicApiMocks.getComicComment.mockResolvedValueOnce({ body: "note", updatedAt: "t" })
    comicApiMocks.putComicComment.mockResolvedValueOnce({ body: "saved", updatedAt: "t2" })
    const { webComicLibraryService } = await import("./web-comic-library-service")

    await expect(webComicLibraryService.getComicComment(" comic-1 ")).resolves.toEqual({
      body: "note",
      updatedAt: "t",
    })
    await expect(webComicLibraryService.putComicComment(" comic-1 ", { body: "saved" })).resolves.toEqual({
      body: "saved",
      updatedAt: "t2",
    })
    expect(comicApiMocks.getComicComment).toHaveBeenCalledWith("comic-1")
    expect(comicApiMocks.putComicComment).toHaveBeenCalledWith("comic-1", { body: "saved" })
  })

  it("loads comic settings through the comic settings facade", async () => {
    comicApiMocks.getSettings.mockResolvedValueOnce(settingsDto())

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.refreshSettings()

    expect(webComicLibraryService.comicLibraryEnabled.value).toBe(true)
    expect(webComicLibraryService.autoComicLibraryWatch.value).toBe(true)
    expect(webComicLibraryService.comicLibraryPaths.value).toEqual([
      {
        id: "comic-path-1",
        path: "D:/Comics",
        title: "Comics",
        firstLibraryScanPending: false,
      },
    ])
    expect(webComicLibraryService.defaultComicImportLibraryPathId.value).toBe("comic-path-1")
    expect(webComicLibraryService.comicReader.value.direction).toBe("rtl")
  })

  it("patches automatic comic library watch through the comic settings facade", async () => {
    comicApiMocks.patchComicSettings.mockResolvedValueOnce(
      settingsDto({ autoComicLibraryWatch: false }),
    )

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.setAutoComicLibraryWatch(false)

    expect(comicApiMocks.patchComicSettings).toHaveBeenCalledWith({
      autoComicLibraryWatch: false,
    })
    expect(webComicLibraryService.autoComicLibraryWatch.value).toBe(false)
    expect(movieApiMocks.listMovies).not.toHaveBeenCalled()
  })

  it("imports comics through the comic import endpoint", async () => {
    comicApiMocks.importComics.mockResolvedValueOnce({
      taskId: "comic-import-1",
      type: "import.comics",
      status: "running",
      createdAt: "2026-06-28T00:00:00Z",
      progress: 0,
    })
    const onUploadProgress = vi.fn()
    const file = new File(["cbz"], "Book One.cbz", { type: "application/vnd.comicbook+zip" })

    const { webComicLibraryService } = await import("./web-comic-library-service")
    const task = await webComicLibraryService.importComics([file], { onUploadProgress })

    expect(comicApiMocks.importComics).toHaveBeenCalledWith([file], { onUploadProgress })
    expect(task?.taskId).toBe("comic-import-1")
    expect(movieApiMocks.listMovies).not.toHaveBeenCalled()
    expect(movieApiMocks.getMovie).not.toHaveBeenCalled()
    expect(movieApiMocks.patchMovie).not.toHaveBeenCalled()
  })

  it("starts selected-path comic scans through the independent comic scan endpoint", async () => {
    comicApiMocks.startComicScan.mockResolvedValueOnce({
      taskId: "scan-comics-path-1",
      type: "scan.comics",
      status: "running",
      createdAt: "2026-06-28T00:00:00Z",
      progress: 0,
    })

    const { webComicLibraryService } = await import("./web-comic-library-service")
    const task = await webComicLibraryService.scanComics(["D:/Comics"])

    expect(comicApiMocks.startComicScan).toHaveBeenCalledWith({ paths: ["D:/Comics"] })
    expect(task?.taskId).toBe("scan-comics-path-1")
    expect(movieApiMocks.listMovies).not.toHaveBeenCalled()
  })

  it("skips settings and list requests when the comic library is already warm", async () => {
    comicApiMocks.getSettings.mockResolvedValue(settingsDto())
    comicApiMocks.listComics.mockResolvedValue(comicsPage([comicListItem("comic-1")]))

    const { webComicLibraryService } = await import("./web-comic-library-service")
    await webComicLibraryService.ensureComicsLoaded()
    await webComicLibraryService.ensureComicsLoaded()

    expect(comicApiMocks.getSettings).toHaveBeenCalledTimes(1)
    expect(comicApiMocks.listComics).toHaveBeenCalledTimes(1)
  })
})


it("removing a path refreshes books and ignores an older in-flight list", async () => {
  const { webComicLibraryService: service } = await import("./web-comic-library-service")
  comicApiMocks.listComics.mockResolvedValueOnce({ items: [comicListItem("old")], total: 1 })
  await service.reloadComicsFromApi()
  let resolveOld!: (value: unknown) => void
  comicApiMocks.listComics.mockImplementationOnce(() => new Promise(resolve => { resolveOld = resolve }))
  const stale = service.reloadComicsFromApi()
  comicApiMocks.deleteComicLibraryPath.mockResolvedValueOnce(undefined)
  comicApiMocks.listComics.mockResolvedValueOnce({ items: [comicListItem("remaining")], total: 1 })
  await service.removeComicLibraryPath("removed")
  resolveOld({ items: [comicListItem("old")], total: 1 })
  await stale
  expect(service.comics.value.map(book => book.id)).toEqual(["remaining"])
})

it("successful path removal clears stale books even if refresh fails", async () => {
  const { webComicLibraryService: service } = await import("./web-comic-library-service")
  comicApiMocks.listComics.mockResolvedValueOnce({ items: [comicListItem("old")], total: 1 })
  await service.reloadComicsFromApi()
  comicApiMocks.deleteComicLibraryPath.mockResolvedValueOnce(undefined)
  comicApiMocks.listComics.mockRejectedValueOnce(new Error("offline"))
  await service.removeComicLibraryPath("removed")
  expect(service.comics.value).toEqual([])
  expect(service.comicsLoaded.value).toBe(false)
})

it("checks comic library path storage status through comic API", async () => {
  const { webComicLibraryService: service } = await import("./web-comic-library-service")
  comicApiMocks.checkComicLibraryPathStorageStatus.mockResolvedValueOnce({
    items: [
      {
        libraryPathId: "comic-path-1",
        path: "D:/Comics",
        title: "Comics",
        status: "offline",
        message: "offline",
        checkedAt: "2026-12-25T00:00:00Z",
        canRescan: false,
        canImport: false,
      },
    ],
  })
  await service.checkComicLibraryPathStorageStatus()
  expect(comicApiMocks.checkComicLibraryPathStorageStatus).toHaveBeenCalledWith(undefined)
  expect(service.comicLibraryPathStorageStatuses.value).toMatchObject([
    { libraryPathId: "comic-path-1", status: "offline", canRescan: false },
  ])

  comicApiMocks.deleteComicLibraryPath.mockResolvedValueOnce(undefined)
  comicApiMocks.listComics.mockResolvedValueOnce({ items: [], total: 0 })
  await service.removeComicLibraryPath("comic-path-1")
  expect(service.comicLibraryPathStorageStatuses.value).toEqual([])
})
