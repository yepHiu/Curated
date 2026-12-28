import { test, expect } from "@playwright/test"

test("retry keeps the original selection, denied clipboard allows recopy, and revocation clears local history", async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("curated-locale", "zh-CN")
    Object.defineProperty(window, "EventSource", { value: undefined })
    Object.defineProperty(navigator, "clipboard", { value: { writeText: async (text: string) => {
      if (!sessionStorage.getItem("allow")) throw new Error("denied")
      sessionStorage.setItem("clipboard", text)
    } } })
    document.execCommand = () => false
  })
  const actors = ["Ada", "Bea", "Cleo"].map((name, i) => ({ name, actorId: String(i + 1), movieCount: 1 }))
  const head = { code: "AC-K7M4-P2Q8", kind: "actor", count: 3, createdAt: new Date().toISOString(), expiresAt: new Date(Date.now() + 86400000).toISOString() }
  const drafts: { ids: string[]; requestId: string; revokeKey: string }[] = []
  let revoked = false
  await page.route("http://127.0.0.1:4174/api/**", async route => {
    const req = route.request()
    const reply = (json: object) => route.fulfill({ json })
    switch (new URL(req.url()).pathname) {
      case "/api/auth/status": return reply({ pinEnabled: false, unlocked: true, setupRequired: false })
      case "/api/health": return reply({ status: "ok", version: "e2e" })
      case "/api/settings": return reply({ libraryPaths: [] })
      case "/api/ai/mcp/settings": return reply({ enabled: true, canManage: false, tools: [] })
      case "/api/library/movies": return reply({ items: [], total: 0, offset: 0, limit: 20 })
      case "/api/library/actors": return reply({ actors, total: actors.length })
      case "/api/agent-selections":
        if (req.method() === "GET") return reply({ scope: "fixture", enabled: true, kinds: ["actor"] })
        drafts.push(req.postDataJSON())
        if (drafts.length === 1) return route.abort("timedout")
        return reply(head)
      case "/api/agent-selections/" + head.code:
        if (req.method() === "DELETE") {
          revoked = req.headers()["x-selection-revoke"] === drafts[0]?.revokeKey
          return reply({ revoked })
        }
        return reply({ ...head, items: actors.map((a, i) => ({ index: i + 1, status: i ? "available" : "missing", label: a.name })) })
      default: return reply({ items: [], tasks: [], total: 0, pendingCount: 0, enabled: false })
    }
  })
  await page.goto("http://127.0.0.1:4174/#/actors")
  await page.locator("[data-library-batch-toggle]").click()
  const cards = page.locator("[data-actor-grid] button")
  await cards.last().press("Space")
  await cards.first().click({ modifiers: ["Shift"] })
  await page.locator("[data-copy-for-agent]").click()
  const dialog = page.locator("[data-agent-reference]")
  const button = (name: string) => dialog.getByRole("button", { name, exact: true })
  await button("重试").click()
  const expected = "Curated 演员组 AC-K7M4-P2Q8（共 3 位）"
  await expect(dialog).toContainText(expected)
  expect(drafts[0]?.ids).toEqual(["1", "2", "3"])
  expect(drafts[0]).toEqual(drafts[1])
  await page.evaluate(() => sessionStorage.setItem("allow", "yes"))
  await button("再次复制").click()
  await expect(dialog).toBeHidden()
  expect(await page.evaluate(() => sessionStorage.getItem("clipboard"))).toBe(expected)
  expect(drafts).toHaveLength(2)
  await page.reload()
  await expect(page.locator("[data-actor-grid]")).toBeVisible()
  await expect(page.locator("[data-recent-references]")).toHaveCount(0)
  await page.goto("http://127.0.0.1:4174/#/settings?section=ai")
  await page.locator("[data-ai-mcp-card]").getByRole("button", { name: "最近的引用" }).click()
  await dialog.getByText(head.code).click()
  const items = dialog.locator("[data-reference-item]")
  await expect(items.first()).toContainText("已删除")
  await expect(items.nth(1)).toContainText("02Bea")
  await button("撤销引用").click()
  await button("撤销引用").click()
  await expect(dialog).toContainText("暂无有效引用")
  expect(revoked).toBe(true)
})

