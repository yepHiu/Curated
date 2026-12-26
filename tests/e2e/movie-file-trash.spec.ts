import { expect, test } from "@playwright/test"

/** 同名演示视频可按路径区分，窄屏确认、取消、恢复和永久删除均不操作整片。 */
test("manage individual movie files from the detail menu and trash", async ({ page }) => {
  await page.addInitScript(/* 使用固定语言和干净的演示资料库。 */ () => {
    localStorage.setItem("curated-locale", "zh-CN")
    localStorage.setItem("curated-dev-performance-bar-hidden-v1", "true")
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto("http://127.0.0.1:4173/#/detail/mkb-100")
  const rows = page.locator("[data-movie-file]")
  const trashButton = rows.first().getByRole("button", { name: "移入回收站" })
  const dialogs = page.getByRole("dialog")
  /** 从真实三点菜单打开弹窗。 */
  async function manage() {
    await page.locator("[data-detail-info-column]").getByRole("button", { name: "更多操作", exact: true }).click()
    await page.locator("[data-manage-movie-files]").click()
    await expect(rows).toHaveCount(2)
    await expect(rows.getByRole("button")).toHaveCount(2)
    await expect(rows.getByRole("button", { name: "移入回收站" })).toHaveCount(2)
    await expect(rows.first()).toContainText("D:/Media")
    await expect(rows.last()).toContainText("E:/Vault")
    expect(await dialogs.first().evaluate(/* 检查长路径未撑开弹窗。 */ el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  }
  /** 只回收第一份，确认剩余文件按钮已禁用。 */
  async function recycle() {
    await trashButton.click()
    await dialogs.last().getByRole("button", { name: "移入回收站" }).click()
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText("E:/Vault")
    await expect(trashButton).toBeDisabled()
    await page.keyboard.press("Escape")
    await expect(dialogs).toHaveCount(0)
    await page.evaluate(/* 在同一应用内导航，保留演示缓存。 */ () => { location.hash = "/trash" })
    await page.locator("[data-file-bin]").click()
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText("D:/Media")
  }
  await manage()
  await trashButton.click()
  await dialogs.last().getByText("取消").click()
  await expect(rows).toHaveCount(2)
  await recycle()
  await rows.first().getByText("恢复文件").click()
  await expect(rows).toHaveCount(0)
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.evaluate(/* 返回同一影片验证恢复。 */ () => { location.hash = "/detail/mkb-100" })
  await manage()
  await recycle()
  await rows.first().getByText("永久删除此文件").click()
  await dialogs.last().getByRole("button", { name: "永久删除此文件" }).click()
  await expect(rows).toHaveCount(0)
})
