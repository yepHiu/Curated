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

test("actor and studio filters stay in the header without pushing down the first poster", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  const first = page.locator('[data-movie-scroll-region] [data-index="0"] [data-movie-card-id]:visible').first()
  for (const width of [1280, 375]) {
    await page.setViewportSize({ width, height: 800 })
    const container = width < 768 ? "[data-shell-mobile-chips]" : "[data-shell-header]"
    const actor = page.locator(`${container} [data-library-filter-chip^="actor:"]`)
    const studio = page.locator(`${container} [data-library-filter-chip^="studio:"]`)
    await page.goto(`${base}/library`)
    await expect(first).toBeInViewport()
    const top = (await first.boundingBox())!.y
    await page.goto(`${base}/library?actor=Mina+Kaze&studio=Velvet+North`)
    await expect(actor).toContainText("Mina Kaze")
    await expect(studio).toContainText("Velvet North")
    await expect(first).toBeInViewport()
    if (width >= 768) {
      await expect.poll(async () => (await first.boundingBox())?.y).toBe(top)
    } else {
      expect((await page.locator("[data-shell-header]").boundingBox())!.height).toBeLessThanOrEqual(64)
    }
    await studio.click()
    await expect(studio).toHaveCount(0)
    await expect(actor).toBeVisible()
    if (width >= 768) {
      await expect.poll(async () => (await first.boundingBox())?.y).toBe(top)
    }
    await actor.click()
    await expect(page).toHaveURL(`${base}/library`)
  }
})

async function expectRightAlignedMovieTools(page: Page) {
  const tools = page.locator("[data-shell-header] [data-library-saved-view-actions] > button")
  await expect.poll(() => tools.evaluateAll(buttons => {
    const group = document.querySelector("[data-shell-actions]")
    if (!group || buttons.length !== 4) return false
    const bounds = group.getBoundingClientRect()
    const media = document.querySelector("[data-shell-header] [data-import-menu].glass-control")
    const divider = group.querySelector('[data-slot="separator"]')?.getBoundingClientRect()
    const globals = group.querySelector("[data-shell-global-actions]")?.getBoundingClientRect()
    if (innerWidth - bounds.right > 28 || bounds.right > innerWidth || !media || group.contains(media) || !divider || !globals) return false
    const add = media.getBoundingClientRect()
    if (add.bottom > bounds.top && (add.right >= bounds.left || add.top !== bounds.top)) return false
    const first = buttons[0]!.getBoundingClientRect()
    const last = buttons[3]!.getBoundingClientRect()
    if (globals.top === first.top) {
      if (divider.width !== 1 || divider.left <= last.right || divider.right >= globals.left ||
        divider.top <= bounds.top || divider.bottom >= bounds.bottom) return false
    } else if (divider.height !== 1 || divider.top <= last.bottom || divider.bottom >= globals.top) return false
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

test("the separate import capsule and grouped tools fit with specialist AI enabled", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true })))
  await page.goto(`${base}/library`, { waitUntil: "domcontentloaded" })
  const actions = page.locator("[data-shell-actions]")
  await expect(actions.locator("[data-library-sort-toggle] + [data-library-batch-toggle] + [data-library-saved-views-toggle]")).toHaveCount(1)
  await expect(actions.locator("[data-agent-entry]")).toHaveCount(0)
  await expect(actions.locator("[data-shell-global-actions] [data-notification-trigger] + [data-theme-toggle]")).toHaveCount(1)
  for (const width of [1280, 768]) {
    await page.setViewportSize({ width, height: 800 })
    await expectRightAlignedMovieTools(page)
  }
  await page.setViewportSize({ width: 375, height: 800 })
  await expect(actions.locator("[data-shell-mobile-more-trigger]")).toBeInViewport({ ratio: 1 })
  await actions.locator("[data-shell-mobile-more-trigger]").click()
  await page.locator('[data-mobile-more-item="library-batch-manage"]').click()
  await expect(actions.locator('[data-slot="separator"]')).toHaveCount(0)
  await expect(actions.locator("[data-shell-mobile-more-trigger]")).toBeInViewport()
})

