import { expect, test } from "@playwright/test"

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("curated-locale", "zh-CN")
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (text: string) => sessionStorage.setItem("clipboard", text) },
    })
  })
  await page.goto("http://127.0.0.1:4173/#/library", { waitUntil: "domcontentloaded" })
  await expect(page.locator('[data-index="0"] [data-movie-card-id]').first()).toBeInViewport()
  await page.evaluate(() => document.fonts.ready)
})

test("copies a reverse Shift selection in display order and keeps it selected", async ({ page }) => {
  await page.locator("[data-shell-movie-actions] [data-library-batch-toggle]").click()
  const copy = page.getByRole("button", { name: "复制所选影片番号" })
  await expect(copy).toBeDisabled()
  const cards = page.locator("[data-movie-batch-toggle]:visible")
  await cards.nth(2).click()
  await cards.first().click({ modifiers: ["Shift"] })
  const selected = page.locator('[data-movie-card-selected="true"] [data-movie-code-link]')
  await expect(selected).toHaveCount(3)
  const codes = await selected.allInnerTexts()
  await copy.click()
  expect(await page.evaluate(() => sessionStorage.getItem("clipboard"))).toBe(codes.join(" "))
  await expect(page.getByText("已复制 3 个番号")).toBeVisible()
  await expect(selected).toHaveCount(3)
})

test("copies only the right-clicked movie code and closes the menu", async ({ page }) => {
  const card = page.locator('[data-index="0"] [data-movie-card-id]').nth(1)
  const code = await card.locator("[data-movie-code-link]").innerText()
  await card.click({ button: "right", position: { x: 80, y: 80 } })
  await page.getByRole("menuitem", { name: "复制番号" }).click()
  await expect(page.getByRole("menu")).toBeHidden()
  expect(await page.evaluate(() => sessionStorage.getItem("clipboard"))).toBe(code)
  await expect(page.getByText("已复制 1 个番号")).toBeVisible()
})

test("reports a failed copy if the browser blocks both clipboard methods", async ({ page }) => {
  await page.evaluate(() => {
    navigator.clipboard.writeText = async () => { throw new Error("denied") }
    document.execCommand = () => false
  })
  await page.locator('[data-index="0"] [data-movie-card-id]').first().click({ button: "right", position: { x: 80, y: 80 } })
  await page.getByRole("menuitem", { name: "复制番号" }).click()
  await expect(page.getByText("复制失败，请检查剪贴板权限。")).toBeVisible()
  expect(await page.evaluate(() => sessionStorage.getItem("clipboard"))).toBeNull()
})
