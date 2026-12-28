// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest"
import { httpClient } from "@/api/http-client"
import { orderedSelection } from "@/composables/use-agent-selection"
import { draftFor, readRecent, saveRecent, selectionService, type LocalReference } from "./agent-selections"

const ref: LocalReference = {
  kind: "frame", code: "FR-K7M4-P2Q8", count: 2, revokeKey: "test-only",
  createdAt: new Date().toISOString(), expiresAt: new Date(Date.now() + 86400000).toISOString(),
}
afterEach(() => { vi.restoreAllMocks(); localStorage.clear() })

it("deduplicates repeated frames and preserves filtered items after visible ones", () => {
  expect(orderedSelection(["b", "d", "a", "c"], ["a", "a", "b"])).toEqual({ ids: ["a", "b", "d", "c"], hidden: 2 })
})

it("freezes a retryable draft with unique per-operation credentials", () => {
  const ids = ["b", "a", "b"]
  const draft = draftFor("frame", ids)
  ids.reverse().pop()
  expect(draft.ids).toEqual(["b", "a"])
  expect(draft.requestId).not.toEqual(draft.revokeKey)
  expect(draftFor("frame", ids).requestId).not.toEqual(draft.requestId)
})

it("isolates libraries and hides expired local references", () => {
  saveRecent("a", [ref, { ...ref, expiresAt: new Date(0).toISOString() }])
  expect(readRecent("a")).toEqual([ref])
  expect(readRecent("b")).toEqual([])
})

it("rejects old servers and reordered or incomplete previews", async () => {
  const get = vi.spyOn(httpClient, "get").mockResolvedValue({})
  await expect(selectionService.capabilities()).rejects.toThrow()
  for (const items of [[{ index: 1 }], [{ index: 2 }, { index: 1 }]]) {
    get.mockResolvedValue({ ...ref, items })
    await expect(selectionService.resolve(ref)).rejects.toThrow()
  }
})

it("maps summaries to the original movie numbers and keeps a preview when a batch fails", async () => {
  const head = { ...ref, code: "MV-K7M4-P2Q8", kind: "movie" as const, count: 52 }
  const items = Array.from({ length: head.count }, (_, i) => ({
    index: i + 1, status: i === 1 ? "trashed" : "available", target: i === 1 ? null : { movieId: String(i) },
    label: "FILM-" + i, caption: "Title " + i, thumbnail: "/api/posters/" + i,
  }))
  vi.spyOn(httpClient, "get").mockResolvedValue({ ...head, items })
  const post = vi.spyOn(httpClient, "post").mockResolvedValueOnce({ items: [
    { id: "2", title: "Edited title", actors: ["Ada"], thumbUrl: "/api/local-thumb" },
    { id: "0", title: "First", actors: ["Bea"] },
  ] }).mockRejectedValueOnce(new Error("unavailable"))
  const page = await selectionService.resolve(head)
  expect(post).toHaveBeenCalledTimes(2)
  expect(post.mock.calls[0]?.[1]).toEqual({ movieIds: items.slice(0, 51).flatMap(i => i.target ? [i.target.movieId] : []) })
  expect(post.mock.calls[1]?.[1]).toEqual({ movieIds: ["51"] })
  expect(page.items[0]?.movie?.title).toBe("First")
  expect(page.items[1]?.movie).toBeUndefined()
  expect(page.items[2]?.movie).toMatchObject({ id: "2", title: "Edited title", actors: ["Ada"], thumbUrl: expect.stringContaining("/api/local-thumb") })
  expect(page.items[51]?.movie).toMatchObject({ code: "FILM-51", title: "Title 51", coverUrl: expect.stringContaining("/api/posters/51") })
})