test("batch controls match the adjacent header buttons and capsules", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await page.goto(`${base}/library`, { waitUntil: "domcontentloaded" })
  const header = page.locator("[data-shell-header]")
  const toggle = header.locator("[data-library-batch-toggle]")
  const buttons = header.locator("[data-library-batch-actions] button")
  for (const width of [1440, 1024, 768]) {
    await page.setViewportSize({ width, height: 800 })
    const height = (await header.locator("[data-theme-toggle]").boundingBox())!.height
    await expect(toggle).toHaveCSS("height", `${height}px`)
    await toggle.click()
    await expect(buttons).toHaveCount(2)
    const capsule = (await header.locator("[data-import-menu]").boundingBox())!
    for (const button of await buttons.all()) {
      await expect(button).toHaveCSS("height", `${height}px`)
      const bounds = await button.evaluate(el => el.closest(".glass-control")!.getBoundingClientRect().toJSON())
      expect(bounds.height).toBe(capsule.height)
    }
    await buttons.last().click()
  }
})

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
    for (const width of [1440, 1280, 1024, 768]) {
      await page.setViewportSize({ width, height: 800 })
      await expectRightAlignedMovieTools(page)
    }
    for (const width of [375, 320]) {
      await page.setViewportSize({ width, height: 800 })
      await expect(header.locator("[data-shell-mobile-more-trigger]")).toBeInViewport({ ratio: 1 })
    }
  }
  await page.goto(`${base}/trash`, { waitUntil: "domcontentloaded" })
  await expect(header.locator("[data-shell-movie-actions] button")).toHaveCount(1)
  await expect(header.locator("[data-library-search-trigger], [data-library-saved-view-actions]")).toHaveCount(0)
  for (const path of ["actors", ""]) {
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

test("actor sort and layout share the header and retain the current search", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true })))
  await page.goto(`${base}/actors?actorsQ=Mina`)
  const tools = page.locator("[data-shell-actions] [data-actor-actions]")
  const sort = tools.locator("[data-actor-sort-toggle]")
  const grid = page.locator("[data-actor-grid]")
  await expect(grid).toHaveAttribute("data-actor-layout", "wall")
  await expect(page.locator("[data-actors-page] h1")).toHaveClass(/sr-only/)
  await expect(page.locator("[data-actors-page] [data-actor-actions]")).toHaveCount(0)
  await expect(tools.getByRole("radio").first()).toBeChecked()
  await sort.click()
  const choices = page.getByRole("menuitemradio")
  await expect(choices.first()).toBeChecked()
  await choices.last().click()
  await expect(page).toHaveURL(/actorSort=name/)
  await tools.locator("label").last().click()
  await expect(grid).toHaveAttribute("data-actor-layout", "compact")
  await expect(grid.getByRole("button")).toHaveCount(2)
  await expect(grid.getByRole("button").first()).toContainText("Mina Kaze")
  await page.reload()
  await expect(tools.getByRole("radio").last()).toBeChecked()
  await expect(sort).toHaveAttribute("aria-pressed", "true")
  for (const width of [320, 375, 1024, 1440]) {
    await page.setViewportSize({ width, height: 800 })
    await expect(tools).toBeInViewport({ ratio: 1 })
    if (width >= 768) {
      await expect(page.locator("[data-theme-toggle]")).toBeInViewport({ ratio: 1 })
    } else {
      await expect(page.locator("[data-shell-mobile-more-trigger]")).toBeInViewport({ ratio: 1 })
    }
    await expect.poll(async () => {
      const header = await page.locator("[data-shell-header]").boundingBox()
      const first = await grid.boundingBox()
      return !!header && !!first && first.y >= header.y + header.height - 1
    }).toBe(true)
  }
  await tools.getByRole("radio").last().press("ArrowLeft")
  await expect(grid).toHaveAttribute("data-actor-layout", "wall")
  await sort.click()
  await expect(choices.last()).toBeChecked()
  await choices.first().click()
  await expect(page).toHaveURL(`${base}/actors?actorsQ=Mina`)
  await grid.getByRole("button", { name: /Mina Kaze/ }).click()
  await expect(page.locator("[data-actor-detail-page]")).toBeVisible()
  await expect(tools).toHaveCount(0)
})

