import { expect, test, type Page } from "@playwright/test"

const MOCK_BASE_URL = "http://127.0.0.1:4173"

test.use({ launchOptions: { ignoreDefaultArgs: ["--hide-scrollbars"] } })

test.describe("content scrollbars", () => {
  for (const [path, selector] of [["/", "[data-home-scroll-region]"], ["/library", "[data-movie-scroll-region]"]] as const) {
    test(`${path} keeps a narrow draggable scrollbar at the workspace edge`, async ({ page }) => {
      await page.goto(`${MOCK_BASE_URL}/#${path}`, { waitUntil: "domcontentloaded" })
      const region = page.locator(selector)
      await expect(region).toBeVisible()
      await page.evaluate(() => document.fonts.ready)
      for (const width of [1280, 375]) {
        await page.setViewportSize({ width, height: 800 })
        await expect.poll(() => region.evaluate(el => ({
          right: el.getBoundingClientRect().right,
          scrollbar: el.offsetWidth - el.clientWidth,
          overflow: el.scrollWidth - el.clientWidth,
        }))).toEqual({ right: width, scrollbar: 4, overflow: 0 })
        await region.evaluate(el => { el.scrollTop = 0 })
        const top = (await region.boundingBox())!.y
        await page.mouse.move(width - 2, top + 5)
        await page.mouse.down()
        await page.mouse.move(width - 2, top + 120, { steps: 8 })
        await page.mouse.up()
        await expect.poll(() => region.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
      }
    })
  }
})

test("movie filter chips fade only at edges with hidden content", async ({ page }) => {
  const strip = page.locator("[data-library-filter-chips]")
  const fades = () => strip.evaluate(el => {
    const style = getComputedStyle(el)
    if (style.maskImage === "none") return [false, false]
    return ["--fade-left", "--fade-right"].map(name => parseFloat(style.getPropertyValue(name)) > 0)
  })
  await page.setViewportSize({ width: 1024, height: 800 })
  await page.goto(`${MOCK_BASE_URL}/#/library?tag=Romance,Drama,4K,Late+Night`)
  await expect(strip).toBeVisible()
  await expect.poll(fades).toEqual([false, true])
  await strip.evaluate(el => { el.scrollLeft = (el.scrollWidth - el.clientWidth) / 2 })
  await expect.poll(fades).toEqual([true, true])
  await strip.evaluate(el => { el.scrollLeft = el.scrollWidth })
  await expect.poll(fades).toEqual([true, false])

  await page.setViewportSize({ width: 1600, height: 800 })
  await expect(strip).toHaveCSS("mask-image", "none")
  await page.setViewportSize({ width: 375, height: 800 })
  await expect.poll(fades).toEqual([false, true])
  for (let i = 0; i < 3; i++) await strip.getByRole("button").first().click()
  await expect(strip.getByRole("button")).toHaveCount(1)
  await expect(strip).toHaveCSS("mask-image", "none")
})

test("empty curated frames keep equal gutters outside the border", async ({ page }) => {
  await page.goto(`${MOCK_BASE_URL}/#/curated-frames`, { waitUntil: "domcontentloaded" })
  const frame = page.locator("[data-router-view-frame]")
  const empty = frame.locator('[data-empty-kind="collection"]')
  await expect(empty).toBeVisible()
  for (const width of [1280, 375]) {
    await page.setViewportSize({ width, height: 800 })
    await expect.poll(async () => {
      const outer = await frame.boundingBox()
      const inner = await empty.boundingBox()
      if (!outer || !inner) return false
      const left = inner.x - outer.x
      const right = outer.x + outer.width - inner.x - inner.width
      return left > 0 && Math.abs(left - right) < 1
    }).toBe(true)
  }
})

test("settings content scrolls to the window edge with space after the last card", async ({ page }) => {
  await page.goto(`${MOCK_BASE_URL}/#/settings?section=maintenance`, { waitUntil: "domcontentloaded" })
  const root = page.locator("#settings-scroll-root")
  const section = page.locator("#settings-section-maintenance")
  await expect(section).toBeVisible()
  for (const width of [1280, 375]) {
    await page.setViewportSize({ width, height: 700 })
    await expect.poll(() => root.evaluate(el => el.getBoundingClientRect().bottom)).toBe(700)
    await root.evaluate(el => { el.scrollTop = el.scrollHeight })
    expect(await root.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    expect(await section.evaluate(el => el.getBoundingClientRect().bottom)).toBeLessThan(700)
  }
})

test("settings navigation stays scrollable without a visible scrollbar", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 580 })
  await page.goto(`${MOCK_BASE_URL}/#/settings`, { waitUntil: "domcontentloaded" })
  const nav = page.locator("[data-router-view-frame] nav")
  await expect(nav).toHaveCSS("scrollbar-width", "none")
  await expect(page.locator("#settings-scroll-root")).not.toHaveCSS("scrollbar-width", "none")
  await nav.hover()
  await page.mouse.wheel(0, 400)
  await expect.poll(() => nav.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
  const tabs = nav.getByRole("tab")
  await tabs.first().press("End")
  await expect(tabs.last()).toBeFocused()
  await expect(tabs.last()).toBeInViewport()
})

