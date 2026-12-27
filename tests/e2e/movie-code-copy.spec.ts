import { expect, test } from "@playwright/test"

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("curated-locale", "zh-CN")
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (text: string) => sessionStorage.setItem("clipboard", text) },
    })
  })
  await page.goto("http://127.0.0.1:4173/#/library", { waitUntil: "domcontentloaded" })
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
