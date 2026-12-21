// @vitest-environment jsdom
import { beforeEach, expect, it, vi } from "vitest"
import type { Movie } from "@/domain/movie/types"

beforeEach(() => { localStorage.clear(); vi.resetModules() })

it("skips a problem, finishes the other movies, and excludes it until explicitly retried", async () => {
 let { createMockTopicServices } = await import('./mock-topic-service')
 const movies = [{ id: 'a', title: 'Problem', summary: 'x'.repeat(24001), tags: ['Theme'], userTags: [] }, { id: 'b', title: 'Good', summary: '', tags: ['Theme'], userTags: [] }] as unknown as Movie[]
 const patch = vi.fn((id, tags) => { movies.find(m => m.id === id)!.userTags = tags })
 let service = createMockTopicServices(() => movies, patch)
 const job = await service.startTagOrganization('all')
 expect(job.status).toBe('partial_failed'); expect(job.succeeded).toBe(1); expect(job.failed).toBe(1)
 expect((await service.getTagOrganizationStats()).needsAttention).toBe(1)
 expect((await service.getTagOrganizationIssues())[0]?.movieId).toBe('a')
 await expect(service.startTagOrganization('unorganized')).rejects.toThrow('AI_ORGANIZATION_NO_MOVIES')
 vi.resetModules(); ({ createMockTopicServices } = await import('./mock-topic-service'))
 service = createMockTopicServices(() => movies, patch)
 expect((await service.getTagOrganizationIssues()).length).toBe(1)
 movies[0]!.summary = 'Fixed'
 expect((await service.getTagOrganizationStats()).needsAttention).toBe(1)
 const retry = await service.startTagOrganization('issues')
 expect(retry.total).toBe(1); expect(retry.succeeded).toBe(1)
 expect(await service.getTagOrganizationIssues()).toEqual([])
 expect((await service.getTagOrganizationStats()).organized).toBe(2)
})

it("counts no-match analysis, persists coverage, and selects changed sources separately", async () => {
 let { createMockTopicServices } = await import("./mock-topic-service")
 const movies = [{ id: "a", title: "A", summary: "", tags: ["Theme"], userTags: [] }, { id: "b", title: "B", summary: "", tags: [], userTags: [] }, { id: "trash", title: "Trash", tags: [], userTags: [], trashedAt: "2026-10-03" }] as unknown as Movie[]
 const patch = vi.fn((id, tags) => { movies.find((movie) => movie.id === id)!.userTags = tags })
 let service = createMockTopicServices(() => movies, patch)
 expect(await service.getTagOrganizationStats()).toEqual({ total: 2, organized: 0, unorganized: 2, outdated: 0, needsAttention: 0, unresolved: 0 })
 const job = await service.startTagOrganization("unorganized")
 expect(job.total).toBe(2)
 expect(await service.getTagOrganizationStats()).toEqual({ total: 2, organized: 2, unorganized: 0, outdated: 0, needsAttention: 0, unresolved: 1 })
 vi.resetModules(); ({ createMockTopicServices } = await import("./mock-topic-service"))
 service = createMockTopicServices(() => movies, patch)
 await expect(service.startTagOrganization("unorganized")).rejects.toThrow("AI_ORGANIZATION_NO_MOVIES")
 movies[0]!.summary = "Changed"
 expect((await service.getTagOrganizationStats()).outdated).toBe(1)
 expect((await service.startTagOrganization("outdated")).total).toBe(1)
 expect((await service.getTagOrganizationStats()).organized).toBe(2)
 // Undoing the older write must preserve the more recent no-change analysis.
 await service.undoTagOrganization(job.id)
 expect((await service.getTagOrganizationStats()).organized).toBe(2)
})
it("writes only user tags, exposes evidence, and undo preserves later manual edits", async () => {
 const { createMockTopicServices } = await import("./mock-topic-service")
 const movies = [{ id: "a", title: "A", tags: ["Theme"], userTags: [] }, { id: "b", title: "B", tags: ["Theme"], userTags: [] }] as unknown as Movie[]
 const service = createMockTopicServices(() => movies, (id, tags) => { movies.find((m) => m.id === id)!.userTags = tags })
 expect(await service.getHomepageTopics()).toEqual([])
 const job = await service.startTagOrganization("all")
 expect((await service.getHomepageTopics())[0]?.movies).toHaveLength(2)
 expect((await service.getTagOrganizationItems(job.id))[0]?.evidence[0]?.quote).toBe("Theme")
 movies[0]!.userTags = ["Manual"]
 expect(await service.undoTagOrganization(job.id)).toEqual({ restored: 1, conflicts: 1 })
 expect(movies.map((m) => m.tags)).toEqual([["Theme"], ["Theme"]])
 expect(movies[0]!.userTags).toEqual(["Manual"])
 expect((await service.getHomepageTopics())).toEqual([])
})

