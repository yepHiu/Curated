import {
  app,
  BrowserWindow,
  dialog,
  ipcMain,
  session,
  nativeImage,
  Menu,
  shell,
  Tray,
  type MenuItemConstructorOptions,
  type OpenDialogOptions,
} from "electron"
import { probeServer as probeIdentity, localServerSuggestion, connectionPartition, hasServerIdentityChanged } from "./connections.js"
import { discoverServers } from "./discovery.js"
import { installDesktopPlayback } from "./playback-desktop.js"
import { shouldUsePrebuiltFrontend, startPrebuiltFrontend, type PrebuiltFrontend } from "./prebuilt-frontend.js"
import { DesktopPreferencesStore, desktopProxyStatus, proxyConfiguration, validatePreferences, type DesktopPreferences } from "./settings.js"
import path from "node:path"
import { existsSync, readFileSync } from "node:fs"
import { fileURLToPath, pathToFileURL } from "node:url"
import type { DesktopInfo, DesktopUpdateInstallState, DesktopUpdateResult } from "./desktop-contract.js"
import {
  checkDesktopUpdate,
  desktopInfoChannel,
  desktopUpdateChannel,
  desktopUpdateDownloadChannel,
  desktopUpdateInstallChannel,
  desktopUpdateProgressChannel,
  downloadDesktopUpdate,
  isTrustedDesktopSender,
  isVersion,
  launchDesktopInstaller,
  type DownloadedDesktopInstaller,
  type VerifiedDesktopArtifact,
} from "./desktop-updates.js"

import { normalizeServerUrl, probeServer, serverSessionPartition, ServerConnectionStore, type SavedServer } from "./server-connections.js"

import { defaultBackendBaseUrl, resolveBackendBaseUrl, startBackend, type ManagedBackend } from "./backend-process.js"
import {
  buildTrayMenuModel,
  shouldMarkCuratedDesktopRequest,
  pickDirectoryChannel,
  resolveAppIconPath,
  selectedDirectoryFromOpenDialogResult,
  shouldHideWindowOnClose,
  withCuratedDesktopVersion,
  withCuratedDesktopRequestHeaders,
  shouldStopBackendOnQuit,
  shouldUseApplicationMenu,
  type TrayMenuActionId,
  type TrayMenuModelItem,
} from "./desktop-shell.js"
import {
  shouldStartDevFrontend,
  shouldStopFrontendOnQuit,
  startFrontend,
  resolveRendererBaseUrl,
  type ManagedFrontend,
} from "./frontend-process.js"

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const desktopRelease = JSON.parse(readFileSync(path.join(__dirname, "desktop-release.json"), "utf8"))
if (desktopRelease.schema !== 1 || !isVersion(desktopRelease.version) || typeof desktopRelease.buildStamp !== "string" || !/^\d{8}\.\d{6}$/.test(desktopRelease.buildStamp) || !["legacy", "desktop"].includes(desktopRelease.distribution) || !(desktopRelease.updateFeed === null || typeof desktopRelease.updateFeed === "string")) {
  throw new Error("Invalid Desktop release metadata")
}
const desktopInfo: DesktopInfo = {
  version: desktopRelease.version,
  buildStamp: desktopRelease.buildStamp,
  development: !app.isPackaged,
  distribution: desktopRelease.distribution,
  platform: process.platform === "darwin" ? "macos" : process.platform === "win32" ? "windows" : process.platform,
  arch: process.arch,
}
let pendingDesktopCheck: Promise<DesktopUpdateResult> | undefined
let pendingDesktopDownload: Promise<DesktopUpdateInstallState> | undefined
let lastVerifiedDesktopArtifact: VerifiedDesktopArtifact | undefined
let downloadedDesktopInstaller: DownloadedDesktopInstaller | undefined
let desktopUpdateInstallState: DesktopUpdateInstallState = { phase: "idle" }

let mainWindow: BrowserWindow | undefined
let connectionWindow: BrowserWindow | undefined
let loadingConnection: { window: BrowserWindow; renderer: string; server: string } | undefined
let serverStore: ServerConnectionStore | undefined
let connectionError = ""
let connecting = false
let forgettingServer = false
let currentServerUrl: string | undefined
const connectionPageUrl = pathToFileURL(path.join(__dirname, "launcher", "index.html")).href
let managedBackend: ManagedBackend | undefined
let managedFrontend: ManagedFrontend | undefined
let prebuiltFrontend: PrebuiltFrontend | undefined
let rendererBaseUrl: string | undefined
let appIconPath: string | undefined
let appTray: Tray | undefined
let isQuitting = false
let isSystemSessionEnding = false

const originalUserData = app.getPath("userData")
app.setName(process.platform === "darwin" ? "Curated Desktop" : "Curated")
app.setPath("userData", originalUserData)
let preferencesStore: DesktopPreferencesStore
let runningPreferences: DesktopPreferences
let networkSession: Electron.Session
let connectionAttempt: AbortController | undefined
let discoveryScan: AbortController | undefined
let nativePlayback: ReturnType<typeof installDesktopPlayback> | undefined
let connectionGeneration = 0
let playbackTransitioning = false
const desktopFetch: typeof fetch = (input, init) => networkSession.fetch(input instanceof URL ? input.href : input, { ...init, credentials: "omit" })

