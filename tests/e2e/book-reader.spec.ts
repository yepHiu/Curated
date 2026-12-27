import { expect, test, type Page } from "@playwright/test"

const base = "http://127.0.0.1:4173/#"

/** 等高混拼需要一宽一窄两种画幅，所有图像在测试进程内提供。 */
async function openReader(page: Page, kind: "comics" | "photos") {
  const comic = kind === "comics"
  await page.route("https://picsum.photos/**", route => {
    const width = route.request().url().includes("-007/") ? 1200 : 600
    return route.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" width="' + width + '" height="1000"><rect width="100%" height="100%" fill="teal"/></svg>' })
  })
  await page.goto(base + "/settings?section=" + kind)
  const enable = page.getByRole("switch", { name: "Enable " + kind })
  await enable.click()
  await expect(enable).toBeChecked()
  await page.goto(base + "/" + kind + (comic ? "/mock-comic-1/read/5" : "/mock-photo-1/view/5"))
  await expect(page.locator("[data-reader-stitch]")).toBeVisible()
  await expect(page.locator("[data-shell-sidebar]")).toHaveCount(0)
}

for (const kind of ["comics", "photos"] as const) {
  const rtl = kind === "comics"
  test(kind + " turns with the mouse wheel and scrolls tall pages in vertical mode", async ({ page }) => {
    await openReader(page, kind)
    const bar = page.locator("[data-book-reader-chrome]")
    const port = page.locator("[data-reader-scrollport], [data-photo-viewer-scrollport]")
    await port.hover()
    await page.mouse.wheel(0, 120)
    await expect(bar).toContainText("7 / ")
    await page.mouse.wheel(0, -120)
    await expect(bar).toContainText("6 / ")

    const settings = page.locator("[data-reader-settings-trigger]")
    const menu = page.locator("[data-reader-settings-menu]")
    await settings.click()
    await menu.getByText("Vertical scroll").click()
    await settings.click()
    await menu.getByText("Fit width").click()
    await port.hover()
    await page.mouse.wheel(0, 120)
    await expect.poll(() => port.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    await expect(bar).toContainText("6 / ")
  })

  test(kind + " chooses either neighbor, changes sides and turns past the whole spread", async ({ page }) => {
    await openReader(page, kind)
    const join = page.locator("[data-reader-stitch]")
    const images = page.locator("[data-reader-page-image], [data-photo-viewer-page-image]")
    const picker = page.locator("[data-stitch-picker]")
    const bar = page.locator("[data-book-reader-chrome]")
    await join.click()
    await expect(picker.locator('[data-stitch-position="0"]')).toHaveAttribute("data-stitch-index", rtl ? "6" : "4")
    await picker.locator('[data-stitch-index="6"]').click()
    await expect(bar).toContainText("6–7 / ")
    await expect(images.first()).toHaveAttribute("src", rtl ? /-007\// : /-006\//)
    await expect.poll(() => images.evaluateAll(items => {
      const [a, b] = items.map(item => item.getBoundingClientRect())
      return a && b && Math.abs(a.right - b.left) < 1 && Math.abs(a.width / b.width - (items[0]!.getAttribute("src")?.includes("-007/") ? 2 : 0.5)) < 0.01
    })).toBe(true)
    await page.locator("[data-reader-swap]").click()
    await expect(images.first()).toHaveAttribute("src", rtl ? /-006\// : /-007\//)
    await join.click()
    await page.keyboard.press("Escape")
    await expect(picker).toHaveCount(0)
    await expect(join).toBeFocused()
    await expect(images.first()).toHaveAttribute("src", rtl ? /-006\// : /-007\//)
    await join.click()
    await picker.locator('[data-stitch-index="4"]').click()
    await expect(bar).toContainText("5–6 / ")
    await page.locator("[data-reader-clear-stitch]").click()
    await expect(images).toHaveCount(1)
    await expect(images).toHaveAttribute("src", /-006\//)
    await join.click()
    await expect(picker).toBeVisible()
    await page.keyboard.press(rtl ? "ArrowLeft" : "ArrowRight")
    await page.keyboard.press("Enter")
    await expect(images).toHaveCount(2)
    await page.keyboard.press(rtl ? "ArrowLeft" : "ArrowRight")
    await expect(images).toHaveCount(1)
    await expect(images).toHaveAttribute("src", /-008\//)
  })

  test(kind + " hides hit targets and preserves scroll when splitting", async ({ page }) => {
    await openReader(page, kind)
    const bar = page.locator("[data-book-reader-chrome]")
    const settings = page.locator("[data-reader-settings-trigger]")
    const menu = page.locator("[data-reader-settings-menu]")
    await page.setViewportSize({ width: 844, height: 390 })
    await settings.click()
    await expect(menu).toBeVisible()
    await expect.poll(async () => {
      const top = (await bar.boundingBox())!.y
      const rect = (await menu.boundingBox())!
      return Math.round(top - rect.y - rect.height)
    }).toBe(8)
    await menu.getByText("Vertical scroll").click()
    await settings.click()
    await menu.getByText("Fit width").click()
    const port = page.locator("[data-reader-scrollport], [data-photo-viewer-scrollport]")
    await port.evaluate(el => { el.scrollTop = 200 })
    await expect(port).toHaveJSProperty("scrollTop", 200)
    await page.locator("[data-reader-stitch]").click()
    await page.locator('[data-stitch-index="6"]').click()
    await page.locator("[data-reader-clear-stitch]").click()
    await expect(port).toHaveJSProperty("scrollTop", 200)
    await page.setViewportSize({ width: 320, height: 640 })
    await expect(settings).toHaveCSS("width", "44px")
    const rect = (await page.locator("[data-reader-next]").boundingBox())!
    await page.mouse.click(160, 300)
    await expect(bar.locator("..")).toHaveAttribute("inert", "")
    await page.mouse.click(rect.x + 22, rect.y + 22)
    await expect(bar.locator("..")).not.toHaveAttribute("inert", "")
    await expect(bar).toContainText("6 / ")
  })
}

test("retries a failed image in place and cancels the picker on browser back", async ({ page }) => {
  await openReader(page, "photos")
  await page.goto(base + "/photos/mock-photo-1")
  await page.locator("[data-book-preview-tile]").nth(5).click()
  await expect(page.locator("[data-reader-stitch]")).toBeVisible()
  await page.route("**/*-008/**", route => route.abort())
  await page.keyboard.press("ArrowRight")
  await page.keyboard.press("ArrowRight")
  const retry = page.locator("[data-reader-retry]")
  await expect(retry).toBeVisible()
  await page.unroute("**/*-008/**")
  await retry.click()
  await expect(page.locator("[data-photo-viewer-page-image]")).toHaveAttribute("src", /-008\//)
  await page.locator("[data-reader-stitch]").click()
  await expect(page.locator("[data-stitch-picker]")).toBeVisible()
  await page.goBack()
  await expect(page.locator("[data-stitch-picker]")).toHaveCount(0)
  await expect(page.locator("[data-reader-stitch]")).toBeFocused()
  await expect(page.locator("[data-book-reader-chrome]")).toContainText("8 / ")
})

for (const kind of ["photos", "comics"] as const) {
  test(kind + " returns to a selected preview and resumes at the last turn", async ({ page }) => {
    await openReader(page, kind)
    const photo = kind === "photos"
    const detail = base + "/" + kind + "/mock-" + (photo ? "photo" : "comic") + "-1"
    await page.goto(detail)
    const start = page.locator(photo ? "[data-photo-start-browsing]" : "[data-comic-start-reading]")
    const batch = page.locator("[data-preview-batch]").first()
    for (const [width, actionHeight, pageSize] of [[1280, "36px", "32px"], [320, "44px", "44px"]] as const) {
      await page.setViewportSize({ width, height: 640 })
      await expect(start).toHaveCSS("height", actionHeight)
      await expect(page.locator("[data-preview-previous]")).toHaveCSS("height", pageSize)
      await expect(page.locator("[data-preview-next]")).toHaveCSS("height", pageSize)
      await expect(batch).toHaveCSS("height", pageSize)
      await expect(batch).toHaveCSS("width", pageSize)
    }
    await expect(start).toBeInViewport({ ratio: 1 })
    await page.locator("[data-preview-next]").click()
    const tile = page.locator("[data-preview-index]").first()
    const anchor = Number(await tile.getAttribute("data-preview-index"))
    expect(anchor).toBeGreaterThan(0)
    await tile.click()
    await page.locator("[data-reader-next]").click()
    await page.locator("[data-reader-hud-top] a, [data-photo-viewer-hud-top] a").click()
    await expect(page).toHaveURL(detail)
    await expect(page.locator('[data-preview-index="' + anchor + '"]')).toBeFocused()
    await expect(start).toContainText(String(anchor + 2))
    await start.click()
    await expect(page.locator("[data-book-reader-chrome]")).toContainText((anchor + 2) + " / ")
  })
}

test("the stitch picker keeps its three previews separate and usable through rotation", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" })
  await openReader(page, "comics")
  await page.locator("[data-reader-stitch]").click()
  const picker = page.locator("[data-stitch-picker]")
  const tiles = picker.locator("[data-stitch-position]")
  await expect(tiles).toHaveCount(3)
  await page.evaluate(() => document.fonts.ready)
  for (const [width, height] of [[320, 640], [844, 390], [1280, 800]] as const) {
    await page.setViewportSize({ width, height })
    await expect(picker).toBeInViewport({ ratio: 0.99 })
    await expect.poll(() => tiles.evaluateAll(nodes => {
      const boxes = nodes.map(node => node.getBoundingClientRect())
      return boxes.every((box, i) => box.width >= 44 && box.left >= 0 && box.right <= innerWidth &&
        (!i || boxes[i - 1]!.right <= box.left))
    })).toBe(true)
    await expect(tiles.nth(1)).toHaveAttribute("aria-current", "page")
    await expect(tiles.nth(1).locator(".glass-selected")).toBeVisible()
    for (const index of [0, 2]) await tiles.nth(index).click({ trial: true })
  }
  await tiles.first().click()
  await expect(picker).toHaveCount(0)
  await expect(page.locator("[data-book-reader-chrome]")).toContainText("6–7 / ")
})
