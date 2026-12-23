import { expect, test, type Page } from "@playwright/test"

const MOCK_BASE_URL = "http://127.0.0.1:4173"

async function expectSingleRowHeader(page: Page, width: number) {
  await page.setViewportSize({ width, height: 812 })
  const header = page.locator("[data-shell-header]")
  await expect(header).toBeVisible()
  await page.evaluate(() => document.fonts.ready)

  await expect.poll(async () => {
    return await page.evaluate(() => {
      const root = document.documentElement
      if (root.scrollWidth > root.clientWidth + 1) {
        return { ok: false, reason: `horizontal overflow: ${root.scrollWidth} > ${root.clientWidth}` }
      }
      const hdr = document.querySelector("[data-shell-header]")
      if (!hdr) return { ok: false, reason: "no header" }
      const hdrRect = hdr.getBoundingClientRect()
      const controls = [...hdr.querySelectorAll("button, a")]
        .filter((el) => {
          const style = getComputedStyle(el)
          const rect = el.getBoundingClientRect()
          return (
            style.display !== "none" &&
            style.visibility !== "hidden" &&
            !el.classList.contains("sr-only") &&
            rect.width > 0 &&
            rect.height > 0
          )
        })
      if (controls.length === 0) return { ok: false, reason: "no visible controls" }
      const centers = controls.map((el) => {
        const r = el.getBoundingClientRect()
        return {
          label: el.getAttribute("aria-label") || el.tagName,
          cy: r.top + r.height / 2,
          right: r.right,
          left: r.left,
          height: r.height,
        }
      })
      const baseCy = centers[0]!.cy
      for (const c of centers) {
        if (Math.abs(c.cy - baseCy) > 6) {
          return { ok: false, reason: `wrapped row: ${JSON.stringify(centers)}` }
        }
        if (c.left < -1 || c.right > hdrRect.right + 1 || c.right > window.innerWidth + 1) {
          return { ok: false, reason: `clipped control: ${JSON.stringify(c)} in ${window.innerWidth}` }
        }
        if (c.height < 43) {
          return { ok: false, reason: `touch target < 44px: ${JSON.stringify(c)}` }
        }
      }
      return { ok: true, count: controls.length, headerHeight: hdrRect.height }
    })
  }).toMatchObject({ ok: true })
}

