import { createHash } from "node:crypto"
import { createReadStream, createWriteStream, promises as fs } from "node:fs"
import path from "node:path"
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

async function computeFileSha256(filePath: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const hash = createHash("sha256")
    const stream = createReadStream(filePath)
    stream.on("data", (chunk) => hash.update(chunk))
    stream.on("error", reject)
    stream.on("end", () => resolve(hash.digest("hex")))
  })
}

export interface VerifiedDesktopArtifact {
  version: string
  downloadUrl: string
  sha256: string
  platform: string
}

export async function downloadDesktopUpdate(
  artifact: VerifiedDesktopArtifact,
  cacheDir: string,
  fetcher: (url: string, init?: RequestInit) => Promise<Response>,
  onProgress?: (state: DesktopUpdateInstallState) => void,
): Promise<{ filePath: string; version: string }> {
  if (!isVersion(artifact.version) || !httpsUrl(artifact.downloadUrl) || !sha256Pattern.test(artifact.sha256)) {
    throw new Error("Invalid Desktop update artifact")
  }
  const expectedSha = artifact.sha256.toLowerCase()
  await fs.mkdir(cacheDir, { recursive: true })
  const fileName = safeInstallerFileName(artifact.downloadUrl, artifact.version, artifact.platform)
  const targetPath = path.join(cacheDir, fileName)

  // Reuse an already downloaded and verified installer if present.
  try {
    const stat = await fs.stat(targetPath)
    if (stat.isFile() && stat.size > 0) {
      onProgress?.({ phase: "verifying", version: artifact.version, receivedBytes: stat.size, totalBytes: stat.size, percent: 100 })
      const existingHash = await computeFileSha256(targetPath)
      if (existingHash === expectedSha) {
        onProgress?.({ phase: "ready", version: artifact.version, receivedBytes: stat.size, totalBytes: stat.size, percent: 100 })
        return { filePath: targetPath, version: artifact.version }
      }
      await fs.rm(targetPath, { force: true })
    }
  } catch {
    // File does not exist yet.
  }

  const partPath = `${targetPath}.${process.pid}.${Date.now()}.part`
  onProgress?.({ phase: "downloading", version: artifact.version, receivedBytes: 0, totalBytes: 0, percent: 0 })

  const response = await fetcher(artifact.downloadUrl, { signal: AbortSignal.timeout(10 * 60_000), cache: "no-store" })
  if (!response.ok || !response.body) {
    throw new Error(`Download failed (HTTP ${response.status})`)
  }
  const contentLengthHeader = response.headers.get("content-length")
  const totalBytes = contentLengthHeader && /^\d+$/.test(contentLengthHeader) ? Number(contentLengthHeader) : 0
  if (totalBytes > maxInstallerBytes) {
    throw new Error("Installer exceeds maximum allowed size")
  }

  const hash = createHash("sha256")
  const reader = response.body.getReader()
  const writer = createWriteStream(partPath, { mode: 0o600 })
  let receivedBytes = 0
  let lastReported = 0

  try {
    while (true) {
      const chunk = await reader.read()
      if (chunk.done) break
      receivedBytes += chunk.value.byteLength
      if (receivedBytes > maxInstallerBytes) {
        throw new Error("Installer exceeds maximum allowed size")
      }
      hash.update(chunk.value)
      if (!writer.write(chunk.value)) {
        await new Promise<void>((resolve, reject) => {
          writer.once("drain", resolve)
          writer.once("error", reject)
        })
      }
      const now = Date.now()
      if (now - lastReported >= 120 || (totalBytes > 0 && receivedBytes >= totalBytes)) {
        lastReported = now
        const percent = totalBytes > 0 ? Math.min(100, Math.round((receivedBytes / totalBytes) * 100)) : undefined
        onProgress?.({ phase: "downloading", version: artifact.version, receivedBytes, totalBytes: totalBytes || undefined, percent })
      }
    }
    await new Promise<void>((resolve, reject) => {
      writer.end((err?: Error | null) => (err ? reject(err) : resolve()))
    })
  } catch (error) {
    writer.destroy()
    await reader.cancel().catch(() => undefined)
    await fs.rm(partPath, { force: true }).catch(() => undefined)
    throw error
  }

  onProgress?.({ phase: "verifying", version: artifact.version, receivedBytes, totalBytes: totalBytes || receivedBytes, percent: 100 })
  const actualSha = hash.digest("hex")
  if (actualSha !== expectedSha) {
    await fs.rm(partPath, { force: true }).catch(() => undefined)
    throw new Error("Installer checksum mismatch")
  }

  await fs.rename(partPath, targetPath)
  onProgress?.({ phase: "ready", version: artifact.version, receivedBytes, totalBytes: totalBytes || receivedBytes, percent: 100 })
  return { filePath: targetPath, version: artifact.version }
}

export async function launchDesktopInstaller(
  filePath: string,
  platform: string,
  deps?: {
    spawnProcess?: typeof spawn
    openPath?: (target: string) => Promise<string>
  },
): Promise<void> {
  const stat = await fs.stat(filePath)
  if (!stat.isFile()) {
    throw new Error("Installer file not found")
  }
  if (platform === "win32" || platform === "windows") {
    if (!filePath.toLowerCase().endsWith(".exe")) {
      throw new Error("Unexpected Windows installer extension")
    }
    const spawnFn = deps?.spawnProcess ?? spawn
    const child = spawnFn(filePath, [], { detached: true, stdio: "ignore" })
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