test("actor search previews only actors, cancels and opens the selected profile", async ({ page }) => {
  await page.goto(`${base}/actors`, { waitUntil: "domcontentloaded" })
  const trigger = page.locator("[data-library-search-trigger]")
  const input = page.locator("[data-library-spotlight] input")
  await expect(trigger).toBeVisible()
  await expect(page.locator('[data-shell-header] input:not([type="radio"])')).toHaveCount(0)
  await page.keyboard.press("Meta+k")
  await expect(input).toBeFocused()
  await input.fill("Mina")
  const match = page.getByRole("option", { selected: true })
  await expect(match).toContainText("Mina Kaze")
  await expect(page.locator('[data-search-kind]:not([data-search-kind="actors"])')).toHaveCount(0)
  await expect(page).toHaveURL(`${base}/actors`)
  await page.mouse.click(15, 220)
  await expect(trigger).toBeFocused()
  await trigger.click()
  await expect(input).toHaveValue("")
  await input.fill("Mina")
  await expect(match).toContainText("Mina Kaze")
  await input.press("ArrowUp")
  await input.press("Enter")
  await expect(page).toHaveURL(`${base}/actors?actorsQ=Mina`)
  await expect(page.locator("[data-actor-grid] button").first()).toContainText("Mina Kaze")
  await trigger.click()
  await expect(input).toHaveValue("Mina")
  await input.fill("other")
  await input.press("Escape")
  await expect(page.locator("[data-page-search-chip]")).toHaveText("Mina")
  await page.locator("[data-page-search-chip]").click()
  await expect(page).toHaveURL(`${base}/actors`)
  await trigger.click()
  await input.fill("Mina")
  await expect(match).toContainText("Mina Kaze")
  await input.press("Enter")
  await expect(page).toHaveURL(`${base}/actors/Mina%20Kaze`)
})

for (const [name, q, title, id] of [
  ["comics", "rain", "Rain Garden Chapter 01", "mock-comic-2"],
  ["photos", "summer", "Summer Frame", "mock-photo-1"],
]) {
  test(`${name} search respects list filters, restores the keyword and opens a book`, async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${base}/settings?section=${name}`, { waitUntil: "domcontentloaded" })
    const enable = page.getByRole("switch", { name: `Enable ${name}` })
    await enable.click()
    await expect(enable).toBeChecked()
    const url = `${base}/${name}?sort=fileName`
    await page.goto(url, { waitUntil: "domcontentloaded" })
    const trigger = page.locator("[data-library-search-trigger]")
    const input = page.locator("[data-library-spotlight] input")
    await trigger.click()
    await input.fill(q)
    const result = page.getByRole("option").filter({ hasText: title })
    await expect(result).toBeVisible()
    await expect(page).toHaveURL(url)
    await input.press("ArrowUp")
    await input.press("Enter")
    await expect(page).toHaveURL(`${url}&q=${q}`)
    await trigger.click()
    await expect(input).toHaveValue(q)
    await result.click()
    await expect(page).toHaveURL(`${base}/${name}/${id}`)
  })
}

for (const [path, filter, key] of [["wishlist", "status=all", "q"], ["curated-frames", "cft=pose", "cfq"]]) {
  test(`${path} searches within its own filters and can clear just the keyword`, async ({ page }) => {
    const url = `${base}/${path}?${filter}`
    await page.goto(url, { waitUntil: "domcontentloaded" })
    const trigger = page.locator("[data-library-search-trigger]")
    await expect(trigger).toBeVisible()
    await page.keyboard.press("Control+k")
    const input = page.locator("[data-library-spotlight] input")
    await input.fill("unmatched")
    await expect(page.locator("[data-spotlight-results] [role=status]")).toHaveText("No matches")
    await expect(page).toHaveURL(url)
    await input.press("Enter")
    await expect(page).toHaveURL(`${url}&${key}=unmatched`)
    await page.setViewportSize({ width: 320, height: 812 })
    const chip = page.locator("[data-page-search-chip]")
    expect((await chip.boundingBox())!.width).toBeGreaterThanOrEqual(44)
    await chip.click()
    await expect(page).toHaveURL(url)
  })
}
