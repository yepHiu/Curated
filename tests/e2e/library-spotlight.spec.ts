import { expect, test, type Page } from "@playwright/test"

const base = "http://127.0.0.1:4173/#"

test("spotlight closes on the backdrop and in the gap between panels without navigating", async ({ page }) => {
  await page.goto(`${base}/library`, { waitUntil: "domcontentloaded" })
  const trigger = page.locator("[data-library-search-trigger]")
  const dialog = page.locator("[data-library-spotlight]")
  const input = dialog.getByRole("combobox")
  await trigger.click()
  await expect(input).toBeFocused()
  await page.locator('[data-slot="dialog-overlay"]').click({ position: { x: 20, y: 200 } })
  await expect(dialog).toBeHidden()
  await expect(trigger).toBeFocused()

  await trigger.click()
  await input.click()
  await input.fill("mkb")
  const panel = dialog.locator("[data-spotlight-results]")
  await panel.getByRole("presentation").first().click()
  await expect(input).toHaveValue("mkb")
  const bar = (await dialog.locator("[data-spotlight-bar]").boundingBox())!
  const results = (await panel.boundingBox())!
  await page.mouse.click(bar.x + bar.width / 2, (bar.y + bar.height + results.y) / 2)
  await expect(dialog).toBeHidden()
  await expect(trigger).toBeFocused()
  await expect(page).toHaveURL(`${base}/library`)
})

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

async function expectRightAlignedMovieTools(page: Page) {
  const tools = page.locator("[data-shell-header] [data-library-saved-view-actions] > button")
  await expect.poll(() => tools.evaluateAll(buttons => {
    const group = document.querySelector("[data-shell-actions]")
    if (!group || buttons.length !== 4) return false
    const bounds = group.getBoundingClientRect()
    const media = group.querySelector("[data-import-trigger]")?.getBoundingClientRect()
    const theme = group.querySelector("[data-theme-toggle]")?.getBoundingClientRect()
    if (innerWidth - bounds.right > 28 || !media || !theme || media.top !== theme.top) return false
    const first = buttons[0]!.getBoundingClientRect()
    let right = first.left
    return buttons.every(button => {
      const rect = button.getBoundingClientRect()
      const gap = rect.left - right
      right = rect.right
      const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)
      return gap >= 0 && gap <= 8 && rect.top === first.top && rect.right <= innerWidth &&
        rect.width === rect.height && group.contains(button) && button.contains(target) &&
        getComputedStyle(button).borderWidth === "0px" &&
        button.hasAttribute("aria-label") && /^\d*$/.test(button.textContent?.trim() ?? "") &&
        (innerWidth >= 1024 || rect.width >= 44)
    })
  })).toBe(true)
}

test("macOS keeps the movie tools in the right group as the sidebar toggles", async ({ page }) => {
  await page.addInitScript(() => { window.javLibrary = { windowChrome: "macos" } })
  await page.goto(`${base}/library?tag=Drama&sort=code`, { waitUntil: "domcontentloaded" })
  for (const expanded of [true, false]) {
    const toggle = page.locator('[data-sidebar-toggle="desktop"]')
    await expect(toggle).toHaveAttribute("aria-expanded", String(expanded))
    await expectRightAlignedMovieTools(page)
    await page.locator("[data-library-filter-chip]").click({ trial: true })
    if (expanded) await toggle.click()
  }
})

test("only movie lists own the four header tools across route and viewport changes", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  const header = page.locator("[data-shell-header]")
  for (const path of ["library?tag=Drama&year=2025", "fc2", "favorites"]) {
    await page.goto(`${base}/${path}`, { waitUntil: "domcontentloaded" })
    await expect(page).toHaveURL(`${base}/${path}`)
    for (const width of [1440, 1280, 1024, 768, 640, 375, 320]) {
      await page.setViewportSize({ width, height: 800 })
      await expectRightAlignedMovieTools(page)
    }
  }
  for (const path of ["actors", "trash", ""]) {
    await page.goto(`${base}/${path}`, { waitUntil: "domcontentloaded" })
    await expect(header.locator("[data-shell-movie-tools], [data-shell-movie-actions]")).toHaveCount(0)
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