const singleInstanceLock = app.requestSingleInstanceLock()
if (!singleInstanceLock) {
  app.quit()
} else {
  if (process.platform === "win32") {
    app.setAppUserModelId("com.curated.desktop")
  }

  app.on("second-instance", () => {
    showMainWindow()
  })

  app.whenReady()
    .then(async () => {
      if (!shouldUseApplicationMenu(process.platform)) {
        Menu.setApplicationMenu(null)
      }
      appIconPath = resolveAppIconPath(app.getAppPath())
      // Let Finder and the Dock share the bundle's native icon and appearance.
      // Only development runtimes with Electron's own icon need a PNG override.
      if (process.platform === "darwin") {
        const dockIconPath = path.join(app.getAppPath(), "public", "Curated-desktop-icon-macos.png")
        if (existsSync(dockIconPath)) app.dock?.setIcon(dockIconPath)
      }
      preferencesStore = new DesktopPreferencesStore(app.getPath("userData"))
      runningPreferences = preferencesStore.read()
      networkSession = session.fromPartition("curated-connection-probes")
      const proxyReady = networkSession.setProxy(proxyConfiguration(runningPreferences))
      nativePlayback = installDesktopPlayback({ directory: __dirname, appPath: app.getAppPath(),
        userData: app.getPath("userData"), packaged: app.isPackaged, focusMain: () => { if (!isQuitting) showMainWindow() },
        current: () => !isQuitting && !playbackTransitioning && mainWindow && !mainWindow.isDestroyed() && currentServerUrl && rendererBaseUrl
          ? { window: mainWindow, origin: currentServerUrl, renderer: rendererBaseUrl, generation: String(connectionGeneration) } : undefined })
      registerDesktopIpc()
      createAppTray()
      installApplicationMenu()
      let slowStartupTimer: ReturnType<typeof setTimeout> | undefined
      try {
        serverStore = new ServerConnectionStore(path.join(app.getPath("userData"), "servers.json"))
        const initialServers = serverStore.snapshot()
        const explicitUrl = process.env.CURATED_ELECTRON_BACKEND_URL || process.env.CURATED_BACKEND_URL
        const localSeedNeeded = desktopInfo.distribution === "desktop" && process.platform === "win32" &&
          process.argv.includes("--curated-connect-local") && initialServers.servers.length === 0
        const hasStartupTarget = Boolean(
          initialServers.servers.find(s => s.id === initialServers.lastServerId) ||
          explicitUrl ||
          (app.isPackaged && desktopInfo.distribution === "legacy" && initialServers.servers.length === 0),
        )
        // 已有连接目标时避免启动即弹出连接窗口产生闪烁；仅无目标、慢连接或失败时展示。
        if (!hasStartupTarget && !localSeedNeeded) {
          showConnections()
        } else {
          slowStartupTimer = setTimeout(() => {
            if (!isQuitting && !mainWindow && !connectionWindow) {
              showConnections()
            }
          }, 800)
        }
        await proxyReady
        // Full only seeds an empty connection profile, using Server's actual bind address.
        if (localSeedNeeded) {
          for (let attempt = 0; attempt < 20; attempt++) {
            try {
              const hint = JSON.parse(readFileSync(path.join(process.env.LOCALAPPDATA || "", "Curated", "server-connection.json"), "utf8"))
              const url = normalizeServerUrl(hint.url)
              if (hint.schema !== 1 || !["127.0.0.1", "localhost", "[::1]"].includes(new URL(url).hostname)) throw new Error("Invalid local Server hint")
              await probeServer(url, desktopFetch)
              const local = serverStore.save({ name: "本机服务器", url })
              serverStore.remember(local.id)
              break
            } catch {
              if (attempt === 19) connectionError = "本机服务器尚未就绪，请确认 Server 已启动后添加连接。"
              else await new Promise(resolve => setTimeout(resolve, 500))
            }
          }
        }
        const state = serverStore.snapshot()
        const last = state.servers.find(s => s.id === state.lastServerId)
        const useLegacyLocal = app.isPackaged && desktopInfo.distribution === "legacy" && !explicitUrl && (last?.url === defaultBackendBaseUrl(app.isPackaged) || state.servers.length === 0)
        if (!useLegacyLocal && (last || explicitUrl)) {
          const target = last ?? serverStore.save({ name: "Curated Server", url: normalizeServerUrl(explicitUrl) })
          await connectServer(target, false)
        } else if (useLegacyLocal) {
          connecting = true
          const backendBaseUrl = resolveBackendBaseUrl(process.env, app.isPackaged)
          const [backend, frontend] = await Promise.all([
            startBackend({ appPath: app.getAppPath(), baseUrl: backendBaseUrl, env: process.env, isPackaged: app.isPackaged }),
            shouldStartDevFrontend({ isPackaged: app.isPackaged })
              ? startFrontend({ appPath: app.getAppPath(), backendBaseUrl, env: process.env })
              : Promise.resolve(undefined),
          ])
          managedBackend = backend
          managedFrontend = frontend
          const local = last ?? serverStore.save({ name: "本机服务器", url: managedBackend.baseUrl })
          connecting = false
          await connectServer(local, false)
        } else {
          showConnections()
        }
      } catch (error) {
        connecting = false
        connectionError = error instanceof Error ? error.message : "连接失败，请重试。"
        showConnections()
      } finally {
        clearTimeout(slowStartupTimer)
      }
    })
    .catch((error: unknown) => {
      console.error("Curated Electron startup failed", error)
      app.quit()
    })
}

app.on("activate", () => {
  // macOS Dock 激活也要恢复仍存在的隐藏窗口；启动未就绪或退出中不创建窗口。
  if (!app.isReady() || isQuitting) return
  showMainWindow()
})

app.on("window-all-closed", () => {
  if (process.platform !== "darwin" && isQuitting) {
    app.quit()
  }
})

app.on("before-quit", () => {
  isQuitting = true
  connectionAttempt?.abort()
  discoveryScan?.abort()
})

// 真正退出时等待播放器、预编译页面监听及自建服务回收。
app.on("will-quit", async (event) => {
  if (!managedBackend && !managedFrontend && !nativePlayback && !prebuiltFrontend) {
    return
  }
  event.preventDefault()
  const playback = nativePlayback
  nativePlayback = undefined
  await playback?.stop()
  await prebuiltFrontend?.stop()
  prebuiltFrontend = undefined
  const backend = managedBackend
  const frontend = managedFrontend
  managedBackend = undefined
  managedFrontend = undefined
  rendererBaseUrl = undefined
  if (frontend && shouldStopFrontendOnQuit({ attachedToExistingFrontend: frontend.attachedToExisting })) {
    await frontend.stop()
  }
  if (backend && shouldStopBackendOnQuit({ attachedToExistingBackend: backend.attachedToExisting })) {
    await backend.stop()
  }
  app.exit(0)
})

