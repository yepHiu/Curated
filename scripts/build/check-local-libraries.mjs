// Run against the disposable, upgraded Server in check-library-upgrade.py.
import assert from 'node:assert/strict'
import { chromium, expect } from '@playwright/test'

const [url, root] = process.argv.slice(2)
const browser = await chromium.launch()
const page = await browser.newPage({ locale: 'zh-CN' })
page.setDefaultTimeout(12000)
const button = (area, name) => area.getByRole('button', { name, exact: true })
const card = page.locator('[data-local-libraries]')
const dialog = page.getByRole('dialog')
try {
  await page.goto(`${url}/#/settings?section=library`)
  await button(card, '新建库').click()
  await card.getByLabel('库名称').fill('Family')
  await card.getByLabel('绝对目录路径 1').fill(root)
  await card.getByLabel('片名 (年份)').check()
  await button(card, '保存').click()
  await button(card, '扫描').click()
  await expect(card).toContainText('1 部影片')
  await button(card, '浏览').click()
  await button(dialog, '收藏').click()
  await dialog.getByRole('button', { name: /Holiday.*2020/ }).click()
  const video = dialog.locator('video')
  await expect.poll(() => video.evaluate(v => v.readyState)).toBeGreaterThan(1)
  await video.evaluate(v => { v.pause(); v.currentTime = 6 })
  await dialog.getByLabel('片名', { exact: true }).fill('Winter trip')
  await dialog.getByLabel('评分').fill('4.5')
  await button(dialog, '保存').click()
  await expect(dialog).toContainText('Winter trip')
  await page.keyboard.press('Escape')
  await button(card, '扫描').click()
  await button(card, '浏览').click()
  await expect(button(dialog, '收藏')).toHaveAttribute('aria-pressed', 'true')
  await dialog.getByRole('button', { name: /Winter trip/ }).click()
  await expect(dialog.getByLabel('评分')).toHaveValue('4.5')
  await expect.poll(() => video.evaluate(v => v.currentTime)).toBeGreaterThanOrEqual(6)
  const legacy = await (await page.request.get(`${url}/api/library/movies/fixture`)).json()
  assert.equal(legacy.libraryId, 'legacy-movies')
  assert.equal(legacy.userRating, 3.5)
  console.log('PASS: Chromium, upgraded Server, new library, playback, rescan, edit, resume and isolation')
} catch (error) {
  console.error(await page.locator('body').innerText())
  throw error
} finally {
  await browser.close()
}
