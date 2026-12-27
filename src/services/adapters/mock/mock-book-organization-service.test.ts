import { beforeEach, expect, it, vi } from "vitest"
import { projectBookOrganization, summarizeTasks } from "@/lib/task-center"

beforeEach(() => { vi.stubEnv("VITE_USE_WEB_API", "false"); localStorage.clear(); vi.resetModules(); localStorage.setItem("curated-agent-experimental-v1", "true") })
it.each(["comic", "photo"] as const)("auto-applies %s organization, counts manual metadata as organized, and supports scoped runs", async kind => {
  let { mockBookOrganizationService: service } = await import("./mock-book-organization-service")
  const { mockComicLibraryService: comics } = await import("./mock-comic-library-service")
  const { mockPhotoLibraryService: photos } = await import("./mock-photo-library-service")
  const all = kind === "comic" ? comics.comics.value : photos.photos.value
  const book = all[0]!
  const req = { kind, bookIds: [book.id], locale: "zh-CN", requestId: "test" }
  const job = await service.start(req)
  expect(job.status).toBe("completed")
  expect(job.applied).toBe(1)
  expect(job.pendingReview).toBe(0)
  expect(summarizeTasks([projectBookOrganization(job)]).attention).toBe(0)
  expect((await service.start(req)).id).toBe(job.id)
  vi.resetModules()
  ;({ mockBookOrganizationService: service } = await import("./mock-book-organization-service"))
  const item = (await service.items(job.id))[0]!
  expect(item.status).toBe("applied")
  const stats = await service.stats(kind)
  expect(stats.total).toBe(all.length)
  expect(stats.organized).toBeGreaterThanOrEqual(1)
  expect(stats.organized + stats.unorganized + stats.needsAttention).toBe(stats.total)
  if (stats.unorganized > 0) {
    const scoped = await service.start({ kind, scope: "unorganized", locale: "zh-CN", requestId: "scope-unorg" })
    expect(scoped.total).toBe(stats.unorganized)
    expect(scoped.status).toBe("completed")
  }
  const after = await service.stats(kind)
  expect(after.unorganized).toBe(0)
  expect(after.organized).toBe(after.total)
  await expect(service.start({ kind, scope: "unorganized", locale: "zh-CN", requestId: "scope-empty" })).rejects.toThrow("BOOK_ORGANIZATION_NO_BOOKS")
})

it.each(["comic", "photo"] as const)("keeps legacy %s ready proposals reviewable and protects manual edits", async kind => {
  const { mockBookOrganizationService: service } = await import("./mock-book-organization-service")
  const { mockComicLibraryService: comics } = await import("./mock-comic-library-service")
  const { mockPhotoLibraryService: photos } = await import("./mock-photo-library-service")
  const book = kind === "comic" ? comics.comics.value[0]! : photos.photos.value[0]!
  const before = { title: book.title, originalTitle: book.originalTitle || book.title, sourceFileName: book.sourceFileName, metadata: book.metadata }
  localStorage.setItem("curated-mock-book-organization-v1", JSON.stringify([{
    job: { id: "legacy", kind, locale: "zh-CN", status: "needs_confirmation", stage: "reviewing", total: 1, processed: 1, pendingReview: 1, applied: 0, failed: 0, createdAt: "2026-10-17T00:00:00Z", updatedAt: "2026-10-17T00:00:00Z" },
    request: { kind, bookIds: [book.id], locale: "zh-CN", requestId: "legacy-req" },
    items: [{ bookId: book.id, title: book.title, status: "ready", revision: 1, before, metadata: { cleanTitle: before.originalTitle, translatedTitle: "Legacy" }, reason: "" }],
  }]))
  await expect(service.review("legacy", { bookId: book.id, revision: 0, decision: "apply" })).rejects.toThrow("AI_WRITE_CONFLICT")
  if (kind === "comic") await comics.patchComic(book.id, { title: "Manual" })
  else await photos.patchPhoto(book.id, { title: "Manual" })
  await expect(service.review("legacy", { bookId: book.id, revision: 1, decision: "apply" })).rejects.toThrow("AI_WRITE_CONFLICT")
  expect((await service.items("legacy"))[0]!.status).toBe("conflict")
  await service.control("legacy", "retry")
  expect((await service.items("legacy"))[0]!.status).toBe("applied")
})