test("back to top stays in the list corner independently of the batch toolbar", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await page.addInitScript(() => localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true })))
  await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
  const list = page.locator("[data-movie-scroll-region]")
  const back = page.locator("[data-movie-back-to-top]")
  const bar = page.getByRole("toolbar")
  await expect(list).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [1440, 1024, 375]) {
    await page.setViewportSize({ width, height: 812 })
    await list.hover()
    await page.mouse.wheel(0, 1200)
    await expect(back).toBeVisible()
    const corner = (await back.boundingBox())!
    if (width < 768) {
      await page.locator("[data-shell-mobile-more-trigger]").click()
      await page.locator('[data-mobile-more-item="library-batch-manage"]').click()
    } else {
      await page.locator("[data-library-batch-toggle]").click()
    }
    await expect(bar).toBeVisible()
    const bounds = (await bar.boundingBox())!
    expect(812 - bounds.y - bounds.height).toBe(width >= 1024 ? 36 : 44)
    expect(bounds.x + bounds.width).toBeLessThan(corner.x)
    expect(await back.boundingBox()).toEqual(corner)
    await back.click()
    await expect.poll(() => list.evaluate(el => el.scrollTop)).toBe(0)
    await expect(back).toBeHidden()
    expect(await bar.boundingBox()).toEqual(bounds)
    await page.locator("[data-library-batch-actions] button").last().click()
  }
})

test("history switches batch controls in the shell and hides them after the last deletion", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await page.addInitScript(() => {
    localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true }))
    localStorage.setItem("jav-library-playback-progress-v1", JSON.stringify({
      "mkb-100": { movieId: "mkb-100", positionSec: 30, durationSec: 120, updatedAt: new Date().toISOString() },
    }))
  })
  await page.goto(`${MOCK_BASE_URL}/#/history`, { waitUntil: "domcontentloaded" })
  const header = page.locator("[data-shell-header]")
  const toggle = header.locator("[data-shell-movie-actions] [data-library-batch-toggle]")
  const divider = header.locator('[data-shell-movie-actions] [data-slot="separator"]')
  const actions = header.locator("[data-shell-movie-tools] [data-library-batch-actions] button")
  const day = page.locator("[data-history-content] h2")
  await expect(day).toBeInViewport()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [1440, 1280, 430, 375, 360, 320]) {
    await page.setViewportSize({ width, height: 812 })
    // Wait for the desktop sidebar or mobile drawer layout before measuring the heading.
    await expect(page.locator("[data-shell-sidebar]")).toHaveCount(width >= 1024 ? 1 : 0)
    await expect(divider).toBeVisible()
    const top = (await day.boundingBox())!.y
    await toggle.click()
    await expect(divider).toHaveCount(0)
    await expect(actions).toHaveCount(2)
    await expect.poll(async () => (await day.boundingBox())?.y).toBe(top)
    for (const button of await actions.all()) {
      await expect(button).toBeInViewport()
      if (width < 1024) expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    }
    await actions.last().click()
  }
  await toggle.click()
  await actions.first().click()
  await expect(page.getByRole("checkbox")).toBeChecked()
  await page.getByRole("toolbar").locator("[data-history-batch-remove]").click()
  await page.getByRole("dialog").locator('[data-variant="destructive"]').click()
  await expect(day).toHaveCount(0)
  await expect(header.locator("[data-shell-movie-actions] *, [data-library-batch-actions]")).toHaveCount(0)
  await expect(page.getByRole("toolbar")).toHaveCount(0)
})

