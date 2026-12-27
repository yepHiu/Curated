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