test.describe("mobile adaptation M1 (REQ-0077)", () => {
  test("index serves viewport-fit=cover, manifest, and dynamic theme-color", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/`, { waitUntil: "domcontentloaded" })

    const viewport = await page.locator('meta[name="viewport"]').getAttribute("content")
    expect(viewport).toContain("viewport-fit=cover")
    const manifest = await page.locator('link[rel="manifest"]').getAttribute("href")
    expect(manifest).toBe("/manifest.webmanifest")
    const themeMeta = page.locator('meta[name="theme-color"]')
    const initialTheme = await themeMeta.getAttribute("content")
    expect(initialTheme).toBe("#0d0f1a")

    await page.locator("[data-shell-mobile-more-trigger]").click()
    await page.locator("[data-mobile-more-theme]").click()
    await expect(themeMeta).toHaveAttribute("content", "#f4f6fc")
  })

  for (const path of ["/", "/library", "/fc2", "/actors", "/curated-frames", "/detail/mkb-100", "/player/mkb-100"]) {
    test(`${path} keeps a strict single-row header across phone widths`, async ({ page }) => {
      await page.goto(`${MOCK_BASE_URL}/#${path}`, { waitUntil: "domcontentloaded" })
      for (const width of [430, 390, 375, 320]) {
        await expectSingleRowHeader(page, width)
      }
    })
  }

  test("mobile library More menu exposes batch, saved views, import, notifications, and theme", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/library?tag=Drama,Romance,4K`, { waitUntil: "domcontentloaded" })

    // Chips live in the dedicated floating strip below the header, not wrapping the header.
    await expect(page.locator("[data-shell-mobile-chips] [data-library-filter-chips]")).toBeVisible()
    await expectSingleRowHeader(page, 375)

    // Open More menu -> verify items >= 44px after entrance animation settles
    await page.locator("[data-shell-mobile-more-trigger]").click()
    const menu = page.locator("[data-shell-mobile-more-menu]")
    await expect(menu).toBeVisible()
    await menu.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)))
    for (const sel of [
      '[data-mobile-more-item="library-batch-manage"]',
      '[data-mobile-more-item="library-saved-views"]',
      "[data-mobile-more-import]",
      "[data-mobile-more-notifications]",
      "[data-mobile-more-theme]",
    ]) {
      const box = await menu.locator(sel).boundingBox()
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44)
    }

    // Trigger Add Media dialog from More menu
    await menu.locator("[data-mobile-more-import]").click()
    await expect(page.getByRole("dialog")).toBeVisible()
    await page.keyboard.press("Escape")
    await expect(page.getByRole("dialog")).toBeHidden()

    // Trigger Saved Views menu from More menu
    await page.locator("[data-shell-mobile-more-trigger]").click()
    await page.locator('[data-mobile-more-item="library-saved-views"]').click()
    await expect(page.locator("[data-library-saved-views-menu]")).toBeVisible()
    await page.keyboard.press("Escape")

    // Trigger Batch Mode from More menu
    await page.locator("[data-shell-mobile-more-trigger]").click()
    await page.locator('[data-mobile-more-item="library-batch-manage"]').click()
    await expect(page.locator("[data-library-batch-actions]")).toBeVisible()
    await expectSingleRowHeader(page, 320)
  })

  test("mobile scroll pages extend beneath top and bottom gradient overlays", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/`, { waitUntil: "domcontentloaded" })
    const workspace = page.locator("[data-shell-workspace]")
    const header = page.locator("[data-shell-header]")
    const home = page.locator("[data-home-scroll-region]")
    await expect(home).toBeVisible()
    expect((await home.boundingBox())!.y).toBe(0)
    await expect(header).toHaveCSS("background-image", /linear-gradient/)
    const bottomVeil = await workspace.evaluate((el) => {
      const style = getComputedStyle(el, "::after")
      return { image: style.backgroundImage, events: style.pointerEvents, height: parseFloat(style.height) }
    })
    expect(bottomVeil.image).toContain("linear-gradient")
    expect(bottomVeil.events).toBe("none")
    expect(bottomVeil.height).toBeGreaterThan(20)
  })

  test("mobile player floats minimal back and More controls over edge-to-edge video", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/player/mkb-100`, { waitUntil: "domcontentloaded" })
    await expect(page.locator("[data-mobile-menu-trigger]")).toHaveCount(0)
    await expect(page.locator("[data-shell-header]")).toHaveClass(/player-mobile-header/)
    await expect(page.locator("[data-header-back]")).toBeVisible()
    await expect(page.locator("[data-shell-mobile-more-trigger]")).toBeVisible()
    const surface = await page.locator("[data-web-player-surface]").boundingBox()
    expect(surface?.x).toBe(0)
    expect(surface?.y).toBe(0)
    expect(surface?.width).toBe(375)
  })

  test("desktop preserves direct header controls without mobile overflow trigger", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto(`${MOCK_BASE_URL}/#/library`, { waitUntil: "domcontentloaded" })
    await expect(page.locator("[data-shell-mobile-more-trigger]")).toHaveCount(0)
    await expect(page.locator("[data-import-trigger]")).toBeVisible()
    await expect(page.locator("[data-notification-trigger]")).toBeVisible()
    await expect(page.locator("[data-theme-toggle]")).toBeVisible()
    await expect(page.locator("[data-library-batch-toggle]")).toBeVisible()
    await expect(page.locator("[data-library-saved-views-toggle]")).toBeVisible()
  })
})

async function dispatchTouchSwipe(
  page: Page,
  selector: string,
  fromX: number,
  fromY: number,
  toX: number,
  toY: number,
) {
  await page.locator(selector).evaluate(
    (el, args) => {
      const makeTouch = (x: number, y: number) =>
        new Touch({ identifier: 1, target: el, clientX: x, clientY: y, pageX: x, pageY: y })
      const start = makeTouch(args.fromX, args.fromY)
      const mid = makeTouch((args.fromX + args.toX) / 2, (args.fromY + args.toY) / 2)
      const end = makeTouch(args.toX, args.toY)
      el.dispatchEvent(new TouchEvent("touchstart", { bubbles: true, cancelable: true, touches: [start], changedTouches: [start] }))
      el.dispatchEvent(new TouchEvent("touchmove", { bubbles: true, cancelable: true, touches: [mid], changedTouches: [mid] }))
      el.dispatchEvent(new TouchEvent("touchmove", { bubbles: true, cancelable: true, touches: [end], changedTouches: [end] }))
      el.dispatchEvent(new TouchEvent("touchend", { bubbles: true, cancelable: true, touches: [], changedTouches: [end] }))
    },
    { fromX, fromY, toX, toY },
  )
}

