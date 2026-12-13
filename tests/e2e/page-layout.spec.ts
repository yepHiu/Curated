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