test("trash shares the movie header and keeps restore and permanent delete in the floating bar", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await page.addInitScript(() => localStorage.setItem("curated-locale", "zh-CN"))
  await page.addInitScript(() => localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true })))
  await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
  const toggle = page.locator("[data-shell-movie-actions] [data-library-batch-toggle]")
  const actions = page.locator("[data-shell-movie-tools] [data-library-batch-actions] button")
  const bar = page.getByRole("toolbar")
  const dialog = page.getByRole("dialog")
  await toggle.click()
  await page.locator("[data-movie-batch-toggle]:visible").first().click()
  await bar.locator("[data-batch-actions] button").last().click()
  await dialog.locator('[data-variant="destructive"]').click()
  await expect(toggle).toBeVisible()

  await page.goto(`${MOCK_BASE_URL}/#/trash`)
  const card = page.locator('[data-movie-scroll-region] [data-index="0"] [data-movie-card-id]:visible').first()
  await expect(card).toBeInViewport()
  await expect(page.locator("[data-page-toolbar]")).toHaveCount(0)
  const divider = page.locator('[data-shell-movie-actions] [data-slot="separator"]')
  for (const width of [1280, 375, 360, 320]) {
    await page.setViewportSize({ width, height: 812 })
    await expect(divider).toBeVisible()
    await expect(card).toBeInViewport()
    const top = (await card.boundingBox())!.y
    await toggle.click()
    await expect(divider).toHaveCount(0)
    await expect(actions).toHaveCount(2)
    await expect.poll(async () => (await card.boundingBox())?.y).toBe(top)
    if (width < 1024) {
      for (const button of await actions.all()) {
        await expect(button).toBeInViewport()
        expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
      }
    }
    await actions.last().click()
    await expect(bar).toBeHidden()
    await expect(toggle).toBeVisible()
  }
  await toggle.click()
  await actions.first().click()
  await expect(card).toHaveAttribute("data-movie-card-selected", "true")
  await expect(bar.getByRole("button", { name: "复制所选影片番号" })).toBeEnabled()
  await bar.getByRole("button", { name: "彻底删除" }).click()
  await expect(dialog.locator('[data-variant="destructive"]')).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(dialog).toBeHidden()
  await bar.getByRole("button", { name: "恢复" }).click()
  await dialog.locator('[data-slot="dialog-footer"] button').last().click()
  await expect(page.locator("[data-movie-scroll-region] [data-media-empty-state]")).toBeVisible()
})

test("the floating movie toolbar keeps selection controls in the header and clears the last row", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true })))
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
  const list = page.locator("[data-movie-scroll-region]")
  const toolbar = page.getByRole("toolbar")
  const header = page.locator("[data-library-batch-actions] button")
  await page.locator("[data-shell-mobile-more-trigger]").click()
  await page.locator('[data-mobile-more-item="library-batch-manage"]').click()
  await expect(header).toHaveCount(2)
  await expect(toolbar.locator("[data-batch-clear]")).toBeDisabled()
  await header.first().click()
  await expect(toolbar.locator("[data-batch-clear]")).toBeEnabled()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [320, 375, 1024, 1440]) {
    await page.setViewportSize({ width, height: 812 })
    await expect.poll(() => toolbar.evaluate(el => {
      const bounds = el.getBoundingClientRect()
      return bounds.left > 0 && bounds.right < innerWidth && bounds.bottom < innerHeight &&
        el.scrollWidth === el.clientWidth && [...el.querySelectorAll("button")].every(button => {
          const rect = button.getBoundingClientRect()
          return rect.left >= bounds.left && rect.right <= bounds.right && (innerWidth >= 1024 || rect.height >= 44)
        })
    })).toBe(true)
    await expect.poll(() => list.evaluate(el => {
      const style = getComputedStyle(el)
      const top = document.querySelector('[role="toolbar"]')!.getBoundingClientRect().top
      return style.paddingBottom === style.scrollPaddingBottom && el.getBoundingClientRect().bottom - parseFloat(style.paddingBottom) < top
    })).toBe(true)
  }
  // Virtual rows can revise their measured height after the viewport changes.
  await expect.poll(() => list.evaluate(async el => {
    el.scrollTop = el.scrollHeight
    await new Promise(requestAnimationFrame)
    if (el.scrollHeight - el.scrollTop - el.clientHeight > 1) return false
    const top = document.querySelector('[role="toolbar"]')!.getBoundingClientRect().top
    const cards = [...el.querySelectorAll('[data-movie-card-id]')].map(card => card.getBoundingClientRect())
    return cards.some(rect => rect.bottom > 0 && rect.bottom <= top) && cards.every(rect => rect.bottom <= top)
  })).toBe(true)
  await toolbar.locator("[data-batch-clear]").click()
  await expect(toolbar.locator("[data-batch-clear]")).toBeDisabled()
  await header.last().click()
  await expect(toolbar).toHaveCount(0)
  await expect(list).toHaveCSS("padding-bottom", "0px")
})

async function openFrameGallery(page: Page, splitGroups = false) {
  await page.goto(`${MOCK_BASE_URL}/#/curated-frames`, { waitUntil: "domcontentloaded" })
  const frame = page.locator("[data-router-view-frame]")
  await expect(frame.locator('[data-empty-kind="collection"]')).toBeVisible()
  await expect(page.locator("[data-shell-frame-actions] > *")).toHaveCount(0)
  // Populate this isolated Mock context through the same store as a local capture.
  await page.evaluate(async split => {
    const store = "/src/lib/curated-frames/db.ts"
    const { putCuratedFrame } = await import(store)
    const imageBlob = await new Promise<Blob | null>(resolve => document.createElement("canvas").toBlob(resolve))
    for (let i = 0; i < 24; i++) {
      await putCuratedFrame({
        id: `frame-${i}`, movieId: split && i % 2 ? "movie-2" : "movie-1", title: "Sample", code: "ABC".repeat(60),
        actors: [split && i % 2 ? "Alice" : "Name".repeat(40)], positionSec: i * 15,
        capturedAt: new Date(2026, 0, 1, 0, i).toISOString(), tags: i % 2 ? ["night", "sky"] : ["sky"], imageBlob,
      })
    }
  }, splitGroups)
  await page.reload({ waitUntil: "domcontentloaded" })
}

