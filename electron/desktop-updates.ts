import { createHash } from "node:crypto"
import { createReadStream, promises as fs } from "node:fs"
import path from "node:path"
import { once } from "node:events"
import { spawn } from "node:child_process"
import type { DesktopInfo, DesktopUpdateInstallState, DesktopUpdateResult } from "./desktop-contract.js"

export const desktopInfoChannel = "curated:desktop-info"
export const desktopUpdateChannel = "curated:desktop-check-update"
export const desktopUpdateDownloadChannel = "curated:desktop-download-update"
export const desktopUpdateInstallChannel = "curated:desktop-install-update"
export const desktopUpdateProgressChannel = "curated:desktop-update-progress"

const numericVersion = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/
const sha256Pattern = /^[a-fA-F0-9]{64}$/
const maxInstallerBytes = 1024 * 1024 * 1024 // 1 GiB upper safety bound

export function isVersion(value: unknown): value is string {
  return typeof value === "string" && numericVersion.test(value) && value.split(".").every((part) => Number.isSafeInteger(Number(part)))
}

function compareVersions(left: string, right: string): number {
  const a = left.split(".").map(Number)
  const b = right.split(".").map(Number)
  return a[0] - b[0] || a[1] - b[1] || a[2] - b[2]
}

function httpsUrl(value: unknown): value is string {
  if (typeof value !== "string") return false
  try {
    const url = new URL(value)
    return url.protocol === "https:" && !url.username && !url.password
  } catch {
    return false
  }
}

export function selectDesktopUpdate(payload: unknown, info: DesktopInfo): DesktopUpdateResult {
  if (!payload || typeof payload !== "object" || !("schema" in payload) || payload.schema !== 1 || !("artifacts" in payload) || !Array.isArray(payload.artifacts)) {
    throw new Error("Invalid component update manifest")
  }
  const format = info.platform === "windows" ? "exe" : "dmg"
  const candidates: { version: string; url: string; sha256: string }[] = []
  for (const entry of payload.artifacts) {
    if (!entry || typeof entry !== "object") throw new Error("Invalid artifact")
    if (entry.component !== "desktop" || entry.variant !== "standalone" || entry.channel !== "stable" || entry.platform !== info.platform || entry.arch !== info.arch || entry.format !== format) continue
    if (!isVersion(entry.version) || !httpsUrl(entry.url) || typeof entry.sha256 !== "string" || !sha256Pattern.test(entry.sha256)) {
      throw new Error("Invalid Desktop artifact")
    }
    candidates.push({ version: entry.version, url: entry.url, sha256: entry.sha256.toLowerCase() })
  }
  candidates.sort((a, b) => compareVersions(b.version, a.version))
  const latest = candidates[0]
  if (!latest) return { status: "no-artifact" }
  if (compareVersions(latest.version, info.version) <= 0) return { status: "up-to-date" }
  return { status: "update-available", latestVersion: latest.version, downloadUrl: latest.url, sha256: latest.sha256 }
}

export async function checkDesktopUpdate(info: DesktopInfo, feed: string | null, fetcher: (url: string, init?: RequestInit) => Promise<Response>): Promise<DesktopUpdateResult> {
  if (info.development) return { status: "development" }
  if (info.distribution === "legacy") return { status: "bundled" }
  if (!feed) return { status: "not-configured" }
  if (!["windows", "macos"].includes(info.platform) || !["x64", "arm64"].includes(info.arch)) return { status: "unsupported" }
  try {
    if (!isVersion(info.version) || !httpsUrl(feed)) throw new Error("Invalid update configuration")
    const response = await fetcher(feed, { signal: AbortSignal.timeout(15_000), redirect: "error", cache: "no-store" })
    if (!response.ok || !response.body) throw new Error("Feed unavailable")
    const reader = response.body.getReader()
    const chunks: Uint8Array[] = []
    let size = 0
    try {
      while (true) {
        const chunk = await reader.read()
        if (chunk.done) break
        size += chunk.value.byteLength
        if (size > 1024 * 1024) throw new Error("Feed too large")
        chunks.push(chunk.value)
      }
    } finally {
      await reader.cancel()
    }
    return selectDesktopUpdate(JSON.parse(Buffer.concat(chunks).toString("utf8")), info)
  } catch {
    return { status: "error" }
  }
}

export function safeInstallerFileName(downloadUrl: string, version: string, platform: string): string {
  const expectedExt = platform === "windows" ? ".exe" : ".dmg"
  try {
    const base = path.posix.basename(new URL(downloadUrl).pathname)
    if (/^[A-Za-z0-9._-]+$/.test(base) && base.toLowerCase().endsWith(expectedExt)) {
      return base
    }
  } catch {
    // Fall back to deterministic name below.
  }
  return `Curated-Desktop-${version}${expectedExt}`
}

