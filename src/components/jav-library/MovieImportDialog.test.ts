import { flushPromises, mount } from "@vue/test-utils"
import { computed } from "vue"
import { beforeEach, describe, expect, it, vi } from "vitest"
import MovieImportDialog from "./MovieImportDialog.vue"

const serviceState = vi.hoisted(() => ({
  libraryPaths: [
    { id: "library-a", path: "D:/Media/JAV/Main", title: "Primary archive" },
  ],
  defaultImportLibraryPathId: "library-a",
  libraryPathStorageStatuses: [] as Array<Record<string, unknown>>,
  refreshSettings: vi.fn(),
  checkLibraryPathStorageStatus: vi.fn(),
  importMovies: vi.fn(),
  listResumableMovieImports: vi.fn(),
  abandonMovieImportUpload: vi.fn(),
  checkImportMovieCodes: vi.fn(),
}))

const tracker = vi.hoisted(() => ({
  start: vi.fn(),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("lucide-vue-next", () => ({
  Check: { name: "Check", template: "<span />" },
  FilePlus2: { name: "FilePlus2", template: "<span data-file-plus />" },
  FolderInput: { name: "FolderInput", template: "<span />" },
  UploadCloud: { name: "UploadCloud", template: "<span />" },
  X: { name: "X", template: "<span />" },
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    libraryPaths: computed(() => serviceState.libraryPaths),
    defaultImportLibraryPathId: computed(() => serviceState.defaultImportLibraryPathId),
    libraryPathStorageStatuses: computed(() => serviceState.libraryPathStorageStatuses),
    refreshSettings: serviceState.refreshSettings,
    checkLibraryPathStorageStatus: serviceState.checkLibraryPathStorageStatus,
    importMovies: serviceState.importMovies,
    listResumableMovieImports: serviceState.listResumableMovieImports,
    abandonMovieImportUpload: serviceState.abandonMovieImportUpload,
    checkImportMovieCodes: serviceState.checkImportMovieCodes,
  }),
}))

vi.mock("@/composables/use-scan-task-tracker", () => ({
  useScanTaskTracker: () => tracker,
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: vi.fn(),
}))

vi.mock("@/components/ui/dialog", () => ({
  Dialog: { name: "Dialog", template: "<div><slot /></div>" },
  DialogTrigger: { name: "DialogTrigger", template: "<div><slot /></div>" },
  DialogContent: { name: "DialogContent", template: "<section><slot /></section>" },
  DialogDescription: { name: "DialogDescription", template: "<p><slot /></p>" },
  DialogFooter: { name: "DialogFooter", template: "<footer><slot /></footer>" },
  DialogHeader: { name: "DialogHeader", template: "<header><slot /></header>" },
  DialogTitle: { name: "DialogTitle", template: "<h2><slot /></h2>" },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    name: "Button",
    props: ["disabled"],
    template: "<button :disabled='disabled'><slot /></button>",
  },
}))

vi.mock("@/components/ui/badge", () => ({
  Badge: {
    name: "Badge",
    template: "<span data-badge><slot /></span>",
  },
}))

vi.mock("@/components/ui/progress", () => ({
  Progress: { name: "Progress", props: ["modelValue"], template: "<div data-progress />" },
}))

beforeEach(() => {
  serviceState.libraryPaths = [
    { id: "library-a", path: "D:/Media/JAV/Main", title: "Primary archive" },
  ]
  serviceState.defaultImportLibraryPathId = "library-a"
  serviceState.libraryPathStorageStatuses = []
  serviceState.refreshSettings.mockReset().mockResolvedValue(undefined)
  serviceState.checkLibraryPathStorageStatus.mockReset().mockResolvedValue(undefined)
  serviceState.importMovies.mockReset()
  serviceState.listResumableMovieImports.mockReset().mockResolvedValue([])
  serviceState.abandonMovieImportUpload.mockReset().mockResolvedValue(undefined)
  serviceState.checkImportMovieCodes.mockReset().mockImplementation(async (names: string[]) => ({
    items: names.map((name) => ({ name, matches: [] })),
    matchedCount: 0,
  }))
  tracker.start.mockReset()
})