test("curated frame header supports keyboard grouping and multi-tag filters in macOS chrome", async ({ page }) => {
  await page.addInitScript(() => {
    window.javLibrary = { windowChrome: "macos" }
    localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true }))
  })
  await page.setViewportSize({ width: 1024, height: 768 })
  await openFrameGallery(page)
  const header = page.locator("[data-shell-header]")
  const tabs = header.getByRole("tab")
  await expect(tabs).toHaveCount(3)
  await expect(header).toHaveCSS("height", "54px")
  const image = page.locator(".curated-frames-scroll img").first()
  await expect(image).toBeVisible()
  const back = header.locator("[data-header-back]")
  const row = page.locator(".curated-frames-scroll .frame-row").first()
  expect((await back.boundingBox())!.x).toBe((await row.boundingBox())!.x)
  expect((await image.boundingBox())!.y).toBeGreaterThanOrEqual(66)
  await tabs.first().press("ArrowRight")
  await expect(tabs.nth(1)).toHaveAttribute("aria-selected", "true")
  const toggle = header.locator("[data-curated-tag-filter-toggle]")
  await toggle.click()
  const menu = page.locator("[data-curated-tag-filter-menu]")
  const option = menu.locator('[data-curated-tag-filter-option="night"]')
  await option.click()
  await expect(option).toHaveAttribute("aria-checked", "true")
  await expect(menu.locator("[data-page-count]")).toContainText("12")
  await menu.locator('[data-curated-tag-filter-option="sky"]').press("Space")
  await expect(toggle).toHaveText("2")
  await page.keyboard.press("Escape")
  await expect(toggle).toBeFocused()
  await toggle.click()
  await menu.locator("[data-curated-tag-filter-clear]").click()
  await expect(toggle).toHaveAttribute("aria-pressed", "false")
  await header.locator("[data-library-batch-toggle]").click()
  await expect(header.locator("[data-library-batch-actions] button")).toHaveCount(1)
  await tabs.first().click()
  await header.locator("[data-library-batch-toggle]").click()
  const buttons = header.locator("[data-library-batch-actions] button")
  await expect(buttons).toHaveCount(2)
  await expect(header).toHaveCSS("height", "54px")
  for (const width of [1024, 768]) {
    await page.setViewportSize({ width, height: 812 })
    await expect.poll(() => header.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0)
    for (const button of [...await tabs.all(), toggle, ...await buttons.all()]) {
      await expect(button).toBeInViewport({ ratio: 1 })
      await expect(button).toHaveCSS("height", width >= 1024 ? "36px" : "44px")
    }
  }
  await buttons.last().click()
  await expect(header.locator("[data-library-batch-toggle]")).toBeVisible()
})

test("curated frame actions stay reachable on a narrow screen and at the gallery edge", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 })
  await openFrameGallery(page)
  const frame = page.locator(".curated-frames-scroll img").first()
  await frame.click()
  const dialog = page.getByRole("dialog")
  const close = dialog.locator('[data-slot="dialog-close"]')
  await expect(close).toHaveCSS("width", "44px")
  const exports = dialog.locator('[role="group"][aria-label] button')
  await expect(exports).toHaveCount(3)
  await exports.last().scrollIntoViewIfNeeded()
  for (const button of await exports.all()) {
    await expect(button).toBeInViewport({ ratio: 1 })
    expect(await button.locator("span").evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  }
  await close.click()
  await expect(dialog).toBeHidden()
  const gallery = page.locator(".curated-frames-scroll")
  const rows = gallery.locator(".frame-row")
  // Offscreen rows reserve the same space as loaded cards when the gallery scrolls.
  await expect(rows.last().locator("img")).toHaveCount(0)
  const rowHeight = (await rows.first().boundingBox())!.height
  expect((await rows.last().boundingBox())!.height).toBeCloseTo(rowHeight, 0)
  await gallery.evaluate(el => { el.scrollTop = el.scrollHeight })
  const last = rows.last().locator("img").last()
  await expect(last).toBeInViewport({ ratio: 1 })
  await last.click({ button: "right", position: { x: 110, y: 55 } })
  const menu = page.getByRole("menu")
  await expect(menu).toBeInViewport({ ratio: 1 })
  await expect(menu.getByRole("menuitem").first()).toBeDisabled()
  await page.keyboard.press("Escape")
  await expect(menu).toBeHidden()
})