/** 按块读取文件，异步迭代器将读取错误传给调用方。 */
async function computeFileSha256(filePath: string): Promise<string> {
  const hash = createHash("sha256")
  for await (const chunk of createReadStream(filePath)) hash.update(chunk)
  return hash.digest("hex")
}

/** 保留清单摘要，启动前重新核对磁盘内容。 */
export interface DownloadedDesktopInstaller {
  filePath: string
  version: string
  sha256: string
}

export interface VerifiedDesktopArtifact {
  version: string
  downloadUrl: string
  sha256: string
  platform: string
}

/** 仅发布已校验且已关闭的文件，失败时只清理本次创建的临时文件。 */
export async function downloadDesktopUpdate(
  artifact: VerifiedDesktopArtifact,
  cacheDir: string,
  fetcher: (url: string, init?: RequestInit) => Promise<Response>,
  onProgress?: (state: DesktopUpdateInstallState) => void,
  signal?: AbortSignal,
): Promise<DownloadedDesktopInstaller> {
  if (!isVersion(artifact.version) || !httpsUrl(artifact.downloadUrl) || !sha256Pattern.test(artifact.sha256)) {
    throw new Error("Invalid Desktop update artifact")
  }
  const expectedSha = artifact.sha256.toLowerCase()
  await fs.mkdir(cacheDir, { recursive: true })
  const fileName = safeInstallerFileName(artifact.downloadUrl, artifact.version, artifact.platform)
  const targetPath = path.join(cacheDir, fileName)

  const installer = { filePath: targetPath, version: artifact.version, sha256: expectedSha }
  const stat = await fs.lstat(targetPath).catch((error: NodeJS.ErrnoException) => {
    // 仅缓存未命中时继续下载，保留权限等实际错误。
    if (error.code !== "ENOENT") throw error
  })
  if (stat) {
    if (!stat.isFile()) throw new Error("Unexpected installer cache entry")
    if (stat.size > 0 && stat.size <= maxInstallerBytes) {
      onProgress?.({ phase: "verifying", version: artifact.version, receivedBytes: stat.size, totalBytes: stat.size, percent: 100 })
      if (await computeFileSha256(targetPath) === expectedSha) {
        onProgress?.({ phase: "ready", version: artifact.version, receivedBytes: stat.size, totalBytes: stat.size, percent: 100 })
        return installer
      }
    }
    await fs.unlink(targetPath)
  }

  const partPath = `${targetPath}.${process.pid}.${Date.now()}.part`
  onProgress?.({ phase: "downloading", version: artifact.version, receivedBytes: 0, totalBytes: 0, percent: 0 })

  const timeout = AbortSignal.timeout(10 * 60_000)
  const response = await fetcher(artifact.downloadUrl, { signal: signal ? AbortSignal.any([signal, timeout]) : timeout, cache: "no-store" })
  if (!response.ok || !response.body) {
    await response.body?.cancel()
    throw new Error(`Download failed (HTTP ${response.status})`)
  }
  const contentLengthHeader = response.headers.get("content-length")
  const totalBytes = contentLengthHeader && /^\d+$/.test(contentLengthHeader) ? Number(contentLengthHeader) : 0
  if (totalBytes > maxInstallerBytes) {
    await response.body.cancel()
    throw new Error("Installer exceeds maximum allowed size")
  }

  const hash = createHash("sha256")
  const reader = response.body.getReader()
  let receivedBytes = 0
  let lastReported = 0
  let created = false
  try {
    // 逐块等待完整写入，避免 WriteStream 的异步 error 和 drain 监听器泄漏。
    const file = await fs.open(partPath, "wx", 0o600)
    created = true
    try {
      while (true) {
        const chunk = await reader.read()
        if (chunk.done) break
        receivedBytes += chunk.value.byteLength
        if (receivedBytes > maxInstallerBytes) throw new Error("Installer exceeds maximum allowed size")
        hash.update(chunk.value)
        await file.writeFile(chunk.value)
        const now = Date.now()
        if (now - lastReported >= 120 || receivedBytes === totalBytes) {
          lastReported = now
          const percent = totalBytes > 0 ? Math.min(100, Math.round(receivedBytes / totalBytes * 100)) : undefined
          onProgress?.({ phase: "downloading", version: artifact.version, receivedBytes, totalBytes: totalBytes || undefined, percent })
        }
      }
    } finally {
      await file.close()
    }
    onProgress?.({ phase: "verifying", version: artifact.version, receivedBytes, totalBytes: totalBytes || receivedBytes, percent: 100 })
    if (!receivedBytes || hash.digest("hex") !== expectedSha) throw new Error("Installer checksum mismatch")
    signal?.throwIfAborted()
    await fs.rename(partPath, targetPath)
  } catch (error) {
    // 清理失败不覆盖原始写入错误。
    void reader.cancel().catch(() => undefined)
    if (created) await fs.unlink(partPath).catch(() => undefined)
    throw error
  } finally {
    reader.releaseLock()
  }
  onProgress?.({ phase: "ready", version: artifact.version, receivedBytes, totalBytes: totalBytes || receivedBytes, percent: 100 })
  return installer
}