async function openDialogAndLoadSessions(wrapper: ReturnType<typeof mount>) {
  const vm = wrapper.vm as unknown as { open: boolean }
  vm.open = true
  await flushPromises()
}

describe("MovieImportDialog", () => {
  it("disables submit without a default import path", () => {
    serviceState.defaultImportLibraryPathId = ""
    const wrapper = mount(MovieImportDialog)

    expect(wrapper.get("[data-import-submit]").attributes("disabled")).toBeDefined()
    expect(wrapper.text()).toContain("import.noDefaultPath")
  })

  it("imports selected files and starts task tracking", async () => {
    serviceState.importMovies.mockResolvedValueOnce({
      taskId: "import-1",
      type: "import.movies",
      status: "completed",
      createdAt: "2026-05-01T00:00:00.000Z",
      progress: 100,
    })
    const wrapper = mount(MovieImportDialog)
    const file = new File(["movie"], "IMP-001.mp4", { type: "video/mp4" })
    const input = wrapper.get<HTMLInputElement>("[data-import-file-input]")
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    })

    await input.trigger("change")
    await flushPromises()
    await wrapper.get("[data-import-submit]").trigger("click")
    await flushPromises()

    expect(serviceState.checkImportMovieCodes).toHaveBeenCalledWith(["IMP-001.mp4"])
    expect(serviceState.importMovies).toHaveBeenCalledWith(
      [file],
      expect.objectContaining({ onUploadProgress: expect.any(Function) }),
    )
    expect(tracker.start).toHaveBeenCalledWith("import-1")
  })

  it("shows circular upload progress on the trigger while an import is still running", async () => {
    let resolveImport: (value: {
      taskId: string
      type: "import.movies"
      status: "completed"
      createdAt: string
      progress: number
    }) => void
    serviceState.importMovies.mockImplementationOnce((_files, options) => {
      options.onUploadProgress({ loaded: 4, total: 10, percent: 40 })
      return new Promise((resolve) => {
        resolveImport = resolve
      })
    })
    const wrapper = mount(MovieImportDialog)
    const file = new File(["movie"], "IMP-001.mp4", { type: "video/mp4" })
    const input = wrapper.get<HTMLInputElement>("[data-import-file-input]")
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    })

    await input.trigger("change")
    await flushPromises()
    await wrapper.get("[data-import-submit]").trigger("click")
    await flushPromises()

    const triggerProgress = wrapper.get("[data-import-trigger-progress]")
    expect(triggerProgress.attributes("aria-valuenow")).toBe("40")
    expect(wrapper.get("[data-import-trigger]").find("[data-file-plus]").exists()).toBe(false)

    resolveImport!({
      taskId: "import-1",
      type: "import.movies",
      status: "completed",
      createdAt: "2026-05-01T00:00:00.000Z",
      progress: 100,
    })
    await flushPromises()

    expect(wrapper.find("[data-import-trigger-progress]").exists()).toBe(false)
    expect(wrapper.get("[data-import-trigger]").find("[data-file-plus]").exists()).toBe(true)
  })

  it("does not expose the removed local-copy mode", () => {
    const wrapper = mount(MovieImportDialog)

    expect(wrapper.find("[data-import-mode-local]").exists()).toBe(false)
    expect(wrapper.find("[data-import-local-paths]").exists()).toBe(false)
  })

  it("disables submit when the default import storage is offline", async () => {
    serviceState.libraryPathStorageStatuses = [
      {
        libraryPathId: "library-a",
        path: "D:/Media/JAV/Main",
        title: "Primary archive",
        status: "offline",
        message: "drive is offline",
        canImport: false,
        canRescan: false,
      },
    ]
    const wrapper = mount(MovieImportDialog)
    const file = new File(["movie"], "IMP-001.mp4", { type: "video/mp4" })
    const input = wrapper.get<HTMLInputElement>("[data-import-file-input]")
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    })

    await input.trigger("change")

    expect(wrapper.get("[data-import-submit]").attributes("disabled")).toBeDefined()
    expect(wrapper.text()).toContain("import.storageUnavailable")
  })

  it("can finish a committing session without selecting the files again", async () => {
    serviceState.listResumableMovieImports.mockResolvedValueOnce([
      { uploadId: "u", committing: true, files: [], totalBytes: 7, bytesReceived: 7 },
    ])
    serviceState.importMovies.mockResolvedValueOnce({ taskId: "pending" })
    const wrapper = mount(MovieImportDialog)
    await openDialogAndLoadSessions(wrapper)
    expect(wrapper.find("[data-import-resumable-abandon]").exists()).toBe(false)
    await wrapper.get("[data-import-finish-commit]").trigger("click")
    await flushPromises()
    expect(serviceState.importMovies).toHaveBeenCalledWith([], { resumeUploadId: "u" })
    expect(tracker.start).toHaveBeenCalledWith("pending")
  })

  it("lists resumable sessions when the dialog opens", async () => {
    serviceState.listResumableMovieImports.mockResolvedValueOnce([
      {
        uploadId: "upload_resume00000001",
        files: [{ relativePath: "IMP-BIG.mp4", size: 8589934592, lastModified: 1234 }],
        totalBytes: 8589934592,
        bytesReceived: 4294967296,
        expiresAt: new Date(Date.now() + 12 * 3_600_000).toISOString(),
      },
    ])
    const wrapper = mount(MovieImportDialog)
    await openDialogAndLoadSessions(wrapper)

    expect(serviceState.listResumableMovieImports).toHaveBeenCalledTimes(1)
    expect(wrapper.get("[data-import-resumable]").text()).toContain("import.resumableTitle")
    expect(wrapper.get("[data-import-resumable-item]").text()).toContain("import.resumableProgress")
    expect(wrapper.find("[data-import-resume-match]").exists()).toBe(false)
  })

  it("submits with the matched resume session and shows the match banner", async () => {
    const file = new File(["movie"], "IMP-001.mp4", { type: "video/mp4" })
    serviceState.listResumableMovieImports.mockResolvedValueOnce([
      {
        uploadId: "upload_match0000000001",
        files: [
          { relativePath: "IMP-001.mp4", size: file.size, lastModified: file.lastModified },
        ],
        totalBytes: file.size,
        bytesReceived: 2,
        expiresAt: new Date(Date.now() + 12 * 3_600_000).toISOString(),
      },
    ])
    serviceState.importMovies.mockResolvedValueOnce({
      taskId: "import-resume-1",
      type: "import.movies",
      status: "completed",
      createdAt: "2026-05-01T00:00:00.000Z",
      progress: 100,
    })
    const wrapper = mount(MovieImportDialog)
    await openDialogAndLoadSessions(wrapper)
    const input = wrapper.get<HTMLInputElement>("[data-import-file-input]")
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    })
    await input.trigger("change")
    await flushPromises()

    expect(wrapper.get("[data-import-resume-match]").text()).toContain("import.resumableMatched")

    await wrapper.get("[data-import-submit]").trigger("click")
    await flushPromises()

    expect(serviceState.importMovies).toHaveBeenCalledWith(
      [file],
      expect.objectContaining({ resumeUploadId: "upload_match0000000001" }),
    )
  })

  it("abandons a resumable session after a two-click confirmation", async () => {
    serviceState.listResumableMovieImports.mockResolvedValueOnce([
      {
        uploadId: "upload_abandon000001",
        files: [{ relativePath: "IMP-GONE.mp4", size: 1024, lastModified: 1234 }],
        totalBytes: 1024,
        bytesReceived: 512,
        expiresAt: new Date(Date.now() + 12 * 3_600_000).toISOString(),
      },
    ])
    const wrapper = mount(MovieImportDialog)
    await openDialogAndLoadSessions(wrapper)

    const abandonButton = wrapper.get<HTMLButtonElement>(
      "[data-import-resumable-abandon='upload_abandon000001']",
    )
    await abandonButton.trigger("click")
    expect(serviceState.abandonMovieImportUpload).not.toHaveBeenCalled()
    expect(abandonButton.text()).toContain("import.abandonConfirm")

    await abandonButton.trigger("click")
    await flushPromises()

    expect(serviceState.abandonMovieImportUpload).toHaveBeenCalledWith("upload_abandon000001")
    expect(wrapper.find("[data-import-resumable-item]").exists()).toBe(false)
  })

  it("marks files whose catalog codes already exist after selection", async () => {
    const keep = new File(["keep"], "NEW-001.mp4", { type: "video/mp4" })
    const duplicate = new File(["dup"], "SSIS-001-C.mp4", { type: "video/mp4" })
    serviceState.checkImportMovieCodes.mockResolvedValueOnce({
      items: [
        { name: "NEW-001.mp4", extractedCode: "NEW-001", matches: [] },
        {
          name: "SSIS-001-C.mp4",
          extractedCode: "SSIS-001",
          matches: [
            { movieId: "ssis-001", code: "SSIS-001", title: "Existing title", matchKind: "exact" },
          ],
        },
      ],
      matchedCount: 1,
    })
    const wrapper = mount(MovieImportDialog)
    const input = wrapper.get<HTMLInputElement>("[data-import-file-input]")
    Object.defineProperty(input.element, "files", {
      value: [keep, duplicate],
      configurable: true,
    })
    await input.trigger("change")
    await flushPromises()

    expect(serviceState.checkImportMovieCodes).toHaveBeenCalledWith(["NEW-001.mp4", "SSIS-001-C.mp4"])
    const duplicateRow = wrapper.get("[data-import-code-row='SSIS-001-C.mp4']")
    const duplicateBadge = duplicateRow.get("[data-import-already-imported]")
    const duplicateName = duplicateRow.get("span.font-mono")
    expect(duplicateBadge.text()).toContain("import.alreadyImported")
    expect(duplicateName.element.parentElement).toBe(duplicateBadge.element.parentElement)
    expect(wrapper.get("[data-import-code-row='NEW-001.mp4']").find("[data-import-already-imported]").exists()).toBe(false)
    expect(wrapper.get("[data-import-submit]").text()).toContain("import.submit")
    expect(wrapper.find("[data-import-next]").exists()).toBe(false)
  })
})

