import { expect, test, type Page } from "@playwright/test"

const base = "http://127.0.0.1:4173/#"

/** 通过设置启用对应的 Mock 库，带上助手入口验证最窄的工具条。 */
async function openBooks(page: Page, kind: string) {
  await page.addInitScript(/* 在页面启动时开启助手。 */ () => {
    localStorage.setItem("curated-ai-governance-mock-v1", JSON.stringify({ enabled: true }))
  })
  await page.goto(`${base}/settings?section=${kind}`)
  const enable = page.getByRole("switch", { name: `Enable ${kind}` })
  await enable.click()
  await expect(enable).toBeChecked()
  await page.goto(`${base}/${kind}`)
  await expect(page.locator("[data-book-actions]")).toBeVisible()
}

for (const [kind, item, tag] of [["comics", "comic", "cyberpunk"], ["photos", "photo", "portrait"]] as const) {
  test(`${kind} reader back link clears the macOS window buttons`, async ({ page }) => {
    await page.addInitScript(() => { window.javLibrary = { windowChrome: "macos" } })
    await openBooks(page, kind)
    const action = kind === "comics" ? "read" : "view"
    await page.goto(`${base}/${kind}/mock-${item}-1/${action}/5`)
    const header = page.locator("[data-reader-hud-top], [data-photo-viewer-hud-top]")
    const back = header.getByRole("link")
    const title = header.getByRole("heading")
    await expect(back).toHaveText(`Back to ${kind}`)
    await expect(back).toHaveAttribute("data-variant", "secondary")
    await expect(header).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
    await expect(title).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
    const bounds = (await back.boundingBox())!
    expect((await title.boundingBox())!.x).toBeGreaterThan(bounds.x + bounds.width)
    expect(bounds.x).toBeGreaterThan(80)
    expect(bounds.y + bounds.height / 2).toBe(27)
    await expect(back).toHaveCSS("-webkit-app-region", "no-drag")
    await back.click()
    await expect(page).toHaveURL(`${base}/${kind}`)
  })

  test(`${kind} selects a Shift range in either direction and clears the anchor`, async ({ page }) => {
    await openBooks(page, kind)
    await page.locator("[data-book-sort-trigger]").click()
    await page.locator('[data-book-sort-option="fileName"]').click()
    await page.locator("[data-library-batch-toggle]").click()
    const cards = page.locator(`[data-${item}-card-open]`)
    const selected = cards.and(page.locator('[aria-pressed="true"]'))
    await expect(cards).toHaveCount(3)
    await cards.last().click()
    await cards.first().click({ modifiers: ["Shift"] })
    await expect(selected).toHaveCount(3)
    await cards.nth(1).click()
    await expect(selected).toHaveCount(2)
    await page.locator("[data-batch-clear]").click()
    await cards.first().click({ modifiers: ["Shift"] })
    await expect(selected).toHaveCount(1)
    await cards.last().click({ modifiers: ["Shift"] })
    await expect(selected).toHaveCount(3)
    await expect(page.getByRole("toolbar").getByRole("status")).toContainText("3 / 3")
  })

  test(`${kind} keeps filters, sort and batch controls in the header`, /* 通过真实菜单切换条件并批量选择当前结果。 */ async ({ page }) => {
    await openBooks(page, kind)
    const header = page.locator("[data-shell-header]")
    const filter = header.locator("[data-book-filter-trigger]")
    const sort = header.locator("[data-book-sort-trigger]")
    const toggle = header.locator("[data-library-batch-toggle]")
    const actions = header.locator("[data-library-batch-actions] button")
    const cards = page.locator(`[data-${item}-card]`)
    await expect(page.locator("[data-page-toolbar]")).toHaveCount(0)
    await expect(cards).toHaveCount(3)
    await expect(header.locator("[data-agent-entry]")).toHaveCount(0)
    const top = (await cards.first().boundingBox())!.y
    expect(top - (await header.boundingBox())!.height).toBe(8)
    await sort.click()
    await expect(page.locator("[data-book-sort-menu] [data-page-count]")).toContainText("3")
    await page.locator('[data-book-sort-option="fileName"]').click()
    await expect(sort).toHaveAttribute("aria-pressed", "true")
    await filter.click()
    await page.locator(`[data-book-filter-tag="${tag}"]`).click()
    await expect(cards).toHaveCount(1)
    await expect(filter).toHaveText("1")
    const chip = header.locator('[data-library-filter-chip="tag"]')
    await expect(chip).toHaveText(tag)
    for (const width of [1280, 600, 414, 320]) {
      await page.setViewportSize({ width, height: 800 })
      const isMobile = width < 768
      if (isMobile) {
        await expect(header.locator("[data-shell-mobile-more-trigger]")).toBeInViewport({ ratio: 1 })
      } else {
        await expect(header.locator("[data-theme-toggle]")).toBeInViewport({ ratio: 1 })
      }
      await expect(filter).toBeInViewport({ ratio: 1 })
      const activeChip = page.locator(`${isMobile ? "[data-shell-mobile-chips]" : "[data-shell-header]"} [data-library-filter-chip="tag"]`)
      await expect(activeChip).toHaveText(tag)
      if (!isMobile) {
        if (width < 1024) await expect(toggle).toHaveCSS("width", "44px")
        const before = (await cards.first().boundingBox())!.y
        await toggle.click()
      } else {
        await header.locator("[data-shell-mobile-more-trigger]").click()
        await page.locator('[data-mobile-more-item="book-batch-manage"]').click()
      }
      await expect(actions).toHaveCount(2)
      await expect(header.locator('[data-slot="separator"]')).toHaveCount(0)
      if (!isMobile) {
        const before = (await cards.first().boundingBox())!.y
        expect((await cards.first().boundingBox())!.y).toBe(before)
      }
      const card = cards.getByRole("button")
      await expect(card).toHaveAttribute("aria-pressed", "false")
      const poster = cards.locator(`[data-${item}-poster]`)
      const initialSize = await poster.boundingBox()
      await poster.click()
      await expect(card).toHaveAttribute("aria-pressed", "true")
      expect(await poster.boundingBox()).toMatchObject({ width: initialSize!.width, height: initialSize!.height })
      await card.press("Space")
      await expect(card).toHaveAttribute("aria-pressed", "false")
      await actions.first().click()
      await expect(card).toHaveAttribute("aria-pressed", "true")
      const bar = page.getByRole("toolbar")
      await expect(bar.getByRole("status")).toContainText("1 / 1")
      await bar.locator("[data-batch-clear]").click()
      await expect(bar.getByRole("status")).toContainText("0 / 1")
      await actions.last().click()
      await expect(bar).toHaveCount(0)
      await expect(card).not.toHaveAttribute("aria-pressed")
      await expect(activeChip).toHaveText(tag)
    }
    await page.locator('[data-library-filter-chip="tag"]').click()
    await expect(page).toHaveURL(`${base}/${kind}?sort=fileName`)
    await expect(cards).toHaveCount(3)
  })
}

test("comic favorites and reading state can be changed independently", /* 验证勾选状态、筛选交集和无结果恢复。 */ async ({ page }) => {
  await openBooks(page, "comics")
  const filter = page.locator("[data-book-filter-trigger]")
  await filter.click()
  const favorite = page.locator("[data-book-filter-favorite]")
  await favorite.click()
  await expect(favorite).toHaveAttribute("aria-checked", "true")
  await expect(page.locator("[data-comic-card]")).toHaveCount(1)
  await page.locator('[data-book-filter-read-status="reading"]').click()
  await expect(filter).toHaveText("2")
  await expect(page.locator("[data-media-empty-state]")).toBeVisible()
  await expect(page.locator("[data-library-batch-toggle]")).toHaveCount(0)
  await page.locator('[data-library-filter-chip="favorite"]').click()
  await expect(page).toHaveURL(`${base}/comics?readStatus=reading`)
  await expect(page.locator("[data-library-batch-toggle]")).toBeVisible()
})
