import { expect, test } from "@playwright/test"

const MOCK_BASE_URL = "http://127.0.0.1:4173"

test("home scrolls beneath fixed search controls without decorative highlights", async ({ page }) => {
  await page.goto(`${MOCK_BASE_URL}/#/`, { waitUntil: "domcontentloaded" })
  const search = page.locator('[data-shell-header] [data-library-search-trigger]')
  const hero = page.locator("[data-home-hero-stage]")
  const region = page.locator("[data-home-scroll-region]")
  await expect(hero).toBeVisible()
  await expect(page.locator("[data-slot=card]").first()).toHaveCSS("backdrop-filter", "none")
  await expect(page.locator("body")).toHaveCSS("background-image", "none")
  const initial = await search.boundingBox()
  expect(initial).not.toBeNull()
  await region.evaluate(el => { el.scrollTop = 200 })
  await expect.poll(() => hero.evaluate(el => el.getBoundingClientRect().top)).toBeLessThan(0)
  await expect(search).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
  await expect(search).toHaveCSS("backdrop-filter", "none")
  await search.hover()
  await expect(search).toHaveCSS("background-image", "none")
  await expect(search).not.toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
  expect(await search.boundingBox()).toEqual(initial)
  await search.click()
  await expect(search).toHaveCSS("backdrop-filter", /^blur\([\d.]+px\)$/)
  await page.getByRole("combobox").fill("mkb")
  const results = page.locator("#library-search-suggest-list")
  await expect(results).toBeVisible()
  await expect(results).toHaveCSS("background-image", "none")
  await page.keyboard.press("Escape")
  await expect(results).toBeHidden()
})

test("library cards scroll under a single desktop header and its gradient", async ({ page }) => {
  await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
  const region = page.locator("[data-movie-scroll-region]")
  const search = page.locator('[data-shell-header] [data-library-search-trigger]')
  const sort = page.locator("[data-library-sort-toggle]")
  const firstRow = region.locator('[data-index="0"] [data-movie-card-id]:visible').first()
  await expect(firstRow).toBeInViewport()
  await page.evaluate(() => document.fonts.ready)
  const searchBox = await search.boundingBox()
  const sortBox = (await sort.boundingBox())!
  expect(Math.abs(searchBox!.y - sortBox.y)).toBeLessThan(2)
  await expect(page.locator("[data-router-view-frame] [data-page-toolbar]")).toHaveCount(0)
  expect((await firstRow.boundingBox())!.y).toBeGreaterThan(sortBox.y + sortBox.height)
  expect((await region.boundingBox())!.y).toBe(0)
  const mask = await page.locator("[data-page-results]").evaluate(el => {
    const style = getComputedStyle(el, "::before")
    return { image: style.backgroundImage, height: parseFloat(style.height), events: style.pointerEvents }
  })
  expect(mask.image).toContain("linear-gradient")
  expect(mask.height).toBeGreaterThan(sortBox.y + sortBox.height)
  expect(mask.events).toBe("none")

  await region.evaluate(el => { el.scrollTop = 200 })
  await expect.poll(() => firstRow.evaluate(el => el.getBoundingClientRect().top)).toBeLessThan(0)
  expect(await search.boundingBox()).toEqual(searchBox)
  expect(await sort.boundingBox()).toEqual(sortBox)
  await expect(page.locator("[data-shell-actions]")).toHaveCSS("backdrop-filter", /^blur\([\d.]+px\)$/)
  await sort.click()
  await expect(page.locator("[data-library-sort-menu]")).toBeVisible()
  await page.keyboard.press("Escape")
  await page.locator("[data-library-batch-toggle]").click()
  await expect(region.locator("[data-movie-batch-toggle]:visible").first()).toBeVisible()

  await page.setViewportSize({ width: 375, height: 812 })
  await expect.poll(() => region.evaluate(el => parseFloat(getComputedStyle(el).paddingTop))).toBeGreaterThan(0)
  await expect(page.locator("[data-shell-actions]")).toHaveCSS("backdrop-filter", /^blur\([\d.]+px\)$/)
})

for (const [path, content, control] of [
  ["/detail/mkb-100", "[data-detail-media-column]", "a"],
  ["/actors", "[data-actor-grid]", "[data-library-search-trigger]"],
  ["/actors/Mina%20Kaze", "[data-actor-detail-page] [data-slot=card]", "a"],
] as const) {
  test(`${path} scrolls under the desktop header and clears it on narrow screens`, async ({ page }) => {
    await page.setViewportSize({ width: 1024, height: 420 })
    await page.goto(`${MOCK_BASE_URL}/#${path}`, { waitUntil: "domcontentloaded" })
    const header = page.locator("[data-shell-header]")
    const action = header.locator(control).first()
    const region = page.locator(".shell-scroll")
    const first = page.locator(content).first()
    await expect(first).toBeVisible()
    await page.evaluate(() => document.fonts.ready)
    const initial = await action.boundingBox()
    const height = (await header.boundingBox())!.height
    expect((await first.boundingBox())!.y).toBeGreaterThanOrEqual(height)
    expect((await region.boundingBox())!.y).toBe(0)
    await expect(header).toHaveCSS("background-image", /linear-gradient/)
    if (path === "/actors") await expect(action).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
    else await expect(action).toHaveCSS("backdrop-filter", /blur/)
    await region.evaluate(el => { el.scrollTop = 160 })
    await expect.poll(() => first.evaluate(el => el.getBoundingClientRect().top)).toBeLessThan(height)
    expect(await action.boundingBox()).toEqual(initial)
    await action.click({ trial: true })

    await page.setViewportSize({ width: 375, height: 812 })
    await expect(header).toHaveCSS("background-image", /linear-gradient/)
    await expect.poll(async () => (await region.boundingBox())?.y).toBe(0)
    await expect.poll(() => region.evaluate(el => parseFloat(getComputedStyle(el).paddingTop))).toBeGreaterThanOrEqual((await header.boundingBox())!.height - 1)
  })
}

test("a floating dialog uses an opaque surface with increased contrast", async ({ page }) => {
  await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
  await page.locator("[data-import-trigger]").click()
  const dialog = page.locator('[data-slot="dialog-content"]')
  await expect(dialog).toBeVisible()
  await expect(dialog).toHaveCSS("background-image", "none")
  await expect(dialog).toHaveCSS("backdrop-filter", /^blur\([\d.]+px\)$/)
  await page.emulateMedia({ contrast: "more" })
  await expect(dialog).toHaveCSS("backdrop-filter", "none")
  await expect(dialog).toHaveCSS("background-color", /^rgb\(/)
  await page.keyboard.press("Escape")
  await expect(dialog).toBeHidden()
  await expect(page.locator("[data-import-trigger]")).toBeFocused()
})
