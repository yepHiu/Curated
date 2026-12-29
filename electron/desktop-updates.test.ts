import { ChildProcess } from "node:child_process"
import { createHash } from "node:crypto"
import { promises as fs } from "node:fs"
import os from "node:os"
import path from "node:path"
import { describe, expect, it, vi } from "vitest"
import { DesktopUpdater, pruneDesktopUpdates, checkDesktopUpdate, downloadDesktopUpdate, isTrustedDesktopSender, launchDesktopInstaller, selectDesktopUpdate } from "./desktop-updates"
import type { DesktopInfo, DesktopUpdateInstallState } from "./desktop-contract"

const info: DesktopInfo = { version: "0.1.0", buildStamp: "20260926.123433", development: false, distribution: "desktop", platform: "macos", arch: "arm64" }
const asset = { component: "desktop", variant: "standalone", channel: "stable", version: "0.2.0", platform: "macos", arch: "arm64", format: "dmg", url: "https://downloads.example.com/desktop.dmg", sha256: "a".repeat(64) }
const feed = "https://updates.example.com/desktop.json"

describe("Desktop updates", () => {
  it("finds its component in an earlier batch independently of later Server releases", async () => {
    const url = "https://github.com/yepHiu/Curated/releases/download/release-20261001/Curated-Desktop-0.2.3-macos-arm64.dmg"
    const manifest = { schema: 1, artifacts: [{ ...asset, version: "0.2.3", url }] }
    const desktopFeed = "https://raw.githubusercontent.com/yepHiu/Curated/release-channels/desktop.json"
    const fetcher = vi.fn().mockImplementation(async () => new Response(JSON.stringify(manifest)))
    expect(await checkDesktopUpdate({ ...info, version: "0.2.2" }, desktopFeed, fetcher)).toEqual({
      status: "update-available", latestVersion: "0.2.3", downloadUrl: url, sha256: asset.sha256,
    })
    expect(await checkDesktopUpdate({ ...info, version: "0.2.3" }, desktopFeed, fetcher)).toEqual({ status: "up-to-date" })
    expect(fetcher.mock.calls.every(([requested]) => requested === desktopFeed)).toBe(true)
  })

  it("selects by component, variant, channel, platform and architecture before comparing numeric versions", () => {
    const artifacts = [asset, { ...asset, version: "0.10.0" }, ...[
      { component: "full" }, { component: "server" }, { variant: "bundle" }, { channel: "dev" },
      { platform: "windows", format: "exe" }, { arch: "x64" }, { format: "zip" },
    ].map((change) => ({ ...asset, version: "9.0.0", ...change }))]
    expect(selectDesktopUpdate({ schema: 1, artifacts }, info)).toEqual({ status: "update-available", latestVersion: "0.10.0", downloadUrl: asset.url, sha256: asset.sha256 })
  })

  it("does not claim current when no compatible artifact exists or offer a downgrade", () => {
    expect(selectDesktopUpdate({ schema: 1, artifacts: [{ ...asset, arch: "x64" }] }, info).status).toBe("no-artifact")
    expect(selectDesktopUpdate({ schema: 1, artifacts: [asset] }, { ...info, version: "0.3.0" }).status).toBe("up-to-date")
  })

  it.each([{ version: "0.2.0-beta" }, { url: "javascript:alert(1)" }, { url: "https://user:pass@example.com/app" }, { sha256: "" }])("rejects malformed matching artifacts: %j", (change) => {
    expect(() => selectDesktopUpdate({ schema: 1, artifacts: [{ ...asset, ...change }] }, info)).toThrow()
  })

  it("never requests a production feed for development, legacy or unconfigured builds", async () => {
    const fetcher = vi.fn()
    expect((await checkDesktopUpdate({ ...info, development: true }, feed, fetcher)).status).toBe("development")
    expect((await checkDesktopUpdate({ ...info, distribution: "legacy" }, feed, fetcher)).status).toBe("bundled")
    expect((await checkDesktopUpdate(info, null, fetcher)).status).toBe("not-configured")
    expect(fetcher).not.toHaveBeenCalled()
  })

  it("checks the configured HTTPS manifest and turns offline, invalid and oversized feeds into errors", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify({ schema: 1, artifacts: [asset] })))
    expect((await checkDesktopUpdate(info, feed, fetcher)).status).toBe("update-available")
    expect(fetcher).toHaveBeenCalledWith(feed, expect.objectContaining({ redirect: "error", cache: "no-store" }))
    for (const response of [new Response("offline", { status: 503 }), new Response("{}"), new Response("x".repeat(1024 * 1024 + 1))]) {
      expect((await checkDesktopUpdate(info, feed, vi.fn().mockResolvedValue(response))).status).toBe("error")
    }
    expect((await checkDesktopUpdate(info, feed, vi.fn().mockRejectedValue(new Error("offline")))).status).toBe("error")
  })

  it("only authorizes the current main frame at the renderer origin", () => {
    const origin = "http://127.0.0.1:5173"
    expect(isTrustedDesktopSender(1, 1, origin + "/settings", true, origin)).toBe(true)
    expect(isTrustedDesktopSender(1, 1, origin, false, origin)).toBe(false)
    expect(isTrustedDesktopSender(2, 1, origin, true, origin)).toBe(false)
    expect(isTrustedDesktopSender(1, 1, "https://example.com", true, origin)).toBe(false)
    expect(isTrustedDesktopSender(1, undefined, origin, true, origin)).toBe(false)
  })

  it("downloads, verifies SHA-256, reuses verified cache, rejects bad checksums, and launches Windows installers", async () => {
    // 使用可控的进程事件验证异步启动结果。
    const tmp = await fs.mkdtemp(path.join(os.tmpdir(), "curated-desktop-update-test-"))
    try {
      const payload = Buffer.from("MZ-fake-windows-installer-binary")
      const sha256 = createHash("sha256").update(payload).digest("hex")
      const artifact = {
        version: "0.2.4",
        downloadUrl: "https://github.com/yepHiu/Curated/releases/download/release-20261229/Curated-Desktop-0.2.4-windows-x64.exe",
        sha256,
        platform: "windows",
      }
      const events: DesktopUpdateInstallState[] = []
      const fetcher = vi.fn().mockImplementation(async () => new Response(payload, { headers: { "content-length": String(payload.byteLength) } }))
      const first = await downloadDesktopUpdate(artifact, tmp, fetcher, (s) => events.push(s))
      expect(first.version).toBe("0.2.4")
      expect(path.basename(first.filePath)).toBe("Curated-Desktop-0.2.4-windows-x64.exe")
      expect(events.at(-1)?.phase).toBe("ready")
      expect(fetcher).toHaveBeenCalledTimes(1)

      const second = await downloadDesktopUpdate(artifact, tmp, fetcher)
      expect(second.filePath).toBe(first.filePath)
      expect(fetcher).toHaveBeenCalledTimes(1)

      const child = new ChildProcess()
      const unref = vi.spyOn(child, "unref").mockImplementation(() => undefined)
      const spawnProcess = vi.fn(() => {
        // 模拟 Windows 异步接受启动请求。
        queueMicrotask(() => child.emit("spawn"))
        return child
      })
      await launchDesktopInstaller(first, "win32", { spawnProcess })
      expect(spawnProcess).toHaveBeenCalledWith(first.filePath, [], { detached: true, stdio: "ignore" })
      expect(unref).toHaveBeenCalledOnce()
      spawnProcess.mockImplementationOnce(() => {
        // 异步启动错误必须返回给 IPC，不能作为成功处理。
        queueMicrotask(() => child.emit("error", new Error("EACCES")))
        return child
      })
      await expect(launchDesktopInstaller(first, "win32", { spawnProcess })).rejects.toThrow("EACCES")
      expect(unref).toHaveBeenCalledOnce()
      await fs.writeFile(first.filePath, "changed after download")
      await expect(launchDesktopInstaller(first, "win32", { spawnProcess })).rejects.toThrow(/checksum/i)
      expect(spawnProcess).toHaveBeenCalledTimes(2)

      const badFetcher = vi.fn().mockResolvedValue(new Response(Buffer.from("corrupted")))
      await expect(downloadDesktopUpdate({ ...artifact, version: "0.2.5", downloadUrl: "https://example.com/bad.exe" }, tmp, badFetcher)).rejects.toThrow(/checksum/i)
      const files = await fs.readdir(tmp)
      expect(files.some((f) => f.endsWith(".part") || f === "bad.exe")).toBe(false)
    } finally {
      await fs.rm(tmp, { recursive: true, force: true })
    }
  })

  it("streams many chunks, rechecks macOS images and propagates opener errors", async () => {
    // 用多块数据覆盖背压场景，避免真实挂载磁盘镜像。
    const tmp = await fs.mkdtemp(path.join(os.tmpdir(), "curated-dmg-"))
    try {
      const chunk = Buffer.alloc(65536, 42)
      const sha256 = createHash("sha256").update(Buffer.concat(Array(24).fill(chunk))).digest("hex")
      const response = new Response(new ReadableStream({
        // 分块传递超过默认流缓冲区的数据。
        start(controller) {
          for (let i = 0; i < 24; i++) controller.enqueue(chunk)
          controller.close()
        },
      }))
      const installer = await downloadDesktopUpdate({ ...asset, downloadUrl: asset.url, sha256 }, tmp, vi.fn().mockResolvedValue(response))
      const openPath = vi.fn().mockResolvedValueOnce("").mockResolvedValueOnce("mount failed")
      await launchDesktopInstaller(installer, "darwin", { openPath })
      expect(openPath).toHaveBeenCalledWith(installer.filePath)
      await expect(launchDesktopInstaller(installer, "darwin", { openPath })).rejects.toThrow("mount failed")
      await fs.writeFile(installer.filePath, "changed")
      await expect(launchDesktopInstaller(installer, "darwin", { openPath })).rejects.toThrow(/checksum/i)
      expect(openPath).toHaveBeenCalledTimes(2)
    } finally {
      await fs.rm(tmp, { recursive: true, force: true })
    }
  })

  it("reports open and write failures and cleans partial files", async () => {
    // 注入跨平台的只读目录与磁盘已满错误。
    const tmp = await fs.mkdtemp(path.join(os.tmpdir(), "curated-write-"))
    try {
      const artifact = { ...asset, downloadUrl: asset.url }
      const fetcher = vi.fn().mockResolvedValueOnce(new Response("body")).mockResolvedValueOnce(new Response("body"))
      const realOpen = fs.open
      vi.spyOn(fs, "open").mockRejectedValueOnce(new Error("EACCES")).mockImplementationOnce(async (...args) => {
        // 真实创建文件后模拟写入失败，确认先关闭再删除。
        const file = await realOpen(...args)
        vi.spyOn(file, "writeFile").mockRejectedValueOnce(new Error("ENOSPC"))
        return file
      })
      await expect(downloadDesktopUpdate(artifact, tmp, fetcher)).rejects.toThrow("EACCES")
      await expect(downloadDesktopUpdate(artifact, tmp, fetcher)).rejects.toThrow("ENOSPC")
      expect(await fs.readdir(tmp)).toEqual([])
    } finally {
      vi.restoreAllMocks()
      await fs.rm(tmp, { recursive: true, force: true })
    }
  })
})