/** 启动前复核缓存摘要，等待操作系统接受启动请求后再返回。 */
export async function launchDesktopInstaller(
  installer: DownloadedDesktopInstaller,
  platform: string,
  deps?: {
    spawnProcess?: typeof spawn
    openPath?: (target: string) => Promise<string>
  },
): Promise<void> {
  const { filePath, sha256 } = installer
  const stat = await fs.lstat(filePath)
  if (!stat.isFile() || !stat.size || stat.size > maxInstallerBytes) {
    throw new Error("Installer file not found")
  }
  if (await computeFileSha256(filePath) !== sha256) throw new Error("Installer checksum mismatch")
  if (platform === "win32" || platform === "windows") {
    if (!filePath.toLowerCase().endsWith(".exe")) {
      throw new Error("Unexpected Windows installer extension")
    }
    const spawnFn = deps?.spawnProcess ?? spawn
    const child = spawnFn(filePath, [], { detached: true, stdio: "ignore" })
    await once(child, "spawn")
    child.unref()
    return
  }
  if (platform === "darwin" || platform === "macos") {
    if (!filePath.toLowerCase().endsWith(".dmg")) {
      throw new Error("Unexpected macOS installer extension")
    }
    if (!deps?.openPath) {
      throw new Error("Installer opener is unavailable")
    }
    const err = await deps.openPath(filePath)
    if (err) throw new Error(err)
    return
  }
  throw new Error("Unsupported platform for installer launch")
}

export function isTrustedDesktopSender(senderId: number, mainWindowId: number | undefined, frameUrl: string | undefined, isMainFrame: boolean, baseUrl: string | undefined): boolean {
  if (senderId !== mainWindowId || !isMainFrame || !frameUrl || !baseUrl) return false
  try {
    return new URL(frameUrl).origin === new URL(baseUrl).origin
  } catch {
    return false
  }
}

/** 只清理独立更新目录中由 Curated 生成的安装包，跳过目录、链接和其他文件。 */
export async function pruneDesktopUpdates(cacheDir: string, version: string, beforeDownload = false): Promise<void> {
  const pattern = /^Curated-Desktop(?:-Setup)?-([0-9]+[.][0-9]+[.][0-9]+)(?:-(?:windows|macos)-(?:x64|arm64))?[.](?:exe|dmg)([.][0-9]+[.][0-9]+[.]part)?$/i
  try {
    if (!(await fs.lstat(cacheDir)).isDirectory()) return
    for (const file of await fs.readdir(cacheDir, { withFileTypes: true })) {
      if (!file.isFile()) continue
      const match = pattern.exec(file.name)
      if (!match || !isVersion(match[1])) continue
      // 启动时保留尚未安装的更新。开始新下载前仅保留目标版本。
      const comparison = compareVersions(match[1], version)
      if (!match[2] && (beforeDownload ? comparison === 0 : comparison > 0)) continue
      // 安装器仍被占用时留到下次启动重试。
      await fs.unlink(path.join(cacheDir, file.name)).catch(() => undefined)
    }
  } catch {
    // 缓存尚不存在或不可访问时不影响启动，实际下载仍会报告写入错误。
  }
}

/** 同一份清单可以复用下载。版本、地址或摘要变化时废弃旧任务及其回调。 */
export class DesktopUpdater {
  private readonly startupCleanup: Promise<void>
  private target?: VerifiedDesktopArtifact
  private installer?: DownloadedDesktopInstaller
  private pendingCheck?: Promise<DesktopUpdateResult>
  private pendingDownload?: Promise<DesktopUpdateInstallState>
  private controller?: AbortController
  private pendingLaunch?: Promise<DesktopUpdateInstallState>
  private state: DesktopUpdateInstallState = { phase: "idle" }