test("curated frame rows stay in place when entering and leaving batch mode", async ({ page }) => {
  await openFrameGallery(page, true)
  const gallery = page.locator(".curated-frames-scroll")
  const image = gallery.locator("img").first()
  // Offscreen rows keep their space while their images are unmounted.
  const layout = async () => ({
    thumbnail: await image.boundingBox(),
    rows: await gallery.locator("h2, .frame-row").evaluateAll(elements => elements.map(el => {
      const { x, y, width, height } = el.getBoundingClientRect()
      return [x, y, width, height]
    })),
  })
  await expect(image).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [1280, 640, 375]) {
    await page.setViewportSize({ width, height: 920 })
    const isMobile = width < 768
    const viewNames = ["timeline", "actors", "movies"] as const
    if (!isMobile) {
      const tabs = page.locator("[data-shell-frame-tabs]").getByRole("tab")
      await expect(tabs).toHaveCount(3)
      for (const tab of await tabs.all()) {
        await tab.click()
        await expect(image).toBeVisible()
        await page.evaluate(() => new Promise<void>(resolve => {
          requestAnimationFrame(() => requestAnimationFrame(() => resolve()))
        }))
        const before = await layout()
        await page.locator("[data-curated-batch-trigger]").click()
        await expect(page.getByRole("toolbar")).toBeVisible()
        expect(await layout()).toEqual(before)
        await image.click()
        await expect(gallery.locator("[data-frame-batch-toggle]").first()).toHaveAttribute("aria-pressed", "true")
        expect(await layout()).toEqual(before)
        await page.locator("[data-library-batch-actions] button").last().click()
        await expect(page.getByRole("toolbar")).toBeHidden()
        expect(await layout()).toEqual(before)
      }
    } else {
      for (const view of viewNames) {
        await page.locator("[data-shell-mobile-more-trigger]").click()
        await page.locator(`[data-mobile-more-item="frames-view-${view}"]`).click()
        await expect(image).toBeVisible()
        await page.evaluate(() => new Promise<void>(resolve => {
          requestAnimationFrame(() => requestAnimationFrame(() => resolve()))
        }))
        const before = await layout()
        await page.locator("[data-shell-mobile-more-trigger]").click()
        await page.locator('[data-mobile-more-item="frames-batch-manage"]').click()
        await expect(page.getByRole("toolbar")).toBeVisible()
        expect(await layout()).toEqual(before)
        await image.click()
        await expect(gallery.locator("[data-frame-batch-toggle]").first()).toHaveAttribute("aria-pressed", "true")
        expect(await layout()).toEqual(before)
        await page.locator("[data-library-batch-actions] button").last().click()
        await expect(page.getByRole("toolbar")).toBeHidden()
        expect(await layout()).toEqual(before)
      }
    }
  }
})

test("curated frame images toggle selection in batch mode and open details after exit", async ({ page }) => {
  await openFrameGallery(page)
  await page.locator("[data-curated-batch-trigger]").click()
  const gallery = page.locator(".curated-frames-scroll")
  const image = gallery.locator("img").first()
  const dialog = page.getByRole("dialog")
  const toggle = gallery.locator("[data-frame-batch-toggle]").first()
  await expect(gallery.getByRole("checkbox")).toHaveCount(0)
  await image.click()
  await expect(dialog).toBeHidden()
  await expect(toggle).toHaveAttribute("aria-pressed", "true")
  await expect(toggle.locator("..")).toHaveCSS("border-top-width", "1px")
  await page.setViewportSize({ width: 320, height: 640 })
  await expect.poll(() => toggle.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0)
  await image.click({ position: { x: 22, y: 22 } })
  await expect(dialog).toBeHidden()
  await expect(toggle).toHaveAttribute("aria-pressed", "false")
  await toggle.press("Enter")
  await expect(toggle).toHaveAttribute("aria-pressed", "true")
  await toggle.press("Space")
  await expect(page.locator("[data-batch-clear]")).toBeDisabled()
  await page.locator("[data-library-batch-actions] button").last().click()
  await image.click()
  await expect(dialog).toBeVisible()
})

test("curated frames copy only selected IDs in gallery order for external agents", async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("curated-locale", "zh-CN")
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (text: string) => sessionStorage.setItem("clipboard", text) },
    })
  })
  await openFrameGallery(page, true)
  const tabs = page.locator("[data-shell-header]").getByRole("tab")
  const cards = page.locator("[data-frame-batch-toggle]")
  const copy = page.getByRole("button", { name: "复制所选萃取帧 ID" })
  for (const [index, expected] of [
    "frame-23 frame-22 frame-21",
    "frame-23 frame-21 frame-19",
    "frame-23 frame-21 frame-19",
  ].entries()) {
    await tabs.nth(index).click()
    await page.locator("[data-curated-batch-trigger]").click()
    await expect(copy).toBeDisabled()
    await cards.nth(2).click()
    await cards.first().click({ modifiers: ["Shift"] })
    await page.evaluate(() => sessionStorage.removeItem("clipboard"))
    await copy.click()
    expect(await page.evaluate(() => sessionStorage.getItem("clipboard"))).toBe(expected)
    await expect(page.locator('[data-frame-batch-toggle][aria-pressed="true"]')).toHaveCount(3)
  }
  await page.evaluate(() => {
    navigator.clipboard.writeText = async () => { throw new Error("denied") }
    document.execCommand = () => false
  })
  await copy.click()
  await expect(page.getByText("复制失败，请检查剪贴板权限。")).toBeVisible()
})