function createMainWindow(
  baseUrl: string,
  iconPath?: string,
  backendBaseUrl = baseUrl,
  partition = serverSessionPartition(backendBaseUrl),
): BrowserWindow {
  const window = new BrowserWindow({
    width: 1280,
    height: 820,
    minWidth: 960,
    minHeight: 640,
    autoHideMenuBar: true,
    show: false,
    title: "Curated",
    ...(process.platform === "darwin" ? {
      titleBarStyle: "hiddenInset" as const,
      trafficLightPosition: { x: 24, y: 20 },
    } : {}),
    ...(iconPath ? { icon: iconPath } : {}),
    webPreferences: {
      partition,
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      preload: path.join(__dirname, "preload.cjs"),
    },
  })

  handleWindowsSessionShutdown(window)
  window.on("close", (event) => {
    if (!shouldHideWindowOnClose({ isQuitting, isSystemSessionEnding })) {
      return
    }
    event.preventDefault()
    window.hide()
  })
  window.on("closed", () => {
    if (mainWindow === window) {
      mainWindow = undefined
    }
  })

  window.webContents.setWindowOpenHandler(({ url }) => {
    openExternalUrl(url)
    return { action: "deny" }
  })
  const guardNavigation = (event: Electron.Event, url: string) => {
    if (isAllowedAppUrl(url, baseUrl)) {
      return
    }
    event.preventDefault()
    openExternalUrl(url)
  }
  window.webContents.on("will-navigate", guardNavigation)
  window.webContents.on("will-redirect", guardNavigation)
  window.webContents.on("did-fail-load", (_event, code, _description, _url, isMainFrame) => {
    if (isMainFrame && code !== -3 && mainWindow === window) {
      connectionError = "页面加载失败，请重试或连接其他服务器。"
      showConnections()
    }
  })

  window.webContents.session.setPermissionCheckHandler(() => false)
  window.webContents.session.setPermissionRequestHandler((_contents, _permission, callback) => callback(false))
  window.webContents.on("will-attach-webview", event => event.preventDefault())
  window.webContents.on("render-process-gone", () => { if (mainWindow === window) showConnections() })
  installDesktopClientMarker(window, backendBaseUrl)
  return window
}

function installDesktopClientMarker(window: BrowserWindow, backendBaseUrl: string): void {
  const origin = new URL(backendBaseUrl).origin
  window.webContents.session.webRequest.onBeforeSendHeaders(
    { urls: [`${origin}/*`] },
    (details, callback) => {
      if (!shouldMarkCuratedDesktopRequest(details.url, backendBaseUrl)) {
        callback({ requestHeaders: details.requestHeaders })
        return
      }
      callback({
        requestHeaders: withCuratedDesktopRequestHeaders(details.requestHeaders, desktopInfo.version),
      })
    },
  )
}

function createAppTray(): void {
  if (appTray || !appIconPath) {
    return
  }
  const icon = nativeImage.createFromPath(appIconPath)
  if (icon.isEmpty()) return
  appTray = new Tray(process.platform === "darwin" ? icon.resize({ width: 18, height: 18 }) : icon)
  appTray.setToolTip("Curated - local media library")
  appTray.on("click", () => {
    showMainWindow()
  })
  appTray.on("double-click", () => {
    showMainWindow()
  })
  refreshTrayMenu()
}

function refreshTrayMenu(): void {
  if (!appTray) {
    return
  }
  const menuModel = buildTrayMenuModel({
    baseUrl: rendererBaseUrl ?? "http://127.0.0.1:8081",
    attachedToExistingBackend: !managedBackend || managedBackend.attachedToExisting,
  })
  appTray.setContextMenu(Menu.buildFromTemplate(menuModel.map((item) => {
    const result = toElectronTrayMenuItem(item)
    if (item.type !== "separator" && ["open-browser", "open-settings"].includes(item.id)) result.enabled = Boolean(rendererBaseUrl)
    if (item.type !== "separator" && item.id === "backend-status") result.label = currentServerUrl ? `当前服务器：${currentServerUrl}` : "未连接服务器"
    return result
  })))
}

function toElectronTrayMenuItem(item: TrayMenuModelItem): MenuItemConstructorOptions {
  if (item.type === "separator") {
    return { type: "separator" }
  }
  return {
    label: item.label,
    enabled: item.enabled,
    click: item.enabled === false ? undefined : () => handleTrayMenuAction(item.id, item.url),
  }
}

function handleTrayMenuAction(actionId: TrayMenuActionId, url?: string): void {
  switch (actionId) {
    case "open-curated":
      showMainWindow()
      break
    case "open-browser":
      if (url) {
        openExternalUrl(url)
      }
      break
    case "open-settings":
      showMainWindow(url)
      break
    case "open-servers":
      showConnections()
      break
    case "quit":
      quitFromTray()
      break
    case "app-title":
    case "backend-status":
      break
  }
}

/** 恢复现有主窗口及其页面；尚未连接时显示本地服务器管理窗口。 */
function showMainWindow(initialUrl?: string): void {
  if (!mainWindow || mainWindow.isDestroyed() || !rendererBaseUrl) {
    showConnections()
    return
  }
  if (initialUrl) {
    void mainWindow.loadURL(withCuratedDesktopVersion(initialUrl, app.getVersion()))
  }
  if (mainWindow.isMinimized()) {
    mainWindow.restore()
  }
  mainWindow.show()
  mainWindow.focus()
}

function quitFromTray(): void {
  isQuitting = true
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.destroy()
  }
  app.quit()
}