  /** 由主进程注入固定更新源、独立缓存目录及系统打开方式。 */
  constructor(
    private readonly info: DesktopInfo,
    private readonly feed: string | null,
    private readonly cacheDir: string,
    private readonly fetcher: typeof fetch,
    private readonly progress: (state: DesktopUpdateInstallState) => void,
    private readonly openPath: (path: string) => Promise<string>,
  ) {
    this.startupCleanup = !info.development && info.distribution === "desktop"
      ? pruneDesktopUpdates(cacheDir, info.version) : Promise.resolve()
  }

  /** 保持 IPC 返回值与进度事件一致。 */
  private emit(state: DesktopUpdateInstallState) {
    this.state = state
    this.progress(state)
    return state
  }

  /** 同时只检查一次，启动过程中不切换清单。 */
  async check(): Promise<DesktopUpdateResult> {
    if (this.pendingLaunch) await this.pendingLaunch
    this.pendingCheck ??= checkDesktopUpdate(this.info, this.feed, this.fetcher).then(result => {
      // 同版本重新发布也需要按 URL 和摘要判定是否可复用。
      const { latestVersion, downloadUrl, sha256 } = result
      if (result.status === "update-available" && latestVersion && downloadUrl && sha256 &&
          this.target?.version === latestVersion && this.target.downloadUrl === downloadUrl && this.target.sha256 === sha256) {
        this.progress(this.state)
        return result
      }
      this.controller?.abort()
      this.installer = undefined
      this.target = result.status === "update-available" && latestVersion && downloadUrl && sha256
        ? { version: latestVersion, downloadUrl, sha256, platform: this.info.platform } : undefined
      this.emit({ phase: "idle" })
      return result
    }).finally(() => {
      // 允许下一次显式检查。
      this.pendingCheck = undefined
    })
    return this.pendingCheck
  }

  /** 先等待旧文件关闭，再下载新目标，防止同名安装包并发写入。 */
  async download(): Promise<DesktopUpdateInstallState> {
    const target = this.target
    if (this.pendingCheck) await this.pendingCheck
    if (this.controller?.signal.aborted) await this.pendingDownload
    if (!target || target !== this.target || this.pendingLaunch) return this.state
    if (this.pendingDownload) return this.pendingDownload
    this.installer = undefined
    this.controller = new AbortController()
    const { signal } = this.controller
    this.pendingDownload = this.startupCleanup.then(async () => {
      // 启动清理、版本切换和写入严格串行，不会清理正在下载的临时文件。
      await pruneDesktopUpdates(this.cacheDir, target.version, true)
      signal.throwIfAborted()
      return downloadDesktopUpdate(target, this.cacheDir, this.fetcher, state => {
        // 先保存文件身份再发布 ready，过期下载不再更新 UI。
        if (target === this.target && state.phase !== "ready") this.emit(state)
      }, signal)
    }).then(installer => {
      // 即使网络层忽略了取消，也只接受当前任务。
      if (target !== this.target) return this.state
      this.installer = installer
      return this.emit({ phase: "ready", version: target.version, percent: 100 })
    }).catch(error => {
      // 取消旧版本不属于新版本的下载错误。
      if (target !== this.target) return this.state
      return this.emit({ phase: "error", version: target.version, error: error instanceof Error ? error.message : "Download failed" })
    }).finally(() => {
      // 等待清理完成后释放单个写入任务。
      this.pendingDownload = undefined
      this.controller = undefined
    })
    return this.pendingDownload
  }

  /** 只允许启动当前清单已就绪的安装包，系统接受后允许用户取消并重试。 */
  async install(): Promise<DesktopUpdateInstallState> {
    const target = this.target
    if (this.pendingCheck) await this.pendingCheck
    if (this.pendingLaunch) return this.pendingLaunch
    const installer = this.installer
    if (!target || target !== this.target || !installer || this.state.phase !== "ready" ||
        installer.version !== target.version || installer.sha256 !== target.sha256) return this.state
    this.emit({ phase: "launching", version: target.version, percent: 100 })
    this.pendingLaunch = launchDesktopInstaller(installer, this.info.platform, { openPath: this.openPath }).then(() => {
      // 打开向导或 DMG 并不代表已完成升级。
      return this.emit({ phase: "ready", version: target.version, percent: 100 })
    }).catch(error => {
      // 重新下载会复核缓存，必要时替换损坏的文件。
      this.installer = undefined
      return this.emit({ phase: "error", version: target.version, error: error instanceof Error ? error.message : "Launch failed" })
    }).finally(() => {
      // 在系统响应前合并重复点击。
      this.pendingLaunch = undefined
    })
    return this.pendingLaunch
  }
}
