const fs = require("node:fs")
const path = require("node:path")
const { spawn, spawnSync } = require("node:child_process")

const root = path.resolve(__dirname, "..", "..")
const workspace = path.join(root, ".workspace")
const frontend = path.join(workspace, "desktop-test-ui")
const profile = path.join(workspace, "desktop-native-test-profile")

/** 仅在显式准备测试版本时编译；平时启动直接复用已有产物。 */
function buildTestDesktop() {
  const env = { ...process.env, VITE_USE_WEB_API: "true", VITE_API_BASE_URL: "" }
  const pnpmCli = process.env.npm_execpath
  if (!pnpmCli || !fs.existsSync(pnpmCli)) throw new Error("请通过 pnpm desktop:test:build 准备测试版本。")
  for (const args of [["build", "--mode", "desktop-test", "--outDir", ".workspace/desktop-test-ui"], ["build:electron"]]) {
    // pnpm 12 can expose a native executable through npm_execpath.
    const script = /\.[cm]?js$/i.test(pnpmCli)
    const result = spawnSync(script ? process.execPath : pnpmCli, script ? [pnpmCli, ...args] : args, {
      cwd: root, env, stdio: "inherit",
    })
    if (result.error) throw result.error
    if (result.status !== 0) throw new Error(`测试版构建失败：pnpm ${args[0]}`)
  }
}

/** 复用测试 profile；热更新模式连接既有 Vite，默认模式托管静态页面。 */
async function startTestDesktop(hot) {
  if (!fs.existsSync(path.join(root, "electron-dist", "main.js"))) {
    throw new Error("Electron 产物尚未准备，请先运行 pnpm build:electron。")
  }
  if (!hot && !fs.existsSync(path.join(frontend, "index.html"))) {
    throw new Error("测试页面尚未准备，请先运行 pnpm desktop:test:build。")
  }
  const frontendUrl = hot ? "http://127.0.0.1:5173" : "http://127.0.0.1:5183"
  if (hot) {
    let ready = false
    try {
      const response = await fetch(frontendUrl, { signal: AbortSignal.timeout(3000) })
      ready = response.ok && /src="\/@vite\/client"/.test(await response.text())
    } catch { /* 下方给出可执行的启动说明。 */ }
    if (!ready) throw new Error("热更新前端未就绪。请先设置 VITE_USE_WEB_API=true，运行 pnpm dev --host 127.0.0.1 --port 5173 --strictPort，并保持该终端运行。")
  }
  fs.mkdirSync(profile, { recursive: true })
  const env = {
    ...process.env,
    CURATED_ELECTRON_BACKEND_URL: "http://127.0.0.1:8080",
    CURATED_ELECTRON_FRONTEND_URL: frontendUrl,
    CURATED_ELECTRON_FRONTEND_DIR: frontend,
  }
  // 防止父终端遗留的静态目录覆盖热更新页面选择。
  if (hot) delete env.CURATED_ELECTRON_FRONTEND_DIR
  delete env.ELECTRON_RUN_AS_NODE
  const binary = process.platform === "darwin"
    ? path.join(require("./macos-dev-bundle.cjs")("test"), "Contents", "MacOS", "Electron")
    : require("electron")
  const stdout = fs.openSync(path.join(workspace, "desktop-native-test.log"), "a")
  const stderr = fs.openSync(path.join(workspace, "desktop-native-test-error.log"), "a")
  const child = spawn(binary, ["--user-data-dir=" + profile, "--remote-debugging-port=19016", root], {
    cwd: root, env, detached: true, windowsHide: true, stdio: ["ignore", stdout, stderr],
  })
  // 进程创建失败时返回错误，不报告一个不存在的测试窗口。
  child.on("error", error => { console.error(error); process.exitCode = 1 })
  child.unref()
  fs.closeSync(stdout)
  fs.closeSync(stderr)
  fs.writeFileSync(path.join(workspace, "desktop-native-test-process.json"), JSON.stringify({
    pid: child.pid, profile, server: env.CURATED_ELECTRON_BACKEND_URL,
    frontend: env.CURATED_ELECTRON_FRONTEND_URL, frontendMode: hot ? "hot" : "prebuilt", frontendDirectory: hot ? undefined : frontend,
  }, null, 2) + "\n")
  console.log(JSON.stringify({ pid: child.pid, frontendMode: hot ? "hot" : "prebuilt", profile }))
}

async function main() {
  if (process.argv.includes("--build-only")) buildTestDesktop()
  else await startTestDesktop(process.argv.includes("--hot"))
}

main().catch(error => {
  console.error(error.message)
  process.exitCode = 1
})
