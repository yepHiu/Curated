import { afterEach, describe, expect, it, vi } from "vitest"
import { webAIService } from "./web-ai-service"

vi.mock("@/api/endpoints", () => ({ api: {} }))
vi.mock("@/api/http-client", () => ({ resolveApiBaseUrl: () => "/api" }))

afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers() })

describe("AI actions", () => {
  it("sends a single action without a conversation and preserves permission errors", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ code: "AI_READ_ONLY", message: "Read only" }), { status: 403 }))
    vi.stubGlobal("fetch", fetch)
    await expect(webAIService.runAction("translate_title", { movieId: "m1" })).rejects.toMatchObject({ code: "AI_READ_ONLY" })
    expect(fetch).toHaveBeenCalledExactlyOnceWith("/api/ai/actions/translate_title", expect.objectContaining({ body: JSON.stringify({ movieId: "m1" }) }))
  })
  it("aborts action generation without retrying", async () => {
    const controller = new AbortController()
    const fetch = vi.fn((_url, options: RequestInit) => new Promise((_resolve, reject) => {
      options.signal?.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")))
    }))
    vi.stubGlobal("fetch", fetch)
    const pending = expect(webAIService.runAction("translate_title", { movieId: "m1" }, controller.signal)).rejects.toThrow()
    controller.abort()
    await pending
    expect(fetch).toHaveBeenCalledTimes(1)
  })
})
