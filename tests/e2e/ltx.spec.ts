import { expect, test } from "@playwright/test"

// 真实 Vue 路由与缓存，覆盖详情标记、刷新、筛选和撤销。
test("manual LTX mark survives reload and drives the library filter", async ({ page }) => {
  await page.goto("http://127.0.0.1:4173/#/library")
  const card = page.locator("[data-movie-card-id]:visible").filter({ hasNot: page.locator("[data-movie-ltx]") }).first()
  await expect(card).toBeVisible()
  const id = await card.getAttribute("data-movie-card-id")
  const target = page.locator('[data-movie-card-id="' + id + '"]')
  // 从同一影片入口操作，不能依赖筛选前后的下标。
  async function toggle() {
    await target.locator(":scope > button").first().click()
    await page.locator("[data-detail-more]:visible").first().click()
    await page.locator("[data-manage-movie-files]").click()
    const row = page.locator("[data-movie-file]").first()
    const action = row.locator("[data-toggle-ltx]")
    const label = await action.innerText()
    await action.click()
    await expect(action).not.toHaveText(label)
    await page.keyboard.press("Escape")
    await page.goBack()
  }
  await toggle()
  await expect(target.locator("[data-movie-ltx]")).toHaveText("LTX")
  await page.reload()
  await expect(target.locator("[data-movie-ltx]")).toBeVisible()
  await page.locator("[data-library-saved-view-actions] button").first().click()
  await page.locator("[data-ltx-only]").click()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await page.keyboard.press("Escape")
  await expect(page.locator("[data-movie-card-id]:visible").filter({ hasNot: page.locator("[data-movie-ltx]") })).toHaveCount(0)
  await toggle()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await expect(target).toHaveCount(0)
})

// 在窄屏测试单文件自动徽标，以实际渲染的颜色和位置验收明暗主题。
for (const theme of ["light", "dark"]) {
  test("LTX badge stays legible on a narrow " + theme + " card", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 780 })
    await page.addInitScript(/* 按应用真实偏好切换主题。 */ mode => localStorage.setItem("curated-ui-theme", mode), theme)
    await page.goto("http://127.0.0.1:4173/#/library?ltxOnly=1")
    const card = page.locator("[data-movie-card-id]:visible").first()
    const badge = card.locator("[data-movie-ltx]")
    await expect(badge).toBeVisible()
    await expect(badge).toHaveCSS("color", "rgb(255, 255, 255)")
    await expect(badge).toHaveCSS("background-color", "rgb(255, 196, 0)")
    await expect(badge).toHaveCSS("background-image", /linear-gradient.*rgb\(255, 232, 93\)/)
    await expect(badge).toHaveCSS("font-weight", "700")
    await expect(badge).not.toHaveCSS("text-shadow", "none")
    await expect(card.locator("[data-movie-file-count]")).toHaveCount(0)
    const code = (await card.locator("[data-movie-code-link]").boundingBox())!
    const mark = (await badge.boundingBox())!
    expect(mark.y).toBeGreaterThanOrEqual(code.y + code.height)
    expect(Math.abs(mark.x - code.x)).toBeLessThan(1)
    expect(mark.x + mark.width).toBeLessThanOrEqual(375)
  })
}
