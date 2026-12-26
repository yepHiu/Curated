import { expect, test } from "@playwright/test"

// 个人标签可自行添加和移除，不影响文件识别出的系统标签。
test("LTX can be added as a personal tag independently of the system tag", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("curated-locale", "zh-CN"))
  await page.goto("http://127.0.0.1:4173/#/detail/mkb-100")
  await page.locator("[data-detail-add-tag]").click()
  const input = page.locator("[data-detail-new-tag-input]")
  await input.fill("LTX")
  await input.press("Enter")
  const remove = page.getByRole("button", { name: "移除标签 LTX", exact: true })
  await expect(remove).toBeVisible()
  await expect(page.locator("[data-detail-ltx]")).toHaveCount(0)
  await remove.click()
  await expect(remove).toHaveCount(0)
})

// 系统标签筛选在刷新后仍仅显示带有该系统标签的影片。
test("the LTX system filter survives reload", async ({ page }) => {
  await page.goto("http://127.0.0.1:4173/#/library")
  await page.locator("[data-library-saved-view-actions] button").first().click()
  await page.locator("[data-library-tag-filter-toggle]").click()
  await page.locator('[data-library-tag-filter-kind="system"]').click()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await page.reload()
  await expect(page.locator("[data-movie-ltx]:visible").first()).toBeVisible()
  await expect(page.locator("[data-movie-card-id]:visible").filter({ hasNot: page.locator("[data-movie-ltx]") })).toHaveCount(0)
})

// 窄屏明暗主题下，系统标签与同一行的普通标签共用外观，文字保持完整。
for (const theme of ["light", "dark"]) {
  test("LTX uses the regular tag style on a narrow " + theme + " card", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 780 })
    await page.addInitScript(/* 按应用真实偏好切换主题。 */ mode => localStorage.setItem("curated-ui-theme", mode), theme)
    await page.goto("http://127.0.0.1:4173/#/library?ltxOnly=1")
    const card = page.locator("[data-movie-card-id]:visible").first()
    const tags = card.locator("[data-movie-tag-row] [data-movie-card-tag]")
    const badge = tags.first()
    await expect(badge).toHaveText("LTX")
    await expect(tags.nth(1)).toBeVisible()
    const styles = await tags.evaluateAll(/* 比较浏览器实际渲染的两枚标签。 */ nodes => nodes.slice(0, 2).map(
      /* 同时检查文字、背景、边框和投影。 */ node => {
        const { color, background, border, boxShadow, textShadow, font, borderRadius } = getComputedStyle(node)
        return { color, background, border, boxShadow, textShadow, font, borderRadius }
      },
    ))
    expect(styles[0]).toEqual(styles[1])
    expect(await badge.locator("span").evaluate(/* 窄卡不截断 LTX。 */ el => el.scrollWidth <= el.clientWidth)).toBe(true)
    await expect(card.locator("[data-movie-file-count]")).toHaveCount(0)
  })
}

// 从详情点击系统标签，沿用原有版本筛选链接。
test("detail system tag opens the LTX filter", async ({ page }) => {
  await page.goto("http://127.0.0.1:4173/#/library")
  await page.locator("[data-movie-ltx]:visible").first().click()
  await page.locator("[data-detail-ltx]").click()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await expect(page).not.toHaveURL(/tag=LTX/)
  await expect(page.locator("[data-movie-ltx]").first()).toBeVisible()
})
