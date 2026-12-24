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

/** 检查抽屉底边、横向溢出和可滚动区域，等待入场动画结束。 */
async function expectSheet(page: Page, selector: string) {
  const sheet = page.locator(selector)
  await expect(sheet).toBeVisible()
  // 等待每个视口的浮层定位完成。
  await expect.poll(async () => {
    // 在同一帧读取菜单和视口边界。
    return sheet.evaluate(el => {
      const rect = el.getBoundingClientRect()
      return rect.x >= 0 && rect.right <= innerWidth && rect.top >= 0 &&
        Math.abs(rect.bottom - innerHeight) < 1 && el.scrollWidth <= el.clientWidth + 1
    })
  }).toBe(true)
}

// 手机横屏仍能打开抽屉，平板竖屏保留直接操作。
test("phone and tablet menus adapt when rotating", async ({ page }) => {
  await page.goto(library)
  for (const [width, height] of [[320, 640], [844, 390]] as const) {
    await page.setViewportSize({ width, height })
    await page.locator("[data-shell-mobile-more-trigger]").tap()
    await expectSheet(page, "[data-shell-mobile-more-menu]")
    await page.touchscreen.tap(12, 10)
    await expect(page.locator("[data-shell-mobile-more-menu]")).toBeHidden()
    await page.locator("[data-library-sort-toggle]").tap()
    await expectSheet(page, "[data-library-sort-menu]")
    const option = page.locator("[data-library-sort-option]").last()
    expect((await option.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await option.tap()
    await expect(page.locator("[data-library-sort-menu]")).toBeHidden()
  }
  await page.setViewportSize({ width: 768, height: 1024 })
  await expect(page.locator("[data-library-saved-views-toggle]")).toBeInViewport({ ratio: 1 })
  await expect(page.locator("[data-shell-mobile-more-trigger]")).toHaveCount(0)
  await page.locator("[data-library-sort-toggle]").tap()
  await expect(page.locator("[data-library-sort-menu]")).toHaveCSS("width", "224px")
})

// 触控筛选在当前抽屉切换子页，输入后能返回原列表并保留筛选。
test("filter drill-down remains usable above keyboard", async ({ page }) => {
  await page.goto(library)
  await page.locator("[data-library-saved-view-actions] button").first().tap()
  await expectSheet(page, "[data-library-filter-menu]")
  await page.locator("[data-library-actor-filter-toggle]").tap()
  const field = page.locator("[data-library-facet-picker-search]")
  await field.fill("Mina")
  await setVisualViewport(page, 320, 20)
  await expect(page.locator("[data-library-filter-menu]")).toHaveCSS("max-height", "296px")
  await page.locator('[data-library-facet-picker-option="Mina Kaze"]').tap()
  await setVisualViewport(page, 812)
  await page.locator("[data-filter-back]").tap()
  await expect(page.locator("[data-library-actor-filter-toggle]")).toHaveAttribute("aria-pressed", "true")
  await page.touchscreen.tap(12, 10)
  await expect(page.locator("[data-library-filter-menu]")).toHaveCount(0)
  await expect(page.locator("[data-shell-mobile-chips] [data-library-filter-chip]")).toBeVisible()
})

// 点击书签后在当前面板显示操作，返回列表不会应用或删除书签。
test("bookmarks expose a touch action list without a lateral submenu", async ({ page }) => {
  await page.goto(library)
  const more = page.locator("[data-shell-mobile-more-trigger]")
  const bookmarks = page.locator('[data-mobile-more-item="library-saved-views"]')
  await more.tap()
  await bookmarks.tap()
  await page.locator("[data-library-saved-view-create-trigger]").tap()
  await page.locator("[data-library-saved-view-create-name]").fill("Mobile")
  await page.locator('[data-library-saved-view-create-dialog] button[type="submit"]').tap()
  await more.tap()
  await bookmarks.tap()
  const item = page.locator("[data-library-saved-view-item]").filter({ hasText: "Mobile" })
  await item.tap()
  await expectSheet(page, "[data-library-saved-views-menu]")
  await expect(page.locator("[data-library-saved-views-menu] [role=menuitem]")).toHaveCount(5)
  await page.locator("[data-bookmark-back]").tap()
  await expect(item).toBeVisible()
})

// 批量选择后打开操作，移入回收站仍走原有确认，取消后保留选择。
test("batch sheet preserves selection and destructive confirmation", async ({ page }) => {
  await page.goto(library)
  await page.locator("[data-shell-mobile-more-trigger]").tap()
  await page.locator('[data-mobile-more-item="library-batch-manage"]').tap()
  await expect(page.locator("[data-batch-more]")).toBeDisabled()
  const card = page.locator("[data-movie-batch-toggle]:visible").first()
  await card.tap()
  await page.locator("[data-batch-more]").tap()
  await expectSheet(page, "[data-mobile-sheet]:has([data-batch-sheet])")
  await page.locator("[data-batch-sheet] button").last().tap()
  await expect(page.locator("[data-batch-sheet]")).toBeHidden()
  await expect(page.locator('[data-slot="dialog-footer"] [data-variant="destructive"]')).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(card).toHaveAttribute("aria-pressed", "true")
})