// 同名同大小的两个来源都必须保留，用户选择后只改上传目标名。
it("asks before keeping both LTX files and reuses the suggested destination", async () => {
  const name = "DEMO-123-LTX.mp4"
  const files = [new File(["a"], name), new File(["b"], name)]
  const row = { name, ltxAuto: true, matches: [{ matchKind: "exact", movieId: "demo-123", code: "DEMO-123", title: "Demo" }] }
  const suggestedPath = "DEMO-123-LTX (copy 2).mp4"
  serviceState.checkImportMovieCodes.mockResolvedValueOnce({ items: [row, { ...row, suggestedPath }], matchedCount: 2 })
  serviceState.importMovies.mockResolvedValueOnce({ taskId: "ltx" })
  const wrapper = mount(MovieImportDialog)
  const input = wrapper.get("[data-import-file-input]")
  Object.defineProperty(input.element, "files", { value: files })
  await input.trigger("change")
  await flushPromises()
  expect(wrapper.findAll("[data-import-code-row]")).toHaveLength(2)
  expect(wrapper.text()).toContain("ltx.append")
  expect(wrapper.get("[data-import-submit]").attributes("disabled")).toBeDefined()
  await wrapper.get("[data-import-keep-both]").trigger("click")
  await flushPromises()
  await wrapper.get("[data-import-submit]").trigger("click")
  await flushPromises()
  const sent = serviceState.importMovies.mock.calls.at(-1)?.[0] as File[]
  expect(sent[0]).toBe(files[0])
  expect(sent[1]?.name).toBe(suggestedPath)
  expect(files[1]?.name).toBe(name)
})
