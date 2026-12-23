import { expect, test } from "@playwright/test"

// Keep this fixture independent of the user's development Server.
test.use({ locale: "zh-CN" })
test("shared folders survive switching, editing, refresh and removal on desktop and mobile", async ({ page }) => {
  const paths = ["A", "B"].map(id => ({ key: "movie:" + id, title: "Folder " + id, path: "/Media/" + id }))
  const local = { id: "shows", name: "Shows", category: "anime", roots: ["/Media/Shows"], total: 2, profile: "filename" }
  const items = new Map<string, { id: string, name: string, sources: string[] }>()
  const films = ["A", "B"].map((id, i) => ({ id, sourcePathIds: [id], title: "Film " + id, code: "AB-10" + i,
    actors: [], tags: [], runtimeMinutes: 22, studio: "Studio", rating: 3, isFavorite: false,
    addedAt: "2026-12-22", location: "/Media/" + id + "/test.mp4", resolution: "1080p", year: 2026 }))
  await page.route("http://127.0.0.1:4174/api/**", async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.slice(5)
    if (path.startsWith("library-views")) {
      if (req.method() === "GET") return route.fulfill({ json: { items: [...items.values()], paths: [...paths, { key: "local:C", title: local.name, path: local.roots[0], owner: local.id }] } })
      const id = path.split("/")[1] ?? String(items.size + 1)
      if (req.method() === "DELETE") {
        items.delete(id)
        return route.fulfill({ status: 204 })
      }
      items.set(id, { id, ...req.postDataJSON() })
      return route.fulfill({ json: { id } })
    }
    if (path === "local-libraries/shows" && req.method() === "PUT") {
      Object.assign(local, req.postDataJSON())
      return route.fulfill({ json: { id: local.id } })
    }
    const replies: Record<string, unknown> = {
      "auth/status": { pinEnabled: false, unlocked: true, setupRequired: false, pinLength: 4, trustedForever: false, sessionTtlMinutes: 60, lanRequiresPin: true, lockOnRestart: true },
      health: { name: "curated-dev", version: "test", channel: "dev", canManageLibraryPaths: true, transport: "http", databasePath: "test.db" },
      settings: { libraryPaths: [], comicLibraryEnabled: false, photoLibraryEnabled: false },
      "local-libraries": { items: [local] },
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
  const manager = page.locator("#settings-section-libraries")
  async function manage() {
    await toggle.click()
    const menu = page.getByRole("menu")
    await expect(menu).not.toContainText("新建 Library")
    await expect(menu).not.toContainText("管理 Library")
    const icon = menu.getByRole("menuitem", { name: "管理 Library" })
    const all = menu.getByRole("menuitem", { name: "All library" })
    await expect(icon).toBeVisible()
    await expect.poll(async () => Math.round((await icon.boundingBox())!.y - (await all.boundingBox())!.y)).toBe(0)
    await icon.click()
    await expect(manager).toBeVisible()
  }
  async function save() {
    await editor.getByRole("button", { name: "保存" }).click()
    await expect(editor).not.toBeVisible()
  }
  await expect(toggle).toHaveText("All library")
  await expect(content).toContainText("Film B")
  for (const name of ["Weekend", "Favorites"]) {
    await manage()
    await manager.getByRole("button", { name: "新建 Library" }).click()
    await expect(editor.getByRole("group", { name: "番剧" })).toContainText("Shows")
    await editor.getByRole("textbox").fill(name)
    await editor.getByRole("checkbox").first().check()
    await save()
    await expect(manager).toContainText(name)
    await choose(name)
    await expect(toggle).toHaveText(name)
    await expect(content).toContainText("Film A")
    await expect(content).not.toContainText("Film B")
  }
  await manage()
  await expect(manager).toContainText("Favorites当前")
  await manager.getByRole("button", { name: "编辑 Library Weekend" }).click()
  await editor.getByRole("checkbox").nth(1).check()
  await save()
  await expect(toggle).toHaveText("Favorites")
  await choose("Weekend")
  await expect(content).toContainText("Film B")
  await choose("Favorites")
  await expect(content).not.toContainText("Film B")
  await page.reload()
  await expect(toggle).toHaveText("All library")
  await page.setViewportSize({ width: 375, height: 760 })
  await page.locator("[data-shell-header] button").first().click()
  await page.locator("[data-shell-mobile-drawer] [data-library-switcher]").click()
  await page.getByRole("menuitem", { name: "管理 Library" }).click()
  const remove = manager.getByRole("button", { name: "删除 Library Weekend" })
  await expect(remove).toBeVisible()
  const bounds = await remove.boundingBox()
  expect(Math.min(bounds!.width, bounds!.height)).toBeGreaterThanOrEqual(44)
  await remove.click()
  await editor.getByRole("button", { name: "删除 Library", exact: true }).click()
  await expect(editor).not.toBeVisible()
  const section = page.locator("#settings-section-select")
  await page.setViewportSize({ width: 320, height: 760 })
  expect(await manager.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
  const media = section.locator('optgroup[label="媒体管理"] option')
  await expect(media).toHaveText(["存储路径管理", "库管理"])
  await section.selectOption("library")
  const storage = page.locator("#settings-section-library")
  const anime = storage.locator('[data-media-type="anime"]')
  await expect(anime).toContainText("Shows")
  await storage.getByRole("button", { name: "添加路径" }).click()
  const type = page.locator("[data-media-type-select]")
  await expect(type.locator("option")).toHaveText(["视频", "番剧", "电视剧", "漫画", "写真"])
  await type.selectOption("photo")
  await expect(page.locator("#new-lib-path")).toBeVisible()
  await page.keyboard.press("Escape")
  await anime.getByRole("button").click()
  await page.getByRole("menuitem", { name: "编辑", exact: true }).click()
  await storage.locator("[data-local-libraries] select").selectOption("series")
  await storage.locator('[data-local-libraries] button[type="submit"]').click()
  await expect(anime).toHaveCount(0)
  await expect(storage.locator('[data-media-type="series"]')).toContainText("Shows")
  await section.selectOption("libraries")
  await manager.getByRole("button", { name: "新建 Library" }).click()
  await expect(editor.getByRole("group", { name: "电视剧" })).toContainText("Shows")
  expect([...items.values()].map(item => item.name)).toEqual(["Favorites"])
})

test("comic and photo entries follow directories even with obsolete settings", async ({ page }) => {
  const settings: Record<string, unknown> = { libraryPaths: [], comicLibraryPaths: [], photoLibraryPaths: [] }
  const writes: string[] = []
  await page.route("http://127.0.0.1:4174/api/**", async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname.slice(5)
    if (path === "settings" && request.method() === "PATCH") writes.push(request.postData() ?? "")
    const directory = path.match(/^library\/(comic|photo)s\/paths(?:\/[^/]+)?$/)
    if (directory) {
      const id = directory[1]!
      if (request.method() === "DELETE") {
        settings[id + "LibraryPaths"] = []
        return route.fulfill({ status: 204 })
      }
      if (request.method() === "POST") {
        const entry = { title: id, ...request.postDataJSON(), id, firstLibraryScanPending: true }
        settings[id + "LibraryPaths"] = [entry]
        return route.fulfill({ status: 201, json: entry })
      }
    }
    const replies: Record<string, unknown> = {
      "auth/status": { pinEnabled: false, unlocked: true, setupRequired: false, pinLength: 4, trustedForever: false, sessionTtlMinutes: 60, lanRequiresPin: true, lockOnRestart: true },
      health: { name: "curated-dev", version: "test", channel: "dev", canManageLibraryPaths: true, transport: "http", databasePath: "test.db" },
      "library/movies": { items: [], limit: 500, offset: 0, total: 0 },
      "library/played-movies": { movieIds: [] },
      "curated-frames/stats": { total: 0 },
      "library/images/cache/status": { disk: { usedBytes: 0, entryCount: 0 }, memory: { usedBytes: 0, entryCount: 0 } },
      settings: { ...settings, comicLibraryEnabled: false, photoLibraryEnabled: false },
      "library-views": { items: [], paths: [] },
      "tasks/recent": { tasks: [] },
    }
    return route.fulfill({ json: replies[path] ?? { items: [], total: 0 } })
  })
  await page.goto("http://127.0.0.1:4174/#/settings?section=library")
  const storage = page.locator("#settings-section-library")
  await expect(storage).toBeVisible()
  for (const [kind, label] of [["comic", "漫画"], ["photo", "写真"]] as const) {
    const link = page.getByRole("link", { name: label, exact: true })
    await expect(link).toHaveCount(0)
    await storage.getByRole("button", { name: "添加路径", exact: true }).click()
    await page.locator("[data-media-type-select]").selectOption(kind)
    await page.locator("#new-lib-path").fill("/Media/" + kind)
    await page.locator("[data-add-path-submit]").click()
    await expect(link).toBeVisible()
    await page.reload()
    await expect(link).toBeVisible()
    await expect(storage).not.toContainText("启用" + label + "库")
    await expect(storage.locator("[data-image-field=mode]")).toBeVisible()
    await expect(storage.locator("[data-image-field=limit]")).toHaveCount(kind === "comic" ? 1 : 0)
    await page.locator("[data-import-trigger]:visible").first().click()
    await expect(page.getByRole("tab", { name: "添加" + label })).toBeVisible()
    await page.keyboard.press("Escape")
    await storage.locator("[data-" + kind + "-path-actions-trigger]").click()
    await page.locator("[data-remove-" + kind + "-path]").click()
    await expect(link).toHaveCount(0)
    await expect(storage.locator("[data-image-settings]")).toHaveCount(0)
    await page.locator("[data-import-trigger]:visible").first().click()
    await expect(page.getByRole("tab", { name: "添加" + label })).toHaveCount(0)
    await page.keyboard.press("Escape")
  }
  expect(writes.join("")).not.toMatch(/(comic|photo)LibraryEnabled/)
})

test("one expanded image card updates both defaults without overwriting other preferences", async ({ page }) => {
  const comicReader = { mode: "page", fit: "contain", direction: "rtl" }
  const photoViewer = { mode: "page", fit: "width", direction: "ltr" }
  const settings = {
    libraryPaths: [], comicReader, photoViewer, autoComicLibraryWatch: false, autoPhotoLibraryWatch: true,
    comicLibraryPaths: [{ id: "c", title: "Comics", path: "/Media/Comics" }],
    photoLibraryPaths: [{ id: "p", title: "Photos", path: "/Media/Photos" }],
  }
  const writes: unknown[] = []
  let cleared = false
  await page.route("http://127.0.0.1:4174/api/**", async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname.slice(5)
    if (path === "settings" && request.method() === "PATCH") {
      writes.push(request.postDataJSON())
      Object.assign(settings, request.postDataJSON())
    }
    if (path === "library/images/cache/cleanup" && request.method() === "POST") cleared = true
    const cache = { disk: { usedBytes: cleared ? 0 : 2048 }, memory: { usedBytes: cleared ? 0 : 1024 } }
    const replies: Record<string, unknown> = {
      "auth/status": { pinEnabled: false, unlocked: true, setupRequired: false, pinLength: 4, trustedForever: false, sessionTtlMinutes: 60, lanRequiresPin: true, lockOnRestart: true },
      health: { name: "curated-dev", version: "test", channel: "dev", canManageLibraryPaths: true, transport: "http", databasePath: "test.db" },
      "library/movies": { items: [], limit: 500, offset: 0, total: 0 },
      "library/played-movies": { movieIds: [] },
      "curated-frames/stats": { total: 0 },
      "library/images/cache/status": cache, "library/images/cache/cleanup": cache,
      settings, "library-views": { items: [], paths: [] }, "tasks/recent": { tasks: [] },
    }
    return route.fulfill({ json: replies[path] ?? { items: [], total: 0 } })
  })
  await page.goto("http://127.0.0.1:4174/#/settings?section=library")
  const card = page.locator("[data-image-settings]")
  await expect(card).toHaveCount(1)
  await expect(card.locator("details")).toHaveCount(0)
  await expect(card).toContainText("漫画从右到左 · 写真从左到右")
  await expect(card).toContainText("磁盘 2 KB · 内存 1 KB")
  expect(writes).toHaveLength(0)
  async function choose(field: string, name: string) {
    await card.locator(field).click()
    await page.getByRole("option", { name, exact: true }).click()
  }
  await choose("[data-image-field=mode]", "上下滚动")
  await expect(card.locator("[data-image-field=mode]")).toContainText("上下滚动")
  expect(writes).toEqual([{ comicReader: { ...comicReader, mode: "scroll" }, photoViewer: { ...photoViewer, mode: "scroll" } }])
  await choose("[data-image-watch]", "关闭")
  await expect(card.locator("[data-image-watch]")).toHaveAttribute("aria-checked", "false")
  expect(writes[1]).toEqual({ autoComicLibraryWatch: false, autoPhotoLibraryWatch: false })
  await choose("[data-image-field=direction]", "从右到左")
  await choose("[data-image-field=fit]", "完整页")
  await choose("[data-image-field=limit]", "5 GB")
  await expect(card.locator("[data-image-field=limit]")).toContainText("5 GB")
  expect(settings.comicReader).toEqual({ mode: "scroll", fit: "contain", direction: "rtl" })
  expect(settings.photoViewer).toEqual(settings.comicReader)
  await card.locator("[data-image-cleanup]").click()
  await expect(card).toContainText("已清理 · 磁盘 0 B · 内存 0 B")
  await page.reload()
  await expect(card.locator("[data-image-field=mode]")).toContainText("上下滚动")
  await expect(card).not.toContainText("按类型")
})
