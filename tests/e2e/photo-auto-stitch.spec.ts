import { expect, test, type Page } from '@playwright/test'

const base = 'http://127.0.0.1:4174/#/photos/fixture/view/'
const bar = '[data-book-reader-chrome]'
const images = '[data-photo-viewer-page-image]'
const notice = '[data-reader-auto-notice]'

/** Six synthetic pages. The second spread has reversed file order. */
function fixture(n: number) {
  const sides = [[0, 0], [0, 1], [1, 0], [2, 0], [0, 2], [0, 0]][n]!
  const strips = sides.map((seed, side) => {
    if (!seed) return ''
    return Array.from({ length: 60 }, (_, i) => {
      const value = (i * seed * 53) % 229
      return '<rect x="' + side * 118 + '" y="' + i * 7 + '" width="162" height="7" fill="rgb(' + [value, value, value].join(',') + ')"/>'
    }).join('')
  })
  return '<svg xmlns="http://www.w3.org/2000/svg" width="280" height="420"><rect width="100%" height="100%" fill="' + (n % 2 ? 'white' : 'black') + '"/>' + strips.join('') + '</svg>'
}

async function setup(page: Page, direction = 'ltr') {
  await page.addInitScript(() => {
    performance.setResourceTimingBufferSize(5000)
    localStorage.setItem('curated-locale', 'zh-CN')
    Object.defineProperty(window, 'EventSource', { value: undefined })
  })
  const pages = Array.from({ length: 6 }, (_, index) => ({ index, imageUrl: '/api/fixture/' + index }))
  await page.route('http://127.0.0.1:4174/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path.startsWith('/api/fixture/')) return route.fulfill({ contentType: 'image/svg+xml', body: fixture(Number(path.split('/').pop())) })
    if (path === '/api/settings') return route.fulfill({ json: { libraryPaths: [], photoLibraryEnabled: true, photoViewer: { mode: 'page', direction } } })
    if (path === '/api/library/photos/fixture') return route.fulfill({ json: { id: 'fixture', title: 'Long photo book title '.repeat(15), pageCount: pages.length, pages } })
    return route.fulfill({ json: { unlocked: true, pinEnabled: false, items: [], jobs: [], tasks: [], limit: 500, offset: 0, total: 0, enabled: false } })
  })
}

async function ready(page: Page, n: number) {
  await expect.poll(() => page.evaluate(index => performance.getEntriesByType('resource').some(item => item.name.endsWith('/api/fixture/' + index)), n)).toBe(true)
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
}

test('detects consecutive spreads, preserves physical order, skips both pages and respects split', async ({ page }) => {
  await setup(page)
  await page.goto(base + '0')
  await ready(page, 2)
  await page.locator('[data-photo-viewer-turn-next]').click()
  await expect(page.locator(bar)).toContainText('2–3 / 6')
  await expect(page.locator(notice)).toHaveText('识别到可以拼图，自动拼图')
  await expect(page.locator(images).first()).toHaveAttribute('src', '/api/fixture/1')
  await ready(page, 4)
  await page.keyboard.press('ArrowRight')
  await expect(page.locator(bar)).toContainText('4–5 / 6')
  await expect(page.locator(images).first()).toHaveAttribute('src', '/api/fixture/4')
  await expect(page.locator(notice)).toHaveCount(0)
  await page.locator('[data-reader-next]').click()
  await expect(page.locator(bar)).toContainText('6 / 6')
  await expect(page.locator('[data-reader-next]')).toBeDisabled()
  await page.keyboard.press('ArrowLeft')
  await expect(page.locator(bar)).toContainText('4–5 / 6')
  await page.locator('[data-reader-clear-stitch]').click()
  await expect(page.locator(images)).toHaveAttribute('src', '/api/fixture/4')
  await page.keyboard.press('ArrowLeft')
  await expect(page.locator(images)).toHaveAttribute('src', '/api/fixture/3')
  await page.keyboard.press('ArrowLeft')
  await expect(page.locator(bar)).toContainText('2–3 / 6')
  await expect(page.locator(notice)).toHaveCount(0)
})

test('local preference survives reload, leaves manual joins available and syncs with settings', async ({ page }) => {
  await setup(page)
  await page.goto(base + '0')
  await ready(page, 2)
  await page.keyboard.press('PageDown')
  await expect(page.locator(images)).toHaveCount(2)
  await page.locator('[data-reader-settings-trigger]').click()
  await expect(page.locator('[data-reader-auto-stitch]')).toBeChecked()
  await page.locator('[data-reader-auto-stitch]').click()
  await expect(page.locator(images)).toHaveCount(1)
  await page.reload()
  await expect(page.locator(bar)).toBeVisible()
  await page.keyboard.press('PageDown')
  await ready(page, 2)
  await expect(page.locator(images)).toHaveCount(1)
  await page.locator('[data-reader-stitch]').click()
  await page.locator('[data-stitch-index="2"]').click()
  await expect(page.locator(images)).toHaveCount(2)
  await expect(page.locator(notice)).toHaveCount(0)
  await page.goto('http://127.0.0.1:4174/#/settings?section=photos')
  const toggle = page.locator('[data-photo-auto-stitch]')
  await expect(toggle).not.toBeChecked()
  await toggle.click()
  await expect(toggle).toBeChecked()
  await page.goto(base + '0')
  await ready(page, 2)
  await page.keyboard.press('PageDown')
  await expect(page.locator(images)).toHaveCount(2)
})