it("invalidates stale downloads and coalesces launches until the OS responds", async () => {
  // 首次下载忽略取消信号并迟到，第二次检查变更版本，第三次只变更摘要。
  const tmp = await fs.mkdtemp(path.join(os.tmpdir(), "curated-update-race-"))
  try {
    const entry = { ...asset, sha256: createHash("sha256").update("body").digest("hex") }
    const started = Promise.withResolvers<void>()
    const first = Promise.withResolvers<Response>()
    const launch = Promise.withResolvers<string>()
    const openPath = vi.fn().mockReturnValue(launch.promise)
    const states: DesktopUpdateInstallState[] = []
    const fetcher = vi.fn(async url => {
      // 隔离清单与二进制请求，让测试主动控制异步顺序。
      if (url === feed) return Response.json({ schema: 1, artifacts: [entry] })
      if (entry.version === asset.version) {
        started.resolve()
        return first.promise
      }
      return new Response("body")
    })
    const updater = new DesktopUpdater(info, feed, tmp, fetcher, state => {
      // 记录实际对外发布的状态。
      states.push(state)
    }, openPath)
    await updater.check()
    const stale = updater.download()
    await started.promise
    entry.version = "0.2.1"
    await updater.check()
    first.resolve(new Response("body"))
    expect((await stale).phase).toBe("idle")
    expect((await updater.install()).phase).toBe("idle")
    expect(openPath).not.toHaveBeenCalled()
    expect(await updater.download()).toMatchObject({ phase: "ready", version: entry.version })
    await updater.check()
    const launches = [updater.install(), updater.install()]
    expect(states.at(-1)?.phase).toBe("launching")
    launch.resolve("")
    await Promise.all(launches)
    expect(openPath).toHaveBeenCalledOnce()
    expect(states.at(-1)?.phase).toBe("ready")
    entry.sha256 = "b".repeat(64)
    await updater.check()
    expect((await updater.install()).phase).toBe("idle")
    expect(openPath).toHaveBeenCalledOnce()
  } finally {
    await fs.rm(tmp, { recursive: true, force: true })
  }
})

