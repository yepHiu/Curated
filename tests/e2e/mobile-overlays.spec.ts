import { expect, test, type Page } from "@playwright/test"

const library = "http://127.0.0.1:4173/#/library"

/** 模拟键盘升降以及 iOS 将可视区域向下平移，不改变布局视口。 */
async function setVisualViewport(page: Page, height: number, offsetTop = 0) {
  // 在页面上下文更新原有 VisualViewport，让真实事件监听器完成布局。
  await page.evaluate(({ height, offsetTop }) => {
    const viewport = window.visualViewport!
    Object.defineProperties(viewport, {
      height: { configurable: true, value: height },
      offsetTop: { configurable: true, value: offsetTop },
    })
    viewport.dispatchEvent(new Event("resize"))
    viewport.dispatchEvent(new Event("scroll"))
  }, { height, offsetTop })
}

test.use({ viewport: { width: 375, height: 812 }, hasTouch: true })

// 书签命名和搜索分别使用居中与顶部对齐的对话框。
test("keyboard leaves bookmark actions and search above the visible bottom", async ({ page }) => {
  await page.goto(library)
  await page.locator("[data-shell-mobile-more-trigger]").tap()
  await page.locator('[data-mobile-more-item="library-saved-views"]').tap()
  await page.locator("[data-library-saved-view-create-trigger]").tap()
  const dialog = page.locator("[data-library-saved-view-create-dialog]")
  const input = dialog.locator("input")
  await input.fill("Mobile")
  await expect(input).toHaveCSS("font-size", "16px")
  await setVisualViewport(page, 300, 32)
  await expect(dialog).toHaveCSS("top", "182px")
  await expect(dialog).toHaveCSS("max-height", "284px")
  const save = dialog.locator('button[type="submit"]')
  const box = (await save.boundingBox())!
  expect(box.y + box.height).toBeLessThanOrEqual(332)
  await setVisualViewport(page, 812)
  await expect(dialog).toHaveCSS("top", "406px")
  await expect(input).toHaveValue("Mobile")
  await page.keyboard.press("Escape")
  await page.locator("[data-library-search-trigger]").tap()
  const search = page.locator("[data-library-spotlight]")
  await search.locator("input").fill("a")
  await setVisualViewport(page, 220, 20)
  await expect(search).toHaveCSS("top", "28px")
  await expect(search).toHaveCSS("max-height", "204px")
})