function registerDesktopIpc(): void {
  const assertSender = (event: Electron.IpcMainInvokeEvent) => {
    const loading = loadingConnection?.window.webContents.id === event.sender.id ? loadingConnection : undefined
    if (!isTrustedDesktopSender(event.sender.id, loading?.window.webContents.id ?? mainWindow?.webContents.id, event.senderFrame?.url, event.senderFrame === event.sender.mainFrame, loading?.renderer ?? rendererBaseUrl)) {
      throw new Error("Untrusted Desktop IPC sender")
    }
  }
  ipcMain.handle(desktopInfoChannel, (event) => {
    assertSender(event)
    return { ...desktopInfo, serverOrigin: loadingConnection?.window.webContents.id === event.sender.id ? loadingConnection.server : currentServerUrl }
  })
  const emitDesktopUpdateProgress = (state: DesktopUpdateInstallState) => {
    desktopUpdateInstallState = state
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send(desktopUpdateProgressChannel, state)
    }
  }
  ipcMain.handle(desktopUpdateChannel, (event) => {
    assertSender(event)
    pendingDesktopCheck ??= checkDesktopUpdate(desktopInfo, desktopRelease.updateFeed, desktopFetch).then((result) => {
      if (result.status === "update-available" && result.latestVersion && result.downloadUrl && result.sha256) {
        lastVerifiedDesktopArtifact = {
          version: result.latestVersion,
          downloadUrl: result.downloadUrl,
          sha256: result.sha256,
          platform: desktopInfo.platform,
        }
        if (downloadedDesktopInstaller && downloadedDesktopInstaller.version !== result.latestVersion) {
          downloadedDesktopInstaller = undefined
          emitDesktopUpdateProgress({ phase: "idle" })
        }
      } else {
        lastVerifiedDesktopArtifact = undefined
      }
      return result
    }).finally(() => {
      pendingDesktopCheck = undefined
    })
    return pendingDesktopCheck
  })
  ipcMain.handle(desktopUpdateDownloadChannel, async (event) => {
    assertSender(event)
    if (pendingDesktopDownload) return pendingDesktopDownload
    if (!lastVerifiedDesktopArtifact) {
      const checked = await checkDesktopUpdate(desktopInfo, desktopRelease.updateFeed, desktopFetch)
      if (checked.status === "update-available" && checked.latestVersion && checked.downloadUrl && checked.sha256) {
        lastVerifiedDesktopArtifact = {
          version: checked.latestVersion,
          downloadUrl: checked.downloadUrl,
          sha256: checked.sha256,
          platform: desktopInfo.platform,
        }
      }
    }
    const artifact = lastVerifiedDesktopArtifact
    if (!artifact) {
      const failed: DesktopUpdateInstallState = { phase: "error", error: "No verified Desktop update available" }
      emitDesktopUpdateProgress(failed)
      return failed
    }
    const updatesDir = path.join(app.getPath("userData"), "updates")
    pendingDesktopDownload = downloadDesktopUpdate(artifact, updatesDir, desktopFetch, emitDesktopUpdateProgress)
      .then((ready) => {
        downloadedDesktopInstaller = ready
        return desktopUpdateInstallState
      })
      .catch((error) => {
        const failed: DesktopUpdateInstallState = {
          phase: "error",
          version: artifact.version,
          error: error instanceof Error ? error.message : "Download failed",
        }
        emitDesktopUpdateProgress(failed)
        return failed
      })
      .finally(() => {
        pendingDesktopDownload = undefined
      })
    return pendingDesktopDownload
  })
  ipcMain.handle(desktopUpdateInstallChannel, async (event) => {
    assertSender(event)
    if (!downloadedDesktopInstaller) {
      const failed: DesktopUpdateInstallState = { phase: "error", error: "Installer has not been downloaded yet" }
      emitDesktopUpdateProgress(failed)
      return failed
    }
    try {
      emitDesktopUpdateProgress({ phase: "launching", version: downloadedDesktopInstaller.version, percent: 100 })
      await launchDesktopInstaller(downloadedDesktopInstaller, process.platform, {
        openPath: (target) => shell.openPath(target),
      })
      return desktopUpdateInstallState
    } catch (error) {
      const failed: DesktopUpdateInstallState = {
        phase: "error",
        version: downloadedDesktopInstaller.version,
        error: error instanceof Error ? error.message : "Failed to launch installer",
      }
      emitDesktopUpdateProgress(failed)
      return failed
    }
  })
  ipcMain.handle("curated:add-server", (event, input: unknown) => {
    assertSender(event)
    if (event.sender.id !== mainWindow?.webContents.id) throw new Error("无效的连接请求。")
    if (!serverStore) throw new Error("无法读取服务器列表。")
    if (connecting || forgettingServer) throw new Error("正在处理服务器连接，请稍候。")
    serverStore.add(input)
    connectionWindow?.webContents.send("curated:servers-changed")
  })
  ipcMain.handle("curated:server-connections", (event) => {
    assertSender(event)
    if (!serverStore) throw new Error("无法读取服务器列表。")
    return { servers: serverStore.snapshot().servers, currentServerUrl: loadingConnection?.window.webContents.id === event.sender.id ? loadingConnection.server : currentServerUrl, connecting }
  })
  ipcMain.handle("curated:open-servers", async (event, serverId: unknown) => {
    assertSender(event)
    if (serverId === undefined) { showConnections(); return }
    if (event.sender.id !== mainWindow?.webContents.id || typeof serverId !== "string") throw new Error("无效的连接请求。")
    const target = serverStore?.snapshot().servers.find(server => server.id === serverId)
    if (!target) throw new Error("服务器记录不存在，请刷新列表。")
    if (connecting || forgettingServer) throw new Error("正在处理服务器连接，请稍候。")
    if (target.url === currentServerUrl) return
    await connectServer(target, true, mainWindow)
  })
  const requireLauncher = (event: Electron.IpcMainInvokeEvent) => {
    if (event.sender.id !== connectionWindow?.webContents.id || event.senderFrame !== event.sender.mainFrame || event.senderFrame?.url !== connectionPageUrl) throw new Error("Untrusted connection manager")
  }
  const requireDevelopmentLauncher = (event: Electron.IpcMainInvokeEvent) => {
    requireLauncher(event)
    if (app.isPackaged) throw new Error("Debug tools are available only in development")
  }
  ipcMain.handle("curated:connection-debug-info", event => {
    requireDevelopmentLauncher(event)
    const state = serverStore?.snapshot()
    return {
      version: desktopInfo.version, buildStamp: desktopInfo.buildStamp,
      platform: desktopInfo.platform, arch: desktopInfo.arch,
      activeUrl: currentServerUrl, lastUrl: state?.servers.find(item => item.id === state.lastServerId)?.url,
      savedCount: state?.servers.length ?? 0, proxyMode: runningPreferences.proxyMode,
    }
  })
  ipcMain.handle("curated:connection-debug-probe", async (event, input: unknown) => {
    requireDevelopmentLauncher(event)
    const url = normalizeServerUrl(input)
    const started = performance.now()
    const info = await probeIdentity(url, undefined, desktopFetch)
    return { url, name: info.name, version: info.version, serverId: info.serverId, legacy: info.legacy === true, latencyMs: Math.round(performance.now() - started) }
  })
  ipcMain.handle("curated:connection-debug-devtools", event => {
    requireDevelopmentLauncher(event)
    connectionWindow?.webContents.openDevTools({ mode: "detach" })
  })
  ipcMain.handle("curated:connection-titlebar", (event, colors: unknown) => {
    requireLauncher(event)
    if (typeof colors !== "object" || colors === null) throw new Error("Invalid titlebar colors")
    const { background, foreground } = colors as Record<string, unknown>
    if (typeof background !== "string" || typeof foreground !== "string" ||
        !/^#[\da-f]{6}$/i.test(background) || !/^#[\da-f]{6}$/i.test(foreground)) {
      throw new Error("Invalid titlebar colors")
    }
    if (process.platform === "win32") {
      connectionWindow?.setTitleBarOverlay({ color: background, symbolColor: foreground, height: 44 })
      connectionWindow?.setBackgroundColor(background)
    }
  })
  ipcMain.handle("curated:desktop-proxy-status", event => {
    assertSender(event)
    return desktopProxyStatus(runningPreferences, preferencesStore.read())
  })
  const saveProxy = (before: DesktopPreferences, next: DesktopPreferences, other?: BrowserWindow) => {
    if (before.proxyMode === next.proxyMode && before.proxyUrl === next.proxyUrl) return
    preferencesStore.write(next)
    if (other && !other.isDestroyed()) other.webContents.send("curated:desktop-proxy-changed")
  }
  /** 只有已完成连接的业务主窗口能修改本机设置，远程页面另需原生确认。 */
  const desktopSettingsOwner = (event: Electron.IpcMainInvokeEvent) => {
    assertSender(event)
    const owner = mainWindow
    if (!owner || event.sender !== owner.webContents || !currentServerUrl) throw new Error("Invalid Desktop window")
    const host = new URL(currentServerUrl).hostname
    return { owner, remote: !["localhost", "127.0.0.1", "[::1]"].includes(host) }
  }
  // 代理通道只接受代理字段，远程页面更改代理前由本机确认目标。
  ipcMain.handle("curated:save-desktop-proxy", async (event, value: unknown) => {
    const { owner, remote } = desktopSettingsOwner(event)
    const preferences = validatePreferences(value)
    const before = preferencesStore.read()
    if (before.proxyMode === preferences.proxyMode && before.proxyUrl === preferences.proxyUrl) {
      return desktopProxyStatus(runningPreferences, before)
    }
    if (remote) {
      const mode = preferences.proxyMode === "manual" ? preferences.proxyUrl : preferences.proxyMode === "direct" ? "不使用代理" : "跟随系统"
      const answer = await dialog.showMessageBox(owner, {
        type: "question", message: "更改此电脑的 Desktop 代理？", detail: mode,
        buttons: ["取消", "保存"], cancelId: 0, defaultId: 0,
      })
      if (answer.response !== 1) return null
      assertSender(event)
      if (owner !== mainWindow) throw new Error("Desktop window changed")
      const latest = preferencesStore.read()
      if (latest.proxyMode !== before.proxyMode || latest.proxyUrl !== before.proxyUrl) return desktopProxyStatus(runningPreferences, latest)
    }
    saveProxy(before, preferences, connectionWindow)
    return desktopProxyStatus(runningPreferences, preferences)
  })
  const loginSupported = ["win32", "darwin"].includes(process.platform)
  // 登录项始终由主进程指定，Windows 开发环境需附带应用目录。
  const loginOptions = () => ({ path: process.execPath, args: !app.isPackaged && process.platform === "win32" ? [app.getAppPath()] : [] })
  /** 两个窗口均以系统当前的登录项为准。 */
  const readLogin = () => loginSupported && app.getLoginItemSettings(loginOptions()).openAtLogin
  /** 系统可能拒绝注册，写入后回读确认。 */
  const writeLogin = (enabled: boolean) => {
    app.setLoginItemSettings({ ...loginOptions(), openAtLogin: enabled })
    if (readLogin() !== enabled) throw new Error("系统未应用登录启动设置。")
  }
  // 业务页面只能查询本机 Desktop 开关，不开放连接窗口的完整设置接口。
  ipcMain.handle("curated:desktop-launch-at-login", event => {
    assertSender(event)
    return readLogin()
  })
  // 远程页面请求必须在本机确认，取消时返回实际状态。
  ipcMain.handle("curated:set-desktop-launch-at-login", async (event, enabled: unknown) => {
    const { owner, remote } = desktopSettingsOwner(event)
    if (typeof enabled !== "boolean") throw new Error("无效的自启动设置。")
    if (!loginSupported) throw new Error("此平台暂不支持登录启动。")
    if (enabled === readLogin()) return enabled
    if (remote) {
      const answer = await dialog.showMessageBox(owner, {
        type: "question", message: enabled ? "登录此电脑后自动启动 Curated Desktop？" : "关闭此电脑上的 Curated Desktop 开机启动？",
        buttons: ["取消", "确认"], cancelId: 0, defaultId: 0,
      })
      desktopSettingsOwner(event)
      if (answer.response !== 1) return readLogin()
    }
    writeLogin(enabled)
    connectionWindow?.webContents.send("curated:desktop-launch-at-login-changed", enabled)
    return enabled
  })
  /** 合并系统登录项和本机代理，仅供连接窗口使用。 */
  const readSettings = () => {
    const preferences = preferencesStore.read()
    return { ...preferences, loginSupported, launchAtLogin: readLogin(),
      restartRequired: desktopProxyStatus(runningPreferences, preferences).restartRequired }
  }
  ipcMain.handle("curated:settings-read", event => { requireLauncher(event); return readSettings() })
  // 连接窗口同时提交两个设置，代理保存失败时还原本次修改的登录项。
  ipcMain.handle("curated:settings-save", (event, value: unknown) => {
    requireLauncher(event)
    const preferences = validatePreferences(value)
    const launchAtLogin = (value as Record<string, unknown>).launchAtLogin
    if (typeof launchAtLogin !== "boolean") throw new Error("无效的自启动设置。")
    const before = readSettings()
    if (!before.loginSupported && launchAtLogin) throw new Error("此平台暂不支持登录启动。")
    const loginChanged = launchAtLogin !== before.launchAtLogin
    try {
      if (loginChanged) writeLogin(launchAtLogin)
      saveProxy(before, preferences, mainWindow)
    } catch (error) {
      if (loginChanged) writeLogin(before.launchAtLogin)
      throw error
    }
    if (loginChanged) mainWindow?.webContents.send("curated:desktop-launch-at-login-changed", launchAtLogin)
    return readSettings()
  })
  ipcMain.handle("curated:desktop-update", async event => {
    requireLauncher(event)
    const result = await checkDesktopUpdate(desktopInfo, desktopRelease.updateFeed, desktopFetch)
    if (result.status === "update-available") {
      const answer = await dialog.showMessageBox(connectionWindow!, { message: `Curated Desktop ${result.latestVersion}`, detail: "打开官方 Desktop 安装包下载。不会更新 Server。", buttons: ["取消", "下载"], cancelId: 0 })
      if (answer.response === 1 && result.downloadUrl) await shell.openExternal(result.downloadUrl)
      return `Desktop ${result.latestVersion} 可供下载。`
    }
    const labels = { "up-to-date": "Desktop 已是最新版本。", development: "当前为开发版。", bundled: "当前使用旧一体包更新。", "not-configured": "更新源尚未配置。", "no-artifact": "暂无适合此设备的安装包。", unsupported: "此平台暂不支持更新。", error: "暂时无法检查更新，请稍后重试。" }
    return labels[result.status]
  })
  ipcMain.handle("curated:discover", async event => {
    requireLauncher(event)
    discoveryScan?.abort()
    const scan = new AbortController()
    discoveryScan = scan
    try { return await discoverServers(scan.signal, desktopFetch) }
    finally { if (discoveryScan === scan) discoveryScan = undefined }
  })
  ipcMain.handle("curated:connect", async (event, value: unknown) => {
    requireLauncher(event)
    if (!serverStore) throw new Error(connectionError || "无法读取服务器列表。")
    try {
      const url = normalizeServerUrl(value)
      const previous = serverStore.snapshot().servers.find(item => item.url === url)
      await connectServer(previous ?? { id: "", name: "Curated Server", url }, true)
      return { ok: true }
    } catch (error) { return { ok: false, error: error instanceof Error ? error.message : "连接失败。" } }
  })
  ipcMain.handle("curated:cancel-connect", event => { requireLauncher(event); connectionAttempt?.abort() })
  // 两个窗口共用同一次确认与清理，只允许忘记未连接的档案。
  const forgetServer = async (owner: BrowserWindow, saved: SavedServer) => {
    if (connecting || forgettingServer) throw new Error("正在处理服务器连接，请稍候。")
    if (saved.url === currentServerUrl) throw new Error("请先更换服务器，再忘记当前连接。")
    forgettingServer = true
    try {
      const answer = await dialog.showMessageBox(owner, {
        message: `忘记“${saved.name}”？`, detail: saved.url + " · 将移除连接并清除此服务器在 Desktop 中的本地会话。Server 数据不受影响。",
        buttons: ["取消", "忘记"], cancelId: 0, defaultId: 0,
      })
      if (answer.response !== 1 || owner.isDestroyed()) return
      const isolated = session.fromPartition(saved.partition ?? serverSessionPartition(saved.url))
      await isolated.clearStorageData()
      await isolated.clearCache()
      serverStore!.remove(saved.id)
      const other = owner === mainWindow ? connectionWindow : mainWindow
      other?.webContents.send("curated:servers-changed")
    } finally { forgettingServer = false }
  }
  ipcMain.handle("curated:forget-server", async (event, id: unknown) => {
    assertSender(event)
    if (!mainWindow || event.sender !== mainWindow.webContents || typeof id !== "string") throw new Error("无效的连接请求。")
    const saved = serverStore?.snapshot().servers.find(item => item.id === id)
    if (saved) await forgetServer(mainWindow, saved)
  })
  ipcMain.handle("curated:forget", async (event, value: unknown) => {
    requireLauncher(event)
    const url = normalizeServerUrl(value)
    const saved = serverStore?.snapshot().servers.find(item => item.url === url)
    if (saved) await forgetServer(connectionWindow!, saved)
  })
  ipcMain.handle("curated:connections", async (event, action: unknown, value: unknown) => {
    if (event.sender.id !== connectionWindow?.webContents.id || event.senderFrame !== event.sender.mainFrame || event.senderFrame?.url !== connectionPageUrl) throw new Error("Untrusted connection manager")
    try {
      if (action === undefined) {
        const state = serverStore?.snapshot()
        return { connections: state?.servers.map(item => ({ ...item, serverId: item.serverId ?? `legacy:${item.url}` })) ?? [],
          lastUrl: state?.servers.find(item => item.id === state.lastServerId)?.url, activeUrl: currentServerUrl,
          suggestedUrl: localServerSuggestion(), desktopVersion: desktopInfo.version, development: desktopInfo.development, error: connectionError }
      }
      if (action === "check-update") {
        pendingDesktopCheck ??= checkDesktopUpdate(desktopInfo, desktopRelease.updateFeed, desktopFetch).finally(() => { pendingDesktopCheck = undefined })
        return { ok: true, update: await pendingDesktopCheck }
      }
      if (action === "download-update") {
        const update = await checkDesktopUpdate(desktopInfo, desktopRelease.updateFeed, desktopFetch)
        if (update.status !== "update-available" || !update.downloadUrl) throw new Error("当前没有可下载的 Desktop 更新。")
        await shell.openExternal(update.downloadUrl)
        return { ok: true }
      }
      if (action === "list") return { ok: true, state: serverStore?.snapshot() ?? { schema: 1, servers: [] }, currentServerUrl, connecting, error: connectionError }
      if (!serverStore) throw new Error(connectionError || "无法读取服务器列表。")
      if (connecting || forgettingServer) throw new Error("正在处理服务器连接，请稍候。")
      connectionError = ""
      if (action === "save") {
        const input = value as Partial<SavedServer> | null
        const existing = serverStore.snapshot().servers.find(s => s.id === input?.id)
        if (existing && existing.url === currentServerUrl && normalizeServerUrl(input?.url) !== currentServerUrl) throw new Error("请先切换到其他服务器，再修改当前连接的地址。")
        serverStore.save(value)
      } else if (action === "remove") {
        const target = serverStore.snapshot().servers.find(s => s.id === value)
        if (!target) throw new Error("服务器记录不存在。")
        if (target.url === currentServerUrl) throw new Error("请先切换到其他服务器，再删除当前连接。")
        serverStore.remove(target.id)
      } else if (action === "connect") {
        const target = serverStore.snapshot().servers.find(s => s.id === value)
        if (!target) throw new Error("服务器记录不存在。")
        await connectServer(target, true)
      } else throw new Error("未知操作。")
      return { ok: true }
    } catch (error) {
      return { ok: false, error: error instanceof Error ? error.message : "操作失败，请重试。" }
    }
  })
  ipcMain.handle(pickDirectoryChannel, async (event) => {
    assertSender(event)
    if (event.sender.id !== mainWindow?.webContents.id || !currentServerUrl || !["localhost", "127.0.0.1", "[::1]"].includes(new URL(currentServerUrl).hostname)) throw new Error("远程连接不可选择本机目录。")
    const owner = BrowserWindow.getFocusedWindow() ?? mainWindow
    const options: OpenDialogOptions = {
      title: "Select folder",
      properties: ["openDirectory"],
    }
    const result = owner ? await dialog.showOpenDialog(owner, options) : await dialog.showOpenDialog(options)
    return selectedDirectoryFromOpenDialogResult(result)
  })
}

