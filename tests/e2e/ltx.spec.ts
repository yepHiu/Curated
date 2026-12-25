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
  await page.locator("[data-library-tag-filter-toggle]").click()
  await page.locator('[data-library-tag-filter-kind="system"]').click()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await page.keyboard.press("Escape")
  await expect(page.locator("[data-movie-card-id]:visible").filter({ hasNot: page.locator("[data-movie-ltx]") })).toHaveCount(0)
  await toggle()
  await expect(page).toHaveURL(/ltxOnly=1/)
  await expect(target).toHaveCount(0)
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
