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

// 影片菜单与整卡跳转互斥，收藏直接生效，编辑长表单可滚动到末尾。
test("movie actions stay on the library and keep editing visible", async ({ page }) => {
  await page.goto(library)
  // 虚拟列表滚动后会复用 DOM 节点。两次都定位同一个首行影片。
  const card = page.locator('[data-movie-scroll-region] [data-index="0"] [data-movie-card-id]').first()
  await expect(card).toBeInViewport()
  const movieId = await card.getAttribute("data-movie-card-id")
  const more = page.locator('[data-movie-card-id="' + movieId + '"] [data-card-more]')
  await expect(more).toHaveCSS("width", "44px")
  await more.tap()
  await expectSheet(page, "[data-card-actions]")
  const favorite = page.locator("[data-card-favorite]")
  const before = await favorite.innerText()
  await favorite.tap()
  await expect(page.locator("[data-card-actions]")).toHaveCount(0)
  await more.tap()
  await expect(favorite).not.toHaveText(before)
  await page.locator("[data-card-actions] .lucide-pencil").tap()
  const field = page.locator("#movie-edit-runtime")
  await field.focus()
  await expect(field).toHaveCSS("font-size", "16px")
  await setVisualViewport(page, 310, 42)
  const footer = page.locator('[data-slot="dialog-footer"]')
  await expect(footer).toHaveCSS("position", "sticky")
  // 等待动画结束后，按钮和焦点输入框要同时可见。
  await expect.poll(async () => {
    const input = (await field.boundingBox())!
    const actions = (await footer.boundingBox())!
    return input.y >= 42 && input.y + input.height <= actions.y && actions.y + actions.height <= 352
  }).toBe(true)
  await expect(page).toHaveURL(library)
})

// 用同一个 Mock 库切换两种书籍，确保点击更多不会进入阅读器。
for (const kind of ["comics", "photos"]) {
  test(kind + " card menu has an explicit touch entry", async ({ page }) => {
    await page.goto("http://127.0.0.1:4173/#/settings?section=" + kind)
    await page.getByRole("switch", { name: "Enable " + kind }).click()
    await page.goto("http://127.0.0.1:4173/#/" + kind)
    await page.locator("[data-card-more]:visible").first().tap()
    await expectSheet(page, "[data-book-card-actions]")
    await expect(page).toHaveURL("http://127.0.0.1:4173/#/" + kind)
  })
}

// 从 Mock 存储放入一张测试帧，校验菜单权限与批量选择互斥。
test("frame actions preserve export restrictions and disappear in batch mode", async ({ page, browserName }) => {
  await page.goto("http://127.0.0.1:4173/#/curated-frames")
  await expect(page.locator('[data-empty-kind="collection"]')).toBeVisible()
  // 在隔离浏览器中写入合成帧。WebKit 临时会话无法持久化 Blob，只放入菜单需要的元数据。
  await page.evaluate(async metadataOnly => {
    const frame = { id: "test-frame", movieId: "sample", title: "Sample", code: "DEMO-001", actors: [], positionSec: 30, capturedAt: new Date().toISOString(), tags: [] }
    if (metadataOnly) {
      // 复用图库已经建立的数据库，等待写入提交后再刷新。
      await new Promise<void>((resolve, reject) => {
        const request = indexedDB.open("jav-curated-frames")
        // 报告打开失败。
        request.onerror = () => reject(request.error)
        // 只写一条测试记录，成功或中止后自动关闭连接。
        request.onsuccess = () => {
          const db = request.result
          const tx = db.transaction("frames", "readwrite")
          tx.oncomplete = resolve.bind(null, undefined)
          // 向测试报告写入失败的原因。
          tx.onabort = () => reject(tx.error)
          tx.objectStore("frames").put(frame)
          db.close()
        }
      })
      return
    }
    const store = "/src/lib/curated-frames/db.ts"
    const { putCuratedFrame } = await import(store)
    // 生成供图库加载的最小空白画布。
    const imageBlob = await new Promise<Blob | null>(resolve => document.createElement("canvas").toBlob(resolve))
    await putCuratedFrame({ ...frame, imageBlob })
  }, browserName === "webkit")
  await page.reload()
  await page.locator("[data-card-more]").tap()
  await expectSheet(page, "[data-card-actions]")
  await expect(page.locator('[data-curated-frame-context-action="export"]')).toBeDisabled()
  await expect(page.locator('[data-curated-frame-context-action="export-watermarked"]')).toBeEnabled()
  await page.keyboard.press("Escape")
  await page.locator("[data-shell-mobile-more-trigger]").tap()
  await page.locator('[data-mobile-more-item="frames-batch-manage"]').tap()
  await expect(page.locator("[data-frame-batch-toggle]")).toBeVisible()
  await expect(page.locator("[data-card-more]")).toHaveCount(0)
})

// 横屏时模拟刘海和底部手势区，检查播放器标题、返回键和控制栏的占位。
test("landscape player clears the shell header and safe areas", async ({ page }) => {
  await page.setViewportSize({ width: 844, height: 390 })
  await page.goto("http://127.0.0.1:4173/#/player/mkb-100")
  await page.addStyleTag({ content: ":root { --safe-area-left: 48px; --safe-area-right: 48px; --safe-area-bottom: 21px; }" })
  const controls = page.locator("[data-player-controls]")
  await expect(controls).toBeVisible()
  const back = (await page.locator("[data-header-back]").boundingBox())!
  const title = (await page.locator("[data-player-heading-title]").boundingBox())!
  const panel = (await controls.boundingBox())!
  expect(title.y).toBeGreaterThanOrEqual(back.y + back.height)
  expect(panel.x).toBeGreaterThanOrEqual(48)
  expect(panel.x + panel.width).toBeLessThanOrEqual(844 - 48)
  expect(panel.y + panel.height).toBeLessThanOrEqual(390 - 21)
  // 控件不能把播放器横向撑开。
  expect(await controls.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
})