test('RTL keeps the seam correct with hidden controls and no toast', async ({ page }) => {
  await setup(page, 'rtl')
  await page.setViewportSize({ width: 320, height: 640 })
  await page.goto(base + '0')
  await ready(page, 2)
  await page.locator('[data-photo-viewer-surface]').click()
  await page.keyboard.press('ArrowLeft')
  await expect(page.locator(images)).toHaveCount(2)
  await expect(page.locator(images).first()).toHaveAttribute('src', '/api/fixture/1')
  await expect(page.locator(notice)).toHaveCount(0)
  await expect(page.locator('[data-photo-viewer-chrome-visible]')).toHaveAttribute('data-photo-viewer-chrome-visible', 'false')
})

test('opening on the second half anchors split there and the receipt clears without shifting controls', async ({ page }) => {
  await setup(page)
  await page.setViewportSize({ width: 320, height: 640 })
  await page.goto(base + '2')
  await expect(page.locator(notice)).toBeVisible()
  const receipt = await page.locator(notice).boundingBox()
  const split = page.locator('[data-reader-clear-stitch]')
  const before = await split.boundingBox()
  expect(receipt!.x).toBeGreaterThanOrEqual(0)
  expect(receipt!.x + receipt!.width).toBeLessThanOrEqual(320)
  expect(receipt!.y + receipt!.height).toBeLessThan(110)
  expect(before!.x + before!.width).toBeLessThanOrEqual(320)
  const settings = await page.locator('[data-reader-settings-trigger]').boundingBox()
  expect(before!.x).toBeGreaterThan(settings!.x + settings!.width)
  expect(before!.y).toBeCloseTo(settings!.y, 0)
  await expect(page.locator(notice)).toHaveCount(0, { timeout: 3000 })
  expect(await split.boundingBox()).toEqual(before)
  await page.locator('[data-reader-swap]').click()
  await expect(page.locator(images).first()).toHaveAttribute('src', '/api/fixture/2')
  await page.keyboard.press('Escape')
  await expect(page.locator(images)).toHaveAttribute('src', '/api/fixture/2')
})

test('a late neighbor cannot rearrange the current page or override a manual selection', async ({ page }) => {
  await setup(page)
  let release!: () => void
  const wait = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/fixture/2', async route => { await wait; await route.fallback() })
  await page.goto(base + '1', { waitUntil: 'domcontentloaded' })
  await expect(page.locator(images)).toBeVisible()
  await page.locator('[data-reader-stitch]').click()
  await page.locator('[data-stitch-index="0"]').click()
  release()
  await ready(page, 2)
  await expect(page.locator(bar)).toContainText('1–2 / 6')
  await expect(page.locator(notice)).toHaveCount(0)
})

test('a failed neighbor keeps the page readable, and scroll mode keeps manual controls only', async ({ page }) => {
  await setup(page)
  await page.route('**/api/fixture/2', route => route.abort())
  await page.goto(base + '1')
  await expect(page.locator(images)).toBeVisible()
  await expect(page.locator(images)).toHaveCount(1)
  await page.locator('[data-reader-settings-trigger]').click()
  await page.getByRole('menuitemradio').nth(1).click()
  await page.locator('[data-reader-settings-trigger]').click()
  await expect(page.locator('[data-reader-settings-menu]')).toBeVisible()
  await expect(page.locator('[data-reader-auto-stitch]')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-reader-stitch]')).toBeVisible()
})

test('a wheel gesture enters or leaves a spread in one step', async ({ page }) => {
  await setup(page)
  await page.goto(base + '0')
  await ready(page, 2)
  await page.locator('[data-photo-viewer-surface]').hover()
  await page.mouse.wheel(0, 100)
  await expect(page.locator(bar)).toContainText('2–3 / 6')
  await page.mouse.wheel(0, -100)
  await expect(page.locator(bar)).toContainText('1 / 6')
})

test('places the glass receipt clear of the title and stitch actions to the right of the toolbar', async ({ page }) => {
  await setup(page)
  await page.goto(base + '0')
  await ready(page, 2)
  await page.keyboard.press('PageDown')
  await expect(page.locator(notice)).toBeVisible()
  const receipt = await page.locator(notice).boundingBox()
  const title = await page.locator('[data-photo-viewer-title]').boundingBox()
  const toolbar = await page.locator(bar).boundingBox()
  const actions = await page.locator('[data-reader-stitch-actions]').boundingBox()
  expect(receipt!.x).toBeGreaterThan(title!.x + title!.width)
  expect(receipt!.x + receipt!.width).toBeCloseTo(1268, 0)
  expect(receipt!.y).toBeLessThan(36)
  await expect(page.locator(notice)).toHaveCSS('pointer-events', 'none')
  const glass = await page.locator(bar).evaluate(el => getComputedStyle(el).backgroundColor)
  await expect(page.locator(notice)).toHaveCSS('background-color', glass)
  await expect(page.locator('[data-reader-stitch-actions]')).toHaveCSS('background-color', glass)
  expect(actions!.x).toBeGreaterThan(toolbar!.x + toolbar!.width)
  expect(actions!.y + actions!.height / 2).toBeCloseTo(toolbar!.y + toolbar!.height / 2, 0)
})