function isAllowedAppUrl(candidate: string, baseUrl: string): boolean {
  try {
    return new URL(candidate).origin === new URL(baseUrl).origin
  } catch {
    return false
  }
}

function openExternalUrl(url: string): void {
  try {
    if (["https:", "http:"].includes(new URL(url).protocol)) void shell.openExternal(url)
  } catch { /* Ignore malformed external destinations. */ }
}

function handleWindowsSessionShutdown(window: BrowserWindow): void {
  window.on("query-session-end", () => {
    isSystemSessionEnding = true
    isQuitting = true
  })
  window.on("session-end", () => {
    isSystemSessionEnding = true
    isQuitting = true
    app.quit()
  })
}

/** 打开服务器管理窗口，已有窗口最小化时先恢复，再显示并聚焦。 */
function showConnections(): void {
  if (connectionWindow && !connectionWindow.isDestroyed()) {
    if (connectionError) connectionWindow.webContents.send("curated:connection-error", connectionError)
    if (connectionWindow.isMinimized()) connectionWindow.restore()
    connectionWindow.show(); connectionWindow.focus()
    return
  }
  connectionWindow = new BrowserWindow({
    width: 520, height: 740, minWidth: 520, minHeight: 540,
    ...(process.platform === "darwin" ? { titleBarStyle: "hidden" as const, trafficLightPosition: { x: 20, y: 16 } } : {}),
    ...(process.platform === "win32" ? {
      titleBarStyle: "hidden" as const,
      titleBarOverlay: { color: "#00000000", height: 44 },
    } : {}),
    title: "Curated · 服务器", autoHideMenuBar: true,
    ...(appIconPath ? { icon: appIconPath } : {}),
    webPreferences: { contextIsolation: true, nodeIntegration: false, sandbox: true, preload: path.join(__dirname, "launcher-preload.cjs") },
  })
  handleWindowsSessionShutdown(connectionWindow)
  connectionWindow.webContents.setWindowOpenHandler(() => ({ action: "deny" }))
  connectionWindow.webContents.on("will-navigate", event => event.preventDefault())
  connectionWindow.on("closed", () => {
    connectionWindow = undefined
    if (!mainWindow && !connecting && !appTray) app.quit()
  })
  void connectionWindow.loadFile(path.join(__dirname, "launcher", "index.html"))
}