test("movie groups keep numbered library cards aligned and controls above the grid on narrow screens", async ({ page }) => {
  const base = "http://127.0.0.1:4174"
  const head = { code: "MV-K7M4-P2Q8", kind: "movie", count: 2, createdAt: new Date().toISOString(), expiresAt: new Date(Date.now() + 86400000).toISOString() }
  await page.addInitScript(({ base, head }) => {
    localStorage.setItem("curated-locale", "zh-CN")
    localStorage.setItem("curated-references:" + base + "/api:fixture", JSON.stringify([{ ...head, revokeKey: "fixture" }]))
    Object.defineProperty(window, "EventSource", { value: undefined })
  }, { base, head })
  const movies = [
    { id: "a", code: "AAA-101", title: "Alpha Film", actors: ["Alice"], thumbUrl: "/api/test-poster" },
    { id: "b", code: "BBB-202", title: "Beta Film", actors: ["Bob"] },
  ]
  await page.route(base + "/api/**", async route => {
    const reply = (json: object) => route.fulfill({ json })
    switch (new URL(route.request().url()).pathname) {
      case "/api/auth/status": return reply({ pinEnabled: false, unlocked: true, setupRequired: false })
      case "/api/health": return reply({ status: "ok", version: "e2e" })
      case "/api/settings": return reply({ libraryPaths: [] })
      case "/api/ai/mcp/settings": return reply({ enabled: true, canManage: false, tools: [] })
      case "/api/library/movies": return reply({ items: [], total: 0, offset: 0, limit: 20 })
      case "/api/agent-selections": return reply({ scope: "fixture", enabled: true, kinds: ["movie"] })
      case "/api/agent-selections/" + head.code:
        return reply({ ...head, items: movies.map((m, i) => ({ index: i + 1, status: "available", target: { movieId: m.id } })) })
      case "/api/library/movies/summaries": return reply({ items: [...movies].reverse() })
      case "/api/library/movies/b/comment": return reply({ body: "", updatedAt: "" })
      case "/api/library/movies/b": return reply({
        ...movies[1], studio: "Studio", tags: [], runtimeMinutes: 90, rating: 0, isFavorite: false,
        addedAt: head.createdAt, location: "", resolution: "", year: 2026, summary: "", metadataRating: 0,
      })
      case "/api/test-poster": return route.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" width="20" height="30"><rect width="20" height="30"/></svg>' })
      default: return reply({ items: [], tasks: [], total: 0, pendingCount: 0, enabled: false })
    }
  })
  await page.goto(base + "/#/settings?section=ai")
  await page.locator("[data-recent-references]").click()
  const dialog = page.locator("[data-agent-reference]")
  await dialog.getByText(head.code).click()
  const cards = dialog.locator("[data-movie-card-id]")
  await expect(cards).toHaveCount(2)
  await expect(cards.first()).toContainText("Alpha Film")
  await expect(cards.last()).toContainText("Bob")
  await expect(cards.first().locator("img")).toHaveAttribute("src", base + "/api/test-poster")
  await expect(dialog.locator("footer")).toHaveCount(0)
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: 800 })
    const [first, last] = await cards.locator("h3").evaluateAll(nodes => nodes.map(n => n.getBoundingClientRect().top))
    expect(Math.abs(first - last)).toBeLessThan(1)
    expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
    for (const name of ["再次复制", "撤销引用"]) {
      await expect(dialog.getByRole("button", { name })).toBeInViewport()
    }
  }
  await cards.last().getByRole("button").press("Enter")
  await expect(dialog).toBeHidden()
  await expect(page).toHaveURL(/detail\/b/)
})