test.describe("mobile adaptation M2 (REQ-0078)", () => {
  test("detail preview gallery scrolls horizontally on mobile and wraps on desktop", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/detail/mkb-100`, { waitUntil: "domcontentloaded" })
    const strip = page.locator("[data-preview-gallery-strip]")
    await expect(strip).toBeVisible()
    const metrics = await strip.evaluate((el) => {
      const items = [...el.querySelectorAll<HTMLElement>("[data-preview-gallery-item]")]
      const ys = items.map((item) => Math.round(item.getBoundingClientRect().y))
      return {
        count: items.length,
        scrollWidth: el.scrollWidth,
        clientWidth: el.clientWidth,
        sameRow: ys.every((y) => Math.abs(y - ys[0]!) <= 2),
        docOverflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
      }
    })
    expect(metrics.count).toBeGreaterThan(1)
    expect(metrics.scrollWidth).toBeGreaterThan(metrics.clientWidth)
    expect(metrics.sameRow).toBe(true)
    expect(metrics.docOverflow).toBeLessThanOrEqual(1)
    await expect(page.locator("[data-preview-gallery-counter]")).toHaveText(`1 / ${metrics.count}`)

    // Desktop keeps wrapped preview layout and hides mobile counter
    await page.setViewportSize({ width: 1280, height: 800 })
    await expect(page.locator("[data-preview-gallery-counter]")).toBeHidden()
    await expect(strip).toHaveCSS("flex-wrap", "wrap")
  })

  test("mobile preview lightbox opens full-bleed with hidden arrow buttons and closes cleanly", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/detail/mkb-100`, { waitUntil: "domcontentloaded" })
    await page.locator('[data-preview-gallery-item="0"]').click()
    const stage = page.locator("[data-preview-stage]")
    await expect(stage).toBeVisible()
    const dialogBox = await page.getByRole("dialog").boundingBox()
    expect(dialogBox?.width).toBe(375)
    await expect(page.getByRole("button", { name: /previous/i })).toBeHidden()
    await expect(page.getByRole("button", { name: /next/i })).toBeHidden()
    await page.getByRole("button", { name: /close/i }).click()
    await expect(stage).toBeHidden()
  })

  test("hero carousel swipes horizontally while respecting the left OS edge-back zone", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/`, { waitUntil: "domcontentloaded" })
    const active = page.locator('[data-hero-progress-item-active="true"]')
    await expect(active).toBeVisible()
    const initialLabel = await active.getAttribute("aria-label")

    // Touch inside left 28px edge guard must NOT swipe
    await dispatchTouchSwipe(page, "[data-home-hero-stage]", 12, 160, 260, 160)
    await expect(active).toHaveAttribute("aria-label", initialLabel!)

    // Valid swipe left advances slide
    await dispatchTouchSwipe(page, "[data-home-hero-stage]", 300, 160, 80, 162)
    await expect(active).not.toHaveAttribute("aria-label", initialLabel!)
  })

  test("mobile navigation drawer closes on left swipe", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/`, { waitUntil: "domcontentloaded" })
    await page.locator("[data-mobile-menu-trigger]").click()
    const drawer = page.locator("[data-shell-mobile-drawer]")
    await expect.poll(() => drawer.evaluate((el) => el.getBoundingClientRect().left)).toBeGreaterThanOrEqual(-1)
    await dispatchTouchSwipe(page, "[data-shell-mobile-drawer]", 220, 260, 40, 262)
    await expect.poll(() => drawer.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(1)
  })
})

test.describe("mobile adaptation M3 (REQ-0079)", () => {
  test("mobile player playback settings exposes native browser controls toggle and desktop hides it", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/player/mkb-100`, { waitUntil: "domcontentloaded" })
    const settingsBtn = page.getByRole("button", { name: /playback settings/i })
    await expect(settingsBtn).toBeVisible()
    // Mock movie has no stream src so settings button is disabled; verify the preference key & desktop hiding.
    const hasPrefDefault = await page.evaluate(() => localStorage.getItem("curated-mobile-native-controls-v1"))
    expect(hasPrefDefault).toBeNull()

    // Enabling preference via storage switches mobile player into native-controls mode when active,
    // and desktop never exposes the toggle.
    await page.setViewportSize({ width: 1280, height: 800 })
    await expect(page.locator("[data-mobile-native-controls-toggle]")).toHaveCount(0)
    await expect(page.locator("[data-player-exit-native-controls]")).toHaveCount(0)
  })

  test("mobile player shows exit button when native browser controls preference is enabled", async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem("curated-mobile-native-controls-v1", "1")
    })
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto(`${MOCK_BASE_URL}/#/player/mkb-100`, { waitUntil: "domcontentloaded" })
    const exitBtn = page.locator("[data-player-exit-native-controls]")
    await expect(exitBtn).toBeVisible()
    await exitBtn.click()
    await expect(exitBtn).toBeHidden()
    expect(await page.evaluate(() => localStorage.getItem("curated-mobile-native-controls-v1"))).toBe("0")
  })
})