test("curated frame Shift selection follows gallery order and stays within one actor", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1050 })
  await openFrameGallery(page, true)
  const tabs = page.locator("[data-shell-header]").getByRole("tab")
  const enter = page.locator("[data-curated-batch-trigger]")
  const gallery = page.locator(".curated-frames-scroll")
  const toggles = gallery.locator("[data-frame-batch-toggle]")
  const selected = gallery.locator('[data-frame-batch-toggle][aria-pressed="true"]')
  const images = gallery.locator("img")
  const shift = { modifiers: ["Shift" as const] }

  await enter.click()
  await toggles.nth(4).click()
  await images.nth(1).click(shift)
  await expect(page.getByRole("dialog")).toHaveCount(0)
  await expect(selected).toHaveCount(4)
  await toggles.nth(6).click(shift)
  await expect(selected).toHaveCount(6)
  await page.locator("[data-batch-clear]").click()
  await images.first().click(shift)
  await expect(selected).toHaveCount(1)
  await toggles.nth(21).click(shift)
  await expect(selected).toHaveCount(20)
  await expect(page.getByRole("toolbar").getByRole("alert")).toBeVisible()

  await tabs.nth(1).click()
  await enter.click()
  await images.first().click()
  await images.nth(2).click(shift)
  await expect(selected).toHaveCount(3)
  await toggles.nth(12).click(shift)
  await expect(selected).toHaveCount(3)
  await expect(page.getByRole("toolbar").getByRole("alert")).toBeVisible()

  await tabs.nth(2).click()
  await enter.click()
  await images.nth(10).click()
  await images.nth(13).click(shift)
  await expect(selected).toHaveCount(4)
  await expect(toggles.nth(12)).toHaveAttribute("aria-pressed", "true")
})

test("curated frame groups and batch controls stay inside the gallery gutters", async ({ page }) => {
  await openFrameGallery(page)
  const frame = page.locator("[data-router-view-frame]")
  const gallery = frame.locator(".curated-frames-scroll")
  const bar = frame.getByRole("toolbar")
  const toolbar = page.locator("[data-shell-header]")
  await expect(frame.locator("[data-page-toolbar]")).toHaveCount(0)
  const first = gallery.locator("img").first()
  await expect(first).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [1280, 1024]) {
    await page.setViewportSize({ width, height: 600 })
    await expect.poll(() => gallery.evaluate(el => el.getBoundingClientRect().top)).toBe(0)
    const controls = (await toolbar.boundingBox())!
    const gradient = await frame.locator("[data-page-results]").evaluate(el => getComputedStyle(el, "::before").height)
    expect(parseFloat(gradient)).toBeGreaterThan(controls.y + controls.height)
    await expect(gallery).toHaveCSS("scroll-padding-top", gradient)
    expect((await first.boundingBox())!.y).toBeGreaterThanOrEqual(parseFloat(gradient))
    await gallery.evaluate(el => { el.scrollTop = 210 })
    await expect.poll(() => first.evaluate(el => el.getBoundingClientRect().top)).toBeLessThan(controls.y)
    expect(await toolbar.boundingBox()).toEqual(controls)
    await gallery.evaluate(el => { el.scrollTop = 0 })
  }
  for (const width of [2560, 1440, 375]) {
    await page.setViewportSize({ width, height: 812 })
    const outer = (await frame.boundingBox())!
    const isMobile = width < 768
    const viewKeys = ["timeline", "actors", "movies"] as const
    if (!isMobile) {
      const tabs = toolbar.getByRole("tab")
      await expect(tabs).toHaveCount(3)
      for (const tab of await tabs.all()) {
        await tab.click()
        await expect(gallery.locator("img").first()).toBeVisible()
        // Changing groups exits batch mode.
        await toolbar.locator("[data-curated-batch-trigger]").click()
        await expect(bar).toBeVisible()
        await expect.poll(() => gallery.evaluate(el => el.getBoundingClientRect().top)).toBe(0)
        const bounds = (await bar.boundingBox())!
        expect(bounds.x).toBeGreaterThan(outer.x)
        expect(bounds.x + bounds.width).toBeLessThan(outer.x + outer.width)
        expect(await gallery.boundingBox()).toMatchObject({ x: outer.x, width: outer.width })
        const panel = (await gallery.getByRole("tabpanel").boundingBox())!
        expect((await toolbar.locator("[data-header-back]").boundingBox())!.x).toBe(panel.x)
        expect(panel.x).toBeGreaterThan(outer.x)
        expect(panel.x + panel.width).toBeLessThan(outer.x + outer.width)
        expect(Math.abs(bounds.x + bounds.width / 2 - outer.x - outer.width / 2)).toBeLessThan(1)
        await expect.poll(() => gallery.evaluate(el => parseFloat(getComputedStyle(el).scrollPaddingBottom))).toBeGreaterThan(bounds.height)
        for (const area of [frame.locator('[data-slot="tabs"]'), gallery, bar]) {
          expect(await area.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0)
        }
      }
    } else {
      for (const view of viewKeys) {
        await toolbar.locator("[data-shell-mobile-more-trigger]").click()
        await page.locator(`[data-mobile-more-item="frames-view-${view}"]`).click()
        await expect(gallery.locator("img").first()).toBeVisible()
        await toolbar.locator("[data-shell-mobile-more-trigger]").click()
        await page.locator('[data-mobile-more-item="frames-batch-manage"]').click()
        await expect(bar).toBeVisible()
        await expect.poll(() => gallery.evaluate(el => el.getBoundingClientRect().top)).toBe(0)
        const bounds = (await bar.boundingBox())!
        expect(bounds.x).toBeGreaterThan(outer.x)
        expect(bounds.x + bounds.width).toBeLessThan(outer.x + outer.width)
        expect(await gallery.boundingBox()).toMatchObject({ x: outer.x, width: outer.width })
        const panel = (await gallery.getByRole("tabpanel").boundingBox())!
        expect(panel.x).toBeGreaterThan(outer.x)
        expect(panel.x + panel.width).toBeLessThan(outer.x + outer.width)
        expect(Math.abs(bounds.x + bounds.width / 2 - outer.x - outer.width / 2)).toBeLessThan(1)
        await expect.poll(() => gallery.evaluate(el => parseFloat(getComputedStyle(el).scrollPaddingBottom))).toBeGreaterThan(bounds.height)
        for (const area of [frame.locator('[data-slot="tabs"]'), gallery, bar]) {
          expect(await area.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0)
        }
      }
    }
  }
})

