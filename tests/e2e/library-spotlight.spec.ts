import { expect, test } from "@playwright/test"

const base = "http://127.0.0.1:4173/#"

test("spotlight previews without navigating, then opens an exact series or a movie", async ({ page }) => {
  await page.goto(`${base}/library`, { waitUntil: "domcontentloaded" })
  const trigger = page.locator("[data-library-search-trigger]")
  const input = page.locator("[data-library-spotlight] input")
  const active = page.getByRole("option", { selected: true })
  await trigger.click()
  await expect(input).toBeFocused()
  await input.fill("mkb")
  await expect(active).toHaveAttribute("data-search-kind", "series")
  await expect(page).toHaveURL(`${base}/library`)
  await input.press("Escape")
  await expect(trigger).toBeFocused()
  await page.keyboard.press("Control+k")
  await expect(input).toHaveValue("")
  await input.fill("mkb")
  await input.press("Enter")
  await expect(page).toHaveURL(/library\?q=series(:|%3A)MKB/)
  const chip = page.locator('[data-library-filter-chip="q"]')
  await expect(chip).toContainText("MKB")
  await expect(page.locator('[data-movie-card-id]:visible').first()).toHaveAttribute("data-movie-card-id", /^mkb-/)
  await expect(page.locator('[data-movie-card-id]:visible:not([data-movie-card-id^="mkb-"])')).toHaveCount(0)
  await chip.click()
  await expect(page).toHaveURL(`${base}/library`)
  await trigger.click()
  await input.fill("mkb100")
  await expect(active).toContainText("Midnight Kiss Broadcast")
  await active.click()
  await expect(page).toHaveURL(/detail\/mkb-100/)
  await expect(page.locator("[data-library-spotlight]")).toHaveCount(0)
})

test("spotlight opens actor and tag filters, with a plain search fallback", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto(`${base}/`, { waitUntil: "domcontentloaded" })
  const trigger = page.locator("[data-library-search-trigger]")
  const input = page.locator("[data-library-spotlight] input")
  await trigger.click()
  await input.fill("mnkz")
  await page.locator('[data-search-kind="actor"]').filter({ hasText: "Mina Kaze" }).click()
  await expect(page).toHaveURL(/library\?actor=Mina(\+|%20)Kaze/)
  await trigger.click()
  await input.fill("Drama")
  await input.press("Enter")
  await expect(page).toHaveURL(/library\?tag=Drama/)
  await trigger.click()
  await input.fill("mkb")
  await input.press("ArrowUp")
  await input.press("Enter")
  await expect(page).toHaveURL(/library\?q=mkb/)
})

test("only movie lists own the four header tools across route and viewport changes", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  const header = page.locator("[data-shell-header]")
  const tools = header.locator("[data-library-saved-view-actions] > button")
  for (const path of ["library?tag=Drama&year=2025", "fc2", "favorites"]) {
    await page.goto(`${base}/${path}`, { waitUntil: "domcontentloaded" })
    await expect(page).toHaveURL(`${base}/${path}`)
    await expect(tools).toHaveCount(4)
    for (const width of [1280, 1024, 768, 640, 375, 320]) {
      await page.setViewportSize({ width, height: 800 })
      await expect.poll(() => tools.evaluateAll(buttons => buttons.length === 4 && buttons.every(button => {
        const rect = button.getBoundingClientRect()
        const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
        return rect.left >= 0 && rect.right <= innerWidth && button.contains(target) &&
          (innerWidth >= 1024 || (rect.height >= 44 && rect.width >= 44))
      }))).toBe(true)
    }
  }
  for (const path of ["actors", "trash", ""]) {
    await page.goto(`${base}/${path}`, { waitUntil: "domcontentloaded" })
    await expect(header.locator("[data-shell-movie-tools]")).toHaveCount(0)
  }
})

test("spotlight keeps the capsule fixed above a separate scrolling results panel", async ({ page }) => {
  await page.goto(`${base}/library`, { waitUntil: "domcontentloaded" })
  await page.locator("[data-library-search-trigger]").click()
  const dialog = page.locator("[data-library-spotlight]")
  const bar = dialog.locator("[data-spotlight-bar]")
  const panel = dialog.locator("[data-spotlight-results]")
  const input = bar.getByRole("combobox")
  await expect(input).toBeFocused()
  await expect(dialog).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
  await expect(dialog).toHaveCSS("backdrop-filter", "none")
  await expect(dialog).toHaveCSS("border-top-width", "0px")
  await dialog.evaluate(el => Promise.all(el.getAnimations().map(animation => animation.finished)))
  for (const width of [1280, 375]) {
    await page.setViewportSize({ width, height: 560 })
    await expect(panel).toBeHidden()
    const initial = (await bar.boundingBox())!
    expect(await bar.evaluate(el => parseFloat(getComputedStyle(el).borderRadius))).toBeGreaterThanOrEqual(initial.height / 2)
    await input.fill("mi")
    await expect(panel).toBeVisible()
    const results = (await panel.boundingBox())!
    expect(results.x).toBe(initial.x)
    expect(results.width).toBe(initial.width)
    expect(results.y - initial.y - initial.height).toBe(12)
    await input.press("ArrowUp")
    await expect.poll(() => panel.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    expect(await bar.boundingBox()).toEqual(initial)
    await input.fill("")
    await expect(panel).toBeHidden()
    expect(await bar.boundingBox()).toEqual(initial)
  }
})
