/* 使用隔离 profile 与受限本地 Server 夹具，验证新旧 Desktop 升级后的连接档案与会话保留。 */
const { createRequire } = require('node:module')
const { mkdtempSync, rmSync, readFileSync } = require('node:fs')
const { tmpdir } = require('node:os')
const { createServer } = require('node:http')
const path = require('node:path')
const assert = require('node:assert/strict')
const { _electron } = createRequire(require.resolve('@playwright/test/package.json'))('playwright')

/** 入口函数：依次启动基线版与新版 Desktop，校验 servers.json、localStorage 与 Cookie 保留。 */
;(async () => {
  const profile = mkdtempSync(path.join(tmpdir(), 'curated-upgrade-'))
  let modern = false
  /** 模拟待连接 Server 的健康检查、身份接口与业务页面响应。 */
  const server = createServer((req, res) => {
    res.setHeader('Content-Type', 'application/json')
    if (req.url === '/api/health') return res.end(JSON.stringify({ name: 'curated', version: modern ? '1.8.2' : '1.6.0' }))
    if (req.url === '/api/server-info') {
      if (!modern) { res.statusCode = 423; return res.end('{"error":{"code":"AUTH_LOCKED"}}') }
      return res.end(JSON.stringify({ product: 'curated-server', serverId: '18a31111-36e0-424b-9f9f-d1e9cfb74ed2', name: 'Upgrade fixture', version: '1.8.2', protocolVersion: 1, desktopBridgeVersion: 1 }))
    }
    res.setHeader('Content-Type', 'text/html')
    res.end('<!doctype html><html><body>Upgrade fixture</body></html>')
  })
  /** 异步启动本地 HTTP 夹具服务器。 */
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const url = `http://127.0.0.1:${server.address().port}`
  /** 使用独立 userData 目录启动指定路径的 Electron 可执行文件。 */
  const launch = executablePath => _electron.launch({ executablePath, args: ['--user-data-dir=' + profile], env: { ...process.env, CURATED_ELECTRON_BACKEND_URL: '', CURATED_BACKEND_URL: '' } })
  /** 轮询等待 Desktop 打开并加载目标 Server 页面的主窗口。 */
  const connected = async app => {
    const deadline = Date.now() + 25000
    while (Date.now() < deadline) {
      /** 匹配 URL 前缀为目标测试地址的已打开窗口。 */
      const page = app.windows().find(p => p.url().startsWith(url))
      if (page) { await page.waitForLoadState(); return page }
      /** 短暂等待窗口完成导航后再重试检查。 */
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    throw new Error('Desktop did not connect to the compatible Server')
  }
  let app
  try {
    app = await launch(process.argv[2])
    const launcher = await app.firstWindow()
    await launcher.locator('#server-address').fill(url)
    await launcher.locator('form button[type="submit"]').click()
    const old = await connected(app)
    /** 在旧版会话分区写入前端持久化标记与 Cookie。 */
    await old.evaluate(() => { localStorage.setItem('upgrade-marker', 'preserved'); document.cookie = 'upgrade=preserved; Max-Age=3600; SameSite=Lax' })
    /** 读取当前 Electron 应用的 userData 路径。 */
    const userData = await app.evaluate(({ app }) => app.getPath('userData'))
    await app.close(); app = undefined
    const original = JSON.parse(readFileSync(path.join(userData, 'servers.json')))
    // 先升级 Desktop，此时远端 Server 仍处于未提供 server-info 的旧协议状态。
    app = await launch(process.argv[3])
    let current = await connected(app)
    /** 校验升级后同一来源分区的 localStorage 标记依然存在。 */
    assert.equal(await current.evaluate(() => localStorage.getItem('upgrade-marker')), 'preserved')
    /** 校验升级后同一来源分区的 Cookie 依然存在。 */
    assert.match(await current.evaluate(() => document.cookie), /upgrade=preserved/)
    await app.close(); app = undefined
    modern = true
    // 再升级 Server，首次绑定持久化 serverId UUID。
    app = await launch(process.argv[3])
    current = await connected(app)
    /** 校验绑定 serverId 后原有 localStorage 仍未丢失。 */
    assert.equal(await current.evaluate(() => localStorage.getItem('upgrade-marker')), 'preserved')
    /** 校验绑定 serverId 后原有 Cookie 仍未丢失。 */
    assert.match(await current.evaluate(() => document.cookie), /upgrade=preserved/)
    const final = JSON.parse(readFileSync(path.join(userData, 'servers.json')))
    assert.equal(final.lastServerId, original.lastServerId)
    assert.equal(final.servers[0].id, original.servers[0].id)
    assert.equal(final.servers[0].name, original.servers[0].name)
    assert.equal(final.servers[0].serverId, '18a31111-36e0-424b-9f9f-d1e9cfb74ed2')
    console.log('Desktop 0.2.9 -> current; Server 1.6.0 -> 1.8.2: records, localStorage and cookies preserved')
  } finally {
    if (app) await app.close()
    /** 关闭测试结束后的本地 HTTP 夹具服务器。 */
    await new Promise(resolve => server.close(resolve))
    rmSync(profile, { recursive: true, force: true })
  }
})().catch(error => {
  /** 输出失败详情并设置非零退出码供 CI 识别。 */
  console.error(error); process.exitCode = 1
})
