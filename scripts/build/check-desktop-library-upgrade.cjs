// Use a disposable profile shared only by the two test launches. Both
// renderer builds are served by their corresponding real Server processes.
const { _electron } = require('@playwright/test')
const { readFileSync } = require('node:fs')
const { join, resolve } = require('node:path')
const assert = require('node:assert/strict')

async function check() {
  const [, , stage, url, profile] = process.argv
  const old = stage === 'old'
  const app = await _electron.launch({
    executablePath: old ? process.env.CURATED_OLD_DESKTOP : require('electron'),
    args: [...(old ? [] : [resolve(__dirname, '../..')]), `--user-data-dir=${profile}`],
    env: { ...process.env, CURATED_ELECTRON_BACKEND_URL: '', CURATED_BACKEND_URL: '' },
  })
  try {
    const userData = await app.evaluate(({ app }) => app.getPath('userData'))
    assert.equal(userData, profile)
    if (old) {
      const launcher = await app.firstWindow()
      // Submit the fixture in one renderer turn. A focused native window may
      // otherwise receive unrelated keystrokes between the two fill calls.
      await launcher.locator('#server-form').evaluate((form, origin) => {
        form.querySelector('#name').value = 'Saved catalog'
        form.querySelector('#url').value = origin
        form.requestSubmit()
      }, url)
      await launcher.getByRole('button', { name: '连接', exact: true }).click()
    }
    const deadline = Date.now() + 25000
    let page
    while (!page && Date.now() < deadline) {
      page = app.windows().find(win => win.url().startsWith(`${url}/`))
      if (!page) await new Promise(resolve => setTimeout(resolve, 100))
    }
    assert.ok(page, 'Desktop did not connect to the disposable Server')
    await page.locator('#app > *').first().waitFor({ state: 'attached', timeout: 18000 })
    await page.evaluate(() => { location.hash = '/detail/fixture' })
    await page.getByText('TEST-123', { exact: false }).first().waitFor({ timeout: 18000 })
    const saved = JSON.parse(readFileSync(join(profile, 'servers.json')))
    assert.equal(saved.servers[0].name, 'Saved catalog')
    assert.equal(saved.servers[0].url, url)
    if (old) {
      await page.evaluate(id => {
        localStorage.setItem('upgrade-id', id)
        document.cookie = 'upgrade=preserved; Max-Age=3600; SameSite=Lax'
      }, saved.servers[0].id)
    } else {
      assert.equal(await page.evaluate(() => localStorage.getItem('upgrade-id')), saved.lastServerId)
      assert.match(await page.evaluate(() => document.cookie), /upgrade=preserved/)
      await page.evaluate(() => { location.hash = '/settings?section=library' })
      await page.locator('[data-local-libraries]').getByText('Family', { exact: true }).waitFor({ timeout: 18000 })
    }
    console.log(`PASS: ${stage} Desktop opened legacy detail through saved connection`)
  } finally {
    await app.close()
  }
}
check().catch(error => { console.error(error); process.exitCode = 1 })
