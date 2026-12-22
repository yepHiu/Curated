import { expect, test } from "@playwright/test"

// Keep this fixture independent of the user's development Server.
test.use({ locale: "zh-CN" })
test("shared folders survive switching, editing, refresh and removal on desktop and mobile", async ({ page }) => {
  const paths = ["A", "B"].map(id => ({ key: "movie:" + id, title: "Folder " + id, path: "/Media/" + id }))
  const items = new Map<string, { id: string, name: string, sources: string[] }>()
  const films = ["A", "B"].map((id, i) => ({ id, sourcePathIds: [id], title: "Film " + id, code: "AB-10" + i,
    actors: [], tags: [], runtimeMinutes: 22, studio: "Studio", rating: 3, isFavorite: false,
    addedAt: "2026-12-22", location: "/Media/" + id + "/test.mp4", resolution: "1080p", year: 2026 }))
  await page.route("http://127.0.0.1:4174/api/**", async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.slice(5)
    if (path.startsWith("library-views")) {
      if (req.method() === "GET") return route.fulfill({ json: { items: [...items.values()], paths } })
      const id = path.split("/")[1] ?? String(items.size + 1)
      if (req.method() === "DELETE") {
        items.delete(id)
        return route.fulfill({ status: 204 })
      }
      items.set(id, { id, ...req.postDataJSON() })
      return route.fulfill({ json: { id } })
    }
    const replies: Record<string, unknown> = {
      "auth/status": { pinEnabled: false, unlocked: true, setupRequired: false, pinLength: 4, trustedForever: false, sessionTtlMinutes: 60, lanRequiresPin: true, lockOnRestart: true },
      health: { name: "curated-dev", version: "test", channel: "dev", canManageLibraryPaths: true, transport: "http", databasePath: "test.db" },
      settings: { libraryPaths: [], comicLibraryEnabled: false, photoLibraryEnabled: false },
      "library/movies": { items: films, limit: 500, offset: 0, total: films.length },
      "library/played-movies": { movieIds: [] },
      "tasks/recent": { tasks: [] },
      "curated-frames/stats": { total: 0 },
    }
    return route.fulfill({ json: replies[path] ?? { items: [], total: 0 } })
  })
  await page.goto("http://127.0.0.1:4174/#/library")
  const toggle = page.locator("[data-library-switcher]:visible").first()
  const content = page.locator("[data-router-view-frame]")
  const editor = page.locator("[data-library-editor]")
  async function choose(name: string) {
    await toggle.click()
    await page.getByRole("menuitem", { name, exact: true }).click()
  }
  async function save() {
    await editor.getByRole("button", { name: "保存并进入" }).click()
    await expect(editor).not.toBeVisible()
  }
  await expect(toggle).toHaveText("All library")
  await expect(content).toContainText("Film B")
  for (const name of ["Weekend", "Favorites"]) {
    await choose("新建 Library")
    await editor.getByRole("textbox").fill(name)
    await editor.getByRole("checkbox").first().check()
    await save()
    await expect(toggle).toHaveText(name)
    await expect(content).toContainText("Film A")
    await expect(content).not.toContainText("Film B")
  }
  await choose("管理 Library")
  await editor.getByRole("button", { name: "编辑 Library Weekend" }).click()
  await editor.getByRole("checkbox").last().check()
  await save()
  await expect(content).toContainText("Film B")
  await choose("Favorites")
  await expect(content).not.toContainText("Film B")
  await page.reload()
  await expect(toggle).toHaveText("All library")
  await page.setViewportSize({ width: 375, height: 760 })
  await page.locator("[data-shell-header] button").first().click()
  await page.locator("[data-shell-mobile-drawer] [data-library-switcher]").click()
  await page.getByRole("menuitem", { name: "管理 Library" }).click()
  await editor.getByRole("button", { name: "删除 Library Weekend" }).click()
  await editor.getByRole("button", { name: "删除 Library", exact: true }).click()
  await expect(editor).not.toBeVisible()
  expect([...items.values()].map(item => item.name)).toEqual(["Favorites"])
})
