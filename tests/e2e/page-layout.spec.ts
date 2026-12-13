import { expect, test } from "@playwright/test"

const MOCK_BASE_URL = "http://127.0.0.1:4173"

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