for (const theme of ["dark", "light"]) {
  test(`selected sidebar icon and label use the primary color in ${theme} mode`, async ({ page }) => {
    await page.addInitScript(mode => localStorage.setItem("curated-ui-theme", mode), theme)
    await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
    const sidebar = page.locator("[data-shell-sidebar]")
    const active = sidebar.locator('[data-sidebar-nav-link][aria-current="page"]')
    const colors = await sidebar.evaluate(panel => {
      const sample = document.createElement("span")
      sample.style.backgroundColor = "var(--sidebar-accent)"
      sample.style.color = "var(--primary)"
      panel.append(sample)
      const { backgroundColor, color } = getComputedStyle(sample)
      sample.remove()
      return { backgroundColor, color }
    })
    await expect(active).toHaveCSS("background-color", colors.backgroundColor)
    await expect(active.locator("span > span")).toHaveCSS("color", colors.color)
    await expect(active.locator("svg")).toHaveCSS("color", colors.color)

    await page.locator('[data-sidebar-toggle="desktop"]').click()
    await expect(sidebar.locator('[data-sidebar-compact="true"]')).toBeVisible()
    await expect(active.locator("svg")).toHaveCSS("color", colors.color)
    await expect(active).toHaveCSS("background-color", colors.backgroundColor)
  })
}

for (const deviceScaleFactor of [1, 2]) {
  test.describe(`macOS layout at ${deviceScaleFactor}x`, () => {
    test.use({ deviceScaleFactor, reducedMotion: "reduce" })

    test.beforeEach(async ({ page }) => {
      await page.addInitScript(() => { window.javLibrary = { windowChrome: "macos" } })
    })

    test("movie lists and details scroll to the bottom edge", async ({ page }) => {
      await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
      const list = page.locator("[data-movie-scroll-region]")
      const bottom = (el: Element) => el.getBoundingClientRect().bottom
      for (const width of [960, 1280]) {
        await page.setViewportSize({ width, height: 800 })
        await expect.poll(() => list.evaluate(bottom)).toBe(800)
      }

      await page.locator("[data-library-batch-toggle]").click()
      const bar = page.locator("[data-router-view-frame]").getByRole("toolbar")
      await expect(bar).toBeVisible()
      await expect.poll(() => list.evaluate(bottom)).toBe(800)
      const bounds = (await bar.boundingBox())!
      expect(bounds.y + bounds.height).toBeLessThan(800)
      await expect.poll(() => list.evaluate(el => parseFloat(getComputedStyle(el).paddingBottom))).toBeGreaterThan(800 - bounds.y)

      await page.goto(`${MOCK_BASE_URL}/#/detail/mkb-100`, { waitUntil: "domcontentloaded" })
      await expect(page.locator("[data-detail-media-column]")).toBeVisible()
      for (const width of [1280, 960]) {
        await page.setViewportSize({ width, height: 800 })
        await expect.poll(() => page.locator(".shell-scroll").evaluate(bottom)).toBe(800)
      }
    })

    test("page content starts 12px below the sidebar without moving the window controls", async ({ page }) => {
      const sidebar = page.locator("[data-shell-sidebar]")
      const header = page.locator("[data-shell-header]")
      const toggle = page.locator('[data-sidebar-toggle="desktop"]')
      for (const [path, selector] of [
        ["/", "[data-home-hero-stage]"],
        ["/library", '[data-movie-scroll-region] [data-index="0"] [data-movie-card-id]:visible'],
        ["/actors", "[data-actor-grid]"],
        ["/actors?actorView=compact", "[data-actor-grid]"],
        ["/trash", "[data-movie-scroll-region] [data-media-empty-state]"],
      ] as const) {
        await page.goto(`${MOCK_BASE_URL}/#${path}`, { waitUntil: "domcontentloaded" })
        const first = page.locator(selector).first()
        await expect(first).toBeInViewport()
        for (const expanded of [true, false]) {
          await expect(toggle).toHaveAttribute("aria-expanded", String(expanded))
          const top = (await sidebar.boundingBox())!.y
          expect(top).toBe(54)
          expect((await header.boundingBox())!.height).toBe(top)
          await expect.poll(() => first.evaluate(el => el.getBoundingClientRect().top)).toBe(top + 12)
          await toggle.click()
        }
      }
    })
  })
}