it("cleans only owned temporary and obsolete installers and preserves the pending version", async () => {
  // 同目录中无关数据、子目录与还未安装的更新必须保留。
  const tmp = await fs.mkdtemp(path.join(os.tmpdir(), "curated-cache-"))
  try {
    const keep = ["unrelated.exe", "file.part", "Curated-Server-Setup-1.0.0-windows-x64.exe", "Curated-Desktop-1.0.3-macos-arm64.dmg"]
    const old = ["Curated-Desktop-Setup-1.0.1-windows-x64.exe", "Curated-Desktop-1.0.2.dmg", "Curated-Desktop-1.0.4.dmg.12.12345.part"]
    const next = "Curated-Desktop-1.0.4.dmg"
    for (const name of [...old, ...keep, next]) await fs.writeFile(path.join(tmp, name), "data")
    const folder = "Curated-Desktop-1.0.1.dmg"
    await fs.mkdir(path.join(tmp, folder))
    await pruneDesktopUpdates(tmp, "1.0.2")
    expect((await fs.readdir(tmp)).sort()).toEqual([...keep, next, folder].sort())
    await pruneDesktopUpdates(tmp, "1.0.3", true)
    expect((await fs.readdir(tmp)).sort()).toEqual([...keep, folder].sort())
  } finally {
    await fs.rm(tmp, { recursive: true, force: true })
  }
})
