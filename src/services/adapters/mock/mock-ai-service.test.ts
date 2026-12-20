import { describe, expect, it } from "vitest"
import { mockAIService } from "./mock-ai-service"

describe("mockAIService actions", () => {
  it("returns a fake comment polish preview", async () => {
    const preview = await mockAIService.runAction("polish_comment", {
      movieId: "m1",
      body: "slow ending",
    })
    expect(preview.confirmToken).toBeTruthy()
    expect(preview.proposedText).toContain("slow ending")
    const applied = await mockAIService.confirmTool({
      sessionId: preview.sessionId,
      name: preview.name,
      arguments: preview.arguments ?? {},
      confirmToken: preview.confirmToken ?? "",
    })
    expect(applied.ok).toBe(true)
  })

  it("returns a fake summary translation preview", async () => {
    const preview = await mockAIService.runAction("translate_summary", { movieId: "m1", body: "Old plot." })
    expect(preview.name).toBe("update_movie_display_overrides")
    expect(preview.proposedText).toContain("Localized")
    expect(preview.arguments).toMatchObject({ userSummary: expect.any(String) })
  })

  it("returns a fake comic title translation preview", async () => {
    const preview = await mockAIService.runAction("translate_title", { comicId: "comic-1", body: "旧标题" })
    expect(preview.name).toBe("update_comic_title")
    expect(preview.arguments).toMatchObject({ comicId: "comic-1", title: expect.any(String) })
    expect(preview.changes?.[0]).toMatchObject({ path: "display.userTitle" })
  })

  it("returns a fake insights narrative without a confirm token", async () => {
    const preview = await mockAIService.runAction("insights_narrative", { range: "30d", timezone: "UTC" })
    expect(preview.noop).toBe(true)
    expect(preview.proposedText).toContain("full-per-entity")
  })
})