test("macOS keeps the sidebar toggle beside the native window buttons", async ({ page }) => {
  await page.addInitScript(() => { window.javLibrary = { windowChrome: "macos" } })
  await page.setViewportSize({ width: 1024, height: 700 })
  await page.goto(`${MOCK_BASE_URL}/#/curated-frames`, { waitUntil: "domcontentloaded" })
  const sidebar = page.locator("[data-shell-sidebar]")
  const toggle = page.locator('[data-sidebar-toggle="desktop"]')
  const back = page.locator("[data-shell-header] a")
  await expect(toggle).toBeVisible()
  const bounds = (await toggle.boundingBox())!
  // Electron places the first native button at (24, 20), with its center at y=27.
  expect(bounds.x).toBeGreaterThan(80)
  expect(bounds.y + bounds.height / 2).toBe(27)
  await expect(toggle).toHaveCSS("-webkit-app-region", "no-drag")
  const fullWidth = (await sidebar.boundingBox())!.width
  for (const expanded of [false, true]) {
    await toggle.click()
    await expect(toggle).toHaveAttribute("aria-expanded", String(expanded))
    if (expanded) await expect(sidebar).toHaveCSS("width", `${fullWidth}px`)
    else await expect.poll(() => sidebar.evaluate(el => el.offsetWidth)).toBeLessThan(80)
    expect((await sidebar.boundingBox())!.y).toBeGreaterThan(bounds.y + bounds.height)
    expect(await toggle.boundingBox()).toEqual(bounds)
    const search = (await page.locator("[data-library-search-trigger]").boundingBox())!
    expect((await back.boundingBox())!.x).toBeGreaterThan(search.x + search.width)
  }
  await page.setViewportSize({ width: 960, height: 700 })
  await expect(toggle).toHaveCount(0)
  expect((await page.locator("[data-shell-header]").boundingBox())!.y).toBe(40)
  const menu = page.locator("[data-mobile-menu-trigger]")
  await menu.click()
  await expect(page.locator("[data-shell-mobile-drawer] [data-sidebar-brand-link]")).toBeInViewport()
})

test("sidebar centers the visible brand and leaves room for keyboard focus", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await page.goto(`${MOCK_BASE_URL}/#/curated-frames`, { waitUntil: "domcontentloaded" })
  const sidebar = page.locator("[data-shell-sidebar]")
  const brand = sidebar.locator("[data-sidebar-brand-link]")
  const active = sidebar.locator("[data-sidebar-nav-link].glass-selected")
  await expect(active).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  await expect(brand).toHaveText("Curated Web")
  await expect(brand.locator("img")).toHaveCount(0)
  await expect.poll(() => brand.evaluate(link => {
    const panel = link.closest("[data-shell-sidebar]")!.getBoundingClientRect()
    const rect = link.getBoundingClientRect()
    return Math.abs((rect.left + rect.right - panel.left - panel.right) / 2)
  })).toBeLessThan(1)
  for (const compact of [false, true]) {
    if (compact) {
      await page.locator('[data-sidebar-toggle="desktop"]').click()
      await expect(brand).toHaveCount(0)
    }
    await sidebar.locator("[data-sidebar-nav-link]").first().focus()
    await page.keyboard.press("Tab")
    await active.focus()
    await expect(active).toHaveCSS("box-shadow", /2px/)
    const scroll = (await sidebar.locator(".app-sidebar-scroll").boundingBox())!
    const link = (await active.boundingBox())!
    expect(link.x - scroll.x).toBeGreaterThanOrEqual(2)
    expect(scroll.x + scroll.width - link.x - link.width).toBeGreaterThanOrEqual(2)
  }
})
