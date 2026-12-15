import { BrowserWindow, ipcMain, clipboard, dialog } from "electron"
import { writeFile } from "node:fs/promises"
import path from "node:path"
import { pathToFileURL } from "node:url"
import { NativePlaybackCoordinator, type PlaybackContext, type PlaybackSurface } from "./playback-coordinator.js"
import { NativeMpvPlayer } from "./native-mpv-player.js"
import { NativePlayerWindow, type NativeWindowState } from "./native-player-window.js"
import { PlaybackPreferencesStore, validatePlaybackPreferences } from "./playback-preferences.js"
import type { DesktopPlaybackCapabilities, DesktopPlaybackCommand, DesktopPlaybackSnapshot } from "./playback-contract.js"
import { isTrustedDesktopSender } from "./desktop-updates.js"
import { playbackResources } from "./playback-resources.js"
import { macNativeLauncher } from "./native-player-macos.js"
import { prepareMacSubtitleFonts } from "./mac-subtitle-fonts.js"

export interface DesktopPlaybackOptions {
  directory: string
  appPath: string
  userData: string
  packaged: boolean
  current(): { window: BrowserWindow; renderer: string; origin: string; generation: string } | undefined
  focusMain(): void
}
/** 生产 bridge 只信任已提交的主窗口或本地控制页，候选连接不能启动播放。 */
export function installDesktopPlayback(options: DesktopPlaybackOptions) {
  const store = new PlaybackPreferencesStore(options.userData, options.packaged && process.platform === "darwin")
  let preferences = store.read()
  const resources = playbackResources(options)
  const page = pathToFileURL(resources.page).href
  const { helper, executable } = resources
  let overlay: BrowserWindow | undefined
  const capabilities = (): DesktopPlaybackCapabilities => ({
    protocol: 1, available: resources.available, reason: resources.reason,
    preferences: { ...preferences },
  })
  const coordinator = new NativePlaybackCoordinator(executable, createSurface, () => preferences, value => {
    store.write(value); preferences = value
  })
  async function createSurface(): Promise<PlaybackSurface> {
    if (process.platform === "darwin") return createMacSurface()
    const host = new NativePlayerWindow()
    let window: BrowserWindow | undefined
    let ready = false
    let disposing = false
    const sync = (state: NativeWindowState) => {
      coordinator.windowStateChanged()
      if (!ready || !window || window.isDestroyed()) return
      if (!state.visible) window.hide()
      else if (state.width > 0 && state.height > 0 && !window.isVisible()) window.showInactive()
    }
    try {
      const bounds = await host.start(helper)
      host.on("bounds", sync)
      host.on("close-request", () => { void coordinator.stop().then(options.focusMain) })
      host.on("fault", () => { if (!disposing) void coordinator.stop("NATIVE_HOST_FAILED") })
      window = new BrowserWindow({ width: 1000, height: 800, title: "Curated",
        show: false, frame: false, transparent: true, backgroundColor: "#00000000", thickFrame: false,
        skipTaskbar: true, autoHideMenuBar: true, resizable: false, movable: false, maximizable: false,
        minimizable: false, fullscreenable: false, webPreferences: {
          preload: path.join(options.directory, "playback-preload.cjs"), sandbox: true,
          contextIsolation: true, nodeIntegration: false, backgroundThrottling: false,
        } })
      overlay = window
      const handle = window.getNativeWindowHandle()
      await host.command("attach", { handle: (handle.length === 8 ? handle.readBigUInt64LE() : BigInt(handle.readUInt32LE())).toString() })
      window.webContents.setWindowOpenHandler(() => ({ action: "deny" }))
      window.webContents.on("will-navigate", event => event.preventDefault())
      window.on("page-title-updated", event => event.preventDefault())
      window.webContents.on("will-attach-webview", event => event.preventDefault())
      window.webContents.on("render-process-gone", () => { if (!disposing) void coordinator.stop("PLAYER_UI_FAILED") })
      window.webContents.session.setPermissionCheckHandler(() => false)
      window.webContents.session.setPermissionRequestHandler((_contents, _permission, callback) => callback(false))
      window.once("ready-to-show", () => { ready = true; sync(host.state ?? bounds) })
      window.on("close", event => { if (!disposing) { event.preventDefault(); void coordinator.stop().then(options.focusMain) } })
      window.on("will-move", event => event.preventDefault())
      window.on("will-resize", event => event.preventDefault())
      await window.loadURL(page)
      return {
        createPlayer: () => new NativeMpvPlayer(host.state!.handle),
        setTitle: async title => { await host.setTitle(title); if (!window!.isDestroyed()) window!.setTitle(title) },
        focus: async () => { await host.command("focus"); if (!window!.isDestroyed()) { window!.show(); window!.focus() } },
        action: action => host.command(action),
        fullscreen: () => host.state?.fullscreen === true,
        maximized: () => host.state?.maximized === true,
        dispose: async () => {
          disposing = true
          if (overlay === window) overlay = undefined
          window?.destroy()
          await host.dispose()
        },
      }
    } catch (error) {
      disposing = true
      if (overlay === window) overlay = undefined
      window?.destroy()
      await host.dispose()
      throw error
    }
  }
  async function createMacSurface(): Promise<PlaybackSurface> {
    let disposing = false
    // libmpv 进程内加载，须在首个引擎实例前准备系统字体 fontconfig。
    await prepareMacSubtitleFonts(path.join(options.userData, "fontconfig"))
    const window = new BrowserWindow({ width: 1000, height: 720, minWidth: 720, minHeight: 480,
      title: "Curated", show: false, transparent: true, backgroundColor: "#00000000",
      titleBarStyle: "hidden", trafficLightPosition: { x: 14, y: 12 },
      // Cocoa 红黄绿覆盖透明内容区，HTML 顶部仅提供拖动留白。
      webPreferences: { preload: path.join(options.directory, "playback-preload.cjs"), sandbox: true,
        contextIsolation: true, nodeIntegration: false, backgroundThrottling: false } })
    overlay = window
    window.setWindowButtonVisibility(true)
    try {
      const launch = macNativeLauncher(helper, window.getNativeWindowHandle())
      window.webContents.setWindowOpenHandler(() => ({ action: "deny" }))
      window.webContents.on("will-navigate", event => event.preventDefault())
      window.on("page-title-updated", event => event.preventDefault())
      window.webContents.on("will-attach-webview", event => event.preventDefault())
      window.webContents.on("render-process-gone", () => { if (!disposing) void coordinator.stop("PLAYER_UI_FAILED") })
      window.webContents.session.setPermissionCheckHandler(() => false)
      window.webContents.session.setPermissionRequestHandler((_contents, _permission, callback) => callback(false))
      window.on("close", event => { if (!disposing) { event.preventDefault(); void coordinator.stop().then(options.focusMain) } })
      const changed = () => coordinator.windowStateChanged()
      window.on("enter-full-screen", changed)
      window.on("leave-full-screen", changed)
      window.on("maximize", changed)
      window.on("unmaximize", changed)
      await window.loadURL(page)
      return {
        createPlayer: () => new NativeMpvPlayer(undefined, launch),
        setTitle: async title => { if (!window.isDestroyed()) window.setTitle(title) },
        focus: async () => { if (!window.isDestroyed()) { if (window.isMinimized()) window.restore(); window.show(); window.focus() } },
        action: async action => {
          if (window.isDestroyed()) return
          if (action === "minimize") window.minimize()
          else window.setFullScreen(!window.isFullScreen())
        },
        fullscreen: () => !window.isDestroyed() && window.isFullScreen(),
        maximized: () => !window.isDestroyed() && window.isMaximized(),
        dispose: async () => { disposing = true; if (overlay === window) overlay = undefined; window.destroy() },
      }
    } catch (error) {
      disposing = true
      if (overlay === window) overlay = undefined
      window.destroy()
      throw error
    }
  }
  const assertMain = (event: Electron.IpcMainInvokeEvent) => {
    const current = options.current()
    if (!current || !isTrustedDesktopSender(event.sender.id, current.window.webContents.id, event.senderFrame?.url,
      event.senderFrame === event.sender.mainFrame, current.renderer)) throw new Error("UNTRUSTED_PLAYBACK_SENDER")
    return current
  }
  const assertController = (event: Electron.IpcMainInvokeEvent) => {
    if (overlay && event.sender === overlay.webContents && event.senderFrame === event.sender.mainFrame && event.senderFrame.url === page) return
    assertMain(event)
  }
  ipcMain.handle("curated:playback-capabilities", event => { assertMain(event); return capabilities() })
  ipcMain.handle("curated:playback-preferences", (event, input: unknown) => {
    assertMain(event)
    if (!input || typeof input !== "object") throw new Error("INVALID_PLAYBACK_PREFERENCES")
    // 偏好开关不能用设置页较早的快照覆盖播放中保存的音量/倍速。
    const value = validatePlaybackPreferences({ ...preferences, preferNative: (input as { preferNative?: unknown }).preferNative })
    store.write(value); preferences = value
    return capabilities()
  })
  ipcMain.handle("curated:playback-open", (event, input: unknown) => {
    const current = assertMain(event)
    if (!capabilities().available) throw new Error("NATIVE_PLAYER_UNAVAILABLE")
    const scoped = current.window.webContents.session
    const context: PlaybackContext = { origin: current.origin, generation: current.generation, fetch: async (url, init) => {
      if (new URL(url).origin !== new URL(current.origin).origin) throw new Error("INVALID_MEDIA_ORIGIN")
      return scoped.fetch(url, { ...init, credentials: "include", redirect: "error" })
    } }
    return coordinator.open(context, input)
  })
  ipcMain.handle("curated:playback-snapshot", event => { assertController(event); return coordinator.snapshot() })
  ipcMain.handle("curated:playback-frame-markers", (event, sessionId: string) => {
    assertController(event)
    return coordinator.frameMarkers(sessionId)
  })
  ipcMain.handle("curated:playback-copy-diagnostics", (event, sessionId: string) => {
    assertController(event)
    clipboard.writeText(coordinator.diagnosticsReport(sessionId))
  })
  let savingDiagnostics = false
  ipcMain.handle("curated:playback-save-diagnostics", async (event, sessionId: string) => {
    assertController(event)
    if (savingDiagnostics) throw new Error("DIAGNOSTICS_BUSY")
    const report = coordinator.diagnosticsReport(sessionId)
    const owner = overlay
    if (!owner || owner.isDestroyed()) throw new Error("NO_ACTIVE_PLAYER")
    savingDiagnostics = true
    try {
      const result = await dialog.showSaveDialog(owner, { defaultPath: `curated-playback-${new Date().toISOString().replace(/[:.]/g, "-")}.json`,
        filters: [{ name: "JSON", extensions: ["json"] }] })
      if (result.canceled || !result.filePath) return "cancelled"
      // 对话框期间切片/关闭时拒绝写入过期报告。
      coordinator.diagnosticsReport(sessionId)
      await writeFile(result.filePath, report, "utf8")
      return "saved"
    } finally { savingDiagnostics = false }
  })
  ipcMain.handle("curated:playback-capture", (event, sessionId: string, retryId?: string) => {
    assertController(event)
    if (retryId !== undefined && (typeof retryId !== "string" || retryId.length > 100)) throw new Error("INVALID_CAPTURE")
    return coordinator.capture(sessionId, retryId)
  })
  ipcMain.handle("curated:playback-prepare-capture", (event, sessionId: string) => {
    assertController(event)
    return coordinator.capture(sessionId, undefined, "prepare")
  })
  function assertCaptureId(value: unknown): asserts value is string {
    if (typeof value !== "string" || !value || value.length > 100) throw new Error("INVALID_CAPTURE")
  }
  ipcMain.handle("curated:playback-commit-capture", (event, sessionId: string, captureId: string, gif: boolean) => {
    assertController(event); assertCaptureId(captureId)
    if (typeof gif !== "boolean") throw new Error("INVALID_CAPTURE")
    return coordinator.capture(sessionId, captureId, gif ? "gif" : "save")
  })
  ipcMain.handle("curated:playback-discard-capture", (event, sessionId: string, captureId: string) => {
    assertController(event); assertCaptureId(captureId)
    return coordinator.discardCapture(sessionId, captureId)
  })
  ipcMain.handle("curated:playback-cancel-clip", (event, sessionId: string) => {
    assertController(event); return coordinator.cancelClip(sessionId)
  })
  ipcMain.handle("curated:playback-retry-clip", (event, sessionId: string) => {
    assertController(event); return coordinator.retryClip(sessionId)
  })
  ipcMain.handle("curated:playback-capture-preferences", async event => {
    assertController(event)
    const main = options.current()?.window
    if (!main || main.isDestroyed()) return { keyCode: "KeyC", feedbackSoundEnabled: true }
    // 固定脚本仅读取主页面已有的本机偏好，不接收 renderer 脚本或存储键。
    const value = await main.webContents.executeJavaScript("({keyCode:localStorage.getItem('jav-curated-capture-key-code'),feedbackSoundEnabled:localStorage.getItem('jav-curated-capture-feedback-sound-v1')!=='off'})")
    return { keyCode: typeof value?.keyCode === "string" ? value.keyCode.slice(0, 20) : "KeyC", feedbackSoundEnabled: value?.feedbackSoundEnabled !== false }
  })
  ipcMain.handle("curated:playback-command", async (event, sessionId: string, input: DesktopPlaybackCommand) => {
    assertController(event)
    await coordinator.command(sessionId, input)
    if (input.action === "close" || input.action === "stop") options.focusMain()
  })
  coordinator.on("snapshot", (snapshot: DesktopPlaybackSnapshot) => {
    const main = options.current()?.window
    for (const window of [main, overlay]) if (window && !window.isDestroyed()) window.webContents.send("curated:playback-state", snapshot)
  })
  coordinator.on("web-fallback", input => {
    const main = options.current()?.window
    if (main && !main.isDestroyed()) main.webContents.send("curated:playback-web", input)
    options.focusMain()
  })
  return { stop: (error?: string) => coordinator.stop(error), snapshot: () => coordinator.snapshot() }
}