it("organizes only the selected movies and records the selected count", async () => {
 const { createMockTopicServices } = await import("./mock-topic-service")
 const movies = [{ id: "a", title: "A", tags: ["Theme"], userTags: [] }, { id: "b", title: "B", tags: ["Other"], userTags: ["Manual"] }] as unknown as Movie[]
 const patch = vi.fn((id, tags) => { movies.find((movie) => movie.id === id)!.userTags = tags })
 const service = createMockTopicServices(() => movies, patch)
 const job = await service.startTagOrganization("selected", ["a"])
 expect(job.total).toBe(1)
 expect(patch).toHaveBeenCalledTimes(1)
 expect(patch).toHaveBeenCalledWith("a", ["Theme"])
 expect(movies[1]!.userTags).toEqual(["Manual"])
})


it("persists deleted history without changing tags, coverage or problems", async () => {
 let { createMockTopicServices } = await import("./mock-topic-service")
 const movies = [{ id: "a", title: "Problem", summary: "x".repeat(24001), tags: ["Theme"], userTags: [] }, { id: "b", title: "Good", tags: ["Theme"], userTags: [] }] as unknown as Movie[]
 const patch = vi.fn((id, tags) => { movies.find(m => m.id === id)!.userTags = tags })
 let service = createMockTopicServices(() => movies, patch)
 const job = await service.startTagOrganization("all")
 const stats = await service.getTagOrganizationStats()
 patch.mockClear()
 await service.deleteTagOrganization(job.id)
 expect(await service.listTagOrganizations()).toEqual([])
 expect(await service.getTagOrganizationStats()).toEqual(stats)
 expect(await service.getTagOrganizationIssues()).toHaveLength(1)
 expect(movies[1]!.userTags).toEqual(["Theme"])
 expect(patch).not.toHaveBeenCalled()
 await expect(service.undoTagOrganization(job.id)).rejects.toThrow("Task not found")
 vi.resetModules(); ({ createMockTopicServices } = await import("./mock-topic-service"))
 service = createMockTopicServices(() => movies, patch)
 expect(await service.listTagOrganizations()).toEqual([])
 expect(await service.getTagOrganizationStats()).toEqual(stats)
})

it("persists translation-only choices without touching tags or coverage", async () => {
 const { createMockTopicServices } = await import("./mock-topic-service")
 const movies = [{ id: "a", title: "Original", summary: "Synopsis", tags: ["Theme"], userTags: ["Personal"] }] as Movie[]
 const patchTags = vi.fn(), patchDisplay = vi.fn().mockResolvedValue(undefined)
 const service = createMockTopicServices(() => movies, patchTags, patchDisplay)
 const job = await service.startTagOrganization("selected", ["a"], ["title", "summary"])
 expect(job.tasks).toEqual(["title", "summary"])
 expect(job.succeeded).toBe(1)
 expect(patchTags).not.toHaveBeenCalled()
 expect(patchDisplay).toHaveBeenCalledWith("a", { userTitle: "[Mock] Original" })
 expect(patchDisplay).toHaveBeenCalledWith("a", { userSummary: "[Mock] Synopsis" })
 expect((await service.getTagOrganizationStats()).unorganized).toBe(1)
 expect((await service.getTagOrganizationItems(job.id))[0]?.translations).toHaveLength(2)
})

it("previews and reuses unchanged selected tags unless explicitly refreshed", async () => {
 const { createMockTopicServices } = await import("./mock-topic-service")
 const m = { id: 'a', title: 'A', tags: ['Theme'], userTags: [] } as unknown as Movie
 const service = createMockTopicServices(() => [m], (_, tags) => { m.userTags = tags })
 await service.startTagOrganization('selected', ['a'])
 expect((await service.previewTagOrganization(['a'])).tags).toBe(1)
 expect((await service.startTagOrganization('selected', ['a'])).reusedTags).toBe(1)
 expect((await service.startTagOrganization('selected', ['a'], ['tags'], true)).reusedTags).toBe(0)
})