function installApplicationMenu(): void {
  if (!shouldUseApplicationMenu(process.platform)) return
  app.setAboutPanelOptions({
    applicationName: app.name,
    applicationVersion: desktopInfo.version,
    version: desktopInfo.buildStamp,
  })
  Menu.setApplicationMenu(Menu.buildFromTemplate([
    {
      label: app.name,
      submenu: [
        { label: `关于 ${app.name}`, click: () => app.showAboutPanel() },
        { type: "separator" },
        { label: "服务器…", click: () => showConnections() },
        { type: "separator" },
        { role: "quit" },
      ],
    },
    { role: "editMenu" }, { role: "viewMenu" }, { role: "windowMenu" },
  ]))
}

/** 先验证目标和候选页面，再提交连接；本机测试可加载独立预编译前端。 */
async function connectServer(target: SavedServer, confirm: boolean, owner = connectionWindow ?? mainWindow): Promise<void> {
  if (connecting || forgettingServer) throw new Error("正在处理服务器连接，请稍候。")
  connecting = true
  connectionError = ""
  const controller = new AbortController()
  connectionAttempt = controller
  let candidate: BrowserWindow | undefined
  let abortCandidate: (() => void) | undefined
  try {
    if (confirm && mainWindow) {
      const result = await dialog.showMessageBox(owner ?? mainWindow, {
        type: "question", title: "切换服务器", message: `连接到“${target.name}”？`,
        detail: "当前页面将关闭，播放、上传及未保存的编辑会中断。服务器已接收的后台任务继续运行。",
        buttons: ["取消", "切换服务器"], defaultId: 0, cancelId: 0,
      })
      if (result.response !== 1) {
        if (owner === mainWindow) return
        throw new Error("已取消连接。")
      }
    }
    const info = await probeIdentity(target.url, controller.signal, desktopFetch)
    if (hasServerIdentityChanged(target.serverId, info.serverId, target.url)) {
      const answer = await dialog.showMessageBox(owner ?? mainWindow!, { type: "warning", message: "此地址的服务器身份已改变", detail: "继续将建立独立会话，需要重新解锁服务器。", buttons: ["取消", "连接新服务器"], defaultId: 0, cancelId: 0 })
      if (answer.response !== 1) {
        if (confirm && owner === mainWindow) return
        throw new Error("已取消连接。")
      }
    }
    controller.signal.throwIfAborted()
    // Preserve 0.1.0 origin partitions on first identity binding. An actual
    // identity change uses a fresh partition so old tokens cannot cross servers.
    const selectedPartition = hasServerIdentityChanged(target.serverId, info.serverId, target.url)
      ? connectionPartition({ url: target.url, serverId: info.serverId, name: target.name })
      : target.partition ?? serverSessionPartition(target.url)
    const partitionSession = session.fromPartition(selectedPartition)
    const proxyPromise = partitionSession.setProxy(proxyConfiguration(runningPreferences))
    // 日常测试复用一次构建的页面；开发热更新与远端服务器仍走原有选择逻辑。
    if (shouldUsePrebuiltFrontend({ backendBaseUrl: target.url, isPackaged: app.isPackaged }) && !prebuiltFrontend) {
      prebuiltFrontend = await startPrebuiltFrontend({
        directory: path.resolve(app.getAppPath(), process.env.CURATED_ELECTRON_FRONTEND_DIR!),
        backendBaseUrl: target.url,
        baseUrl: process.env.CURATED_ELECTRON_FRONTEND_URL || "http://127.0.0.1:5183",
      })
    }
    const renderer = shouldUsePrebuiltFrontend({ backendBaseUrl: target.url, isPackaged: app.isPackaged }) && prebuiltFrontend
      ? prebuiltFrontend.baseUrl
      : target.url === managedBackend?.baseUrl && managedFrontend
      ? managedFrontend.baseUrl
      : await resolveRendererBaseUrl({ backendBaseUrl: target.url, isPackaged: app.isPackaged, env: process.env, fetchImpl: desktopFetch })
    await proxyPromise
    controller.signal.throwIfAborted()
    candidate = createMainWindow(renderer, appIconPath, target.url, selectedPartition)
    const pending = candidate
    abortCandidate = () => { if (!pending.isDestroyed()) pending.destroy() }
    controller.signal.addEventListener("abort", abortCandidate, { once: true })
    loadingConnection = { window: candidate, renderer, server: target.url }
    let pageStatus = 200
    candidate.webContents.on("did-navigate", (_event, _url, httpResponseCode) => { pageStatus = httpResponseCode })
    let timeout: ReturnType<typeof setTimeout> | undefined
    try {
      await Promise.race([
        candidate.loadURL(withCuratedDesktopVersion(renderer, app.getVersion())).catch(() => { throw new Error("无法加载服务器页面，请检查服务是否运行并重试。") }),
        new Promise<never>((_resolve, reject) => { timeout = setTimeout(() => reject(new Error("页面加载超时，请重试。")), 15000) }),
      ])
    } finally { clearTimeout(timeout) }
    if (pageStatus >= 400) throw new Error(`服务器页面返回 ${pageStatus}，请检查 Server 的 Web 界面是否已部署。`)
    if (!isAllowedAppUrl(candidate.webContents.getURL(), renderer)) throw new Error("服务器页面跳转到了其他地址。")
    controller.signal.throwIfAborted()
    // 候选已通过验证；清理旧播放期间不再接受旧主窗口的新起播请求。
    playbackTransitioning = true
    await nativePlayback?.stop()
    controller.signal.throwIfAborted()
    if (!target.id) target = serverStore!.save({ name: info.name.slice(0, 80) || "Curated Server", url: target.url })
    serverStore!.bindIdentity(target.id, info.serverId, selectedPartition)
    serverStore!.remember(target.id)
    const previous = mainWindow
    connectionGeneration++
    mainWindow = candidate
    currentServerUrl = target.url
    rendererBaseUrl = renderer
    previous?.destroy()
    mainWindow.show()
    mainWindow.focus()
    connectionWindow?.close()
    refreshTrayMenu()
  } catch (error) {
    candidate?.destroy()
    throw error
  } finally { playbackTransitioning = false; if (abortCandidate) controller.signal.removeEventListener("abort", abortCandidate); loadingConnection = undefined; connecting = false; if (connectionAttempt === controller) connectionAttempt = undefined }
}
