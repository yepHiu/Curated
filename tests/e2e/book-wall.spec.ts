import { expect, test } from "@playwright/test"

const base = "http://127.0.0.1:4173/#/"

for (const kind of ["photos", "comics"] as const) {
  const item = kind === "photos" ? "photo" : "comic"
  test(kind + " adapts grid density and restores the sorted wall and scroll position", async ({ page }) => {
    await page.route("https://picsum.photos/**", route => route.fulfill({
      contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" width="360" height="512"/>',
    }))
    await page.goto(base + "settings?section=" + kind)
    await page.getByRole("switch", { name: "Enable " + kind }).click()
    const wall = base + kind + "?sort=fileName"
    await page.goto(wall)
    const cards = page.locator("[data-" + item + "-card]")
    await expect(cards).toHaveCount(3)
    for (const width of [1440, 768, 414, 390, 320]) {
      await page.setViewportSize({ width, height: 640 })
      await expect.poll(() => cards.evaluateAll(nodes => {
        const top = nodes[0]!.getBoundingClientRect().y
        return nodes.filter(node => node.getBoundingClientRect().y === top).length
      })).toBe(width === 320 ? 1 : width <= 414 ? 2 : 3)
      if (width === 390) await expect(cards.first()).toHaveCSS("width", "173px")
      await expect.poll(() => page.locator("[data-book-card-tags]").evaluateAll(rows => rows.every(row => row.scrollWidth <= row.clientWidth))).toBe(true)
    }
    await page.emulateMedia({ contrast: "more" })
    await expect(cards.first()).toHaveCSS("backdrop-filter", "none")
    await expect.poll(() => cards.first().evaluate(node => getComputedStyle(node).backgroundColor.includes(" / "))).toBe(false)
    const scroll = page.locator("[data-" + item + "-grid-scroller]")
    await cards.last().scrollIntoViewIfNeeded()
    const top = await scroll.evaluate(el => el.scrollTop)
    expect(top).toBeGreaterThan(0)
    await cards.last().click()
    await page.locator("[data-header-back]").click()
    await expect(page).toHaveURL(wall)
    await expect(scroll).toHaveJSProperty("scrollTop", top)
  })
}
