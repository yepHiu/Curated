import { readFileSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import vm from "node:vm"

import { describe, expect, it } from "vitest"

import { pickDirectoryChannel } from "./desktop-shell"
import type { DesktopPlaybackBridge } from "./playback-contract"

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)

describe("Electron preload bridge", () => {
  it.each(["darwin", "win32", "linux"])("exposes the directory picker and a read-only chrome capability on %s", async (platform) => {
    const exposed: Record<string, unknown> = {}
    const invokedChannels: string[] = []
    const invokedArgs: unknown[][] = []
    const listeners = new Map<string, (...args: unknown[]) => void>()
    const code = readFileSync(path.join(__dirname, "preload.cjs"), "utf8")

    vm.runInNewContext(code, {
      process: { platform },
      require: (moduleName: string) => {
        if (moduleName !== "electron") {
          throw new Error(`Unexpected preload require: ${moduleName}`)
        }
        return {
          contextBridge: {
            exposeInMainWorld: (name: string, api: unknown) => {
              exposed[name] = api
            },
          },
          ipcRenderer: {
            on: (channel: string, listener: (...args: unknown[]) => void) => { listeners.set(channel, listener) },
            removeListener: (channel: string, listener: (...args: unknown[]) => void) => { if (listeners.get(channel) === listener) listeners.delete(channel) },
            invoke: async (channel: string, ...args: unknown[]) => {
              invokedArgs.push(args)
              invokedChannels.push(channel)
              return { path: "D:/Media" }
            },
          },
        }
      },
    })

    expect(Object.keys(exposed)).toEqual(["javLibrary"])

    const api = exposed.javLibrary as { forgetServer: (id: string) => Promise<void>; onServersChanged: (callback: () => void) => () => void; onDesktopProxyChanged: (callback: () => void) => () => void; onDesktopUpdateProgress: (callback: (state: unknown) => void) => () => void; getDesktopProxyStatus: () => Promise<unknown>; saveDesktopProxy: (input: unknown) => Promise<unknown>; playback: DesktopPlaybackBridge; addServer: (input: { name: string; url: string }) => Promise<unknown>; windowChrome: string; getServerConnections: () => Promise<unknown>; openServerConnections: (serverId?: string) => Promise<unknown>; pickDirectory: () => Promise<unknown>; getDesktopInfo: () => Promise<unknown>; checkDesktopUpdate: () => Promise<unknown>; downloadDesktopUpdate: () => Promise<unknown>; installDesktopUpdate: () => Promise<unknown> }
    const supported = platform !== "linux"
    expect(Object.keys(api).sort()).toEqual(["addServer", "checkDesktopUpdate", ...(supported ? ["desktopLaunchAtLogin"] : []), "downloadDesktopUpdate", "forgetServer", "getDesktopInfo", "getDesktopProxyStatus", "getServerConnections", "installDesktopUpdate", "onDesktopProxyChanged", "onDesktopUpdateProgress", "onServersChanged", "openServerConnections", "pickDirectory", "playback", "saveDesktopProxy", "windowChrome"])
    expect(api.windowChrome).toBe(platform === "darwin" ? "macos" : "native")
    await expect(api.pickDirectory()).resolves.toEqual({ path: "D:/Media" })
    await api.getDesktopInfo()
    await api.checkDesktopUpdate()
    await api.downloadDesktopUpdate()
    await api.installDesktopUpdate()
    await api.addServer({ name: "NAS", url: "http://nas.local:8081" })
    await api.getServerConnections()
    await api.openServerConnections("saved-server-id")
    expect(invokedArgs.at(-1)).toEqual(["saved-server-id"])
    expect(invokedChannels).toEqual([pickDirectoryChannel, "curated:desktop-info", "curated:desktop-check-update", "curated:desktop-download-update", "curated:desktop-install-update", "curated:add-server", "curated:server-connections", "curated:open-servers"])
    const updateStates: unknown[] = []
    const stopUpdate = api.onDesktopUpdateProgress((state) => updateStates.push(state))
    listeners.get("curated:desktop-update-progress")?.({ sensitiveIpcEvent: true }, { phase: "downloading", percent: 42 })
    expect(updateStates).toEqual([{ phase: "downloading", percent: 42 }])
    stopUpdate()
    await api.forgetServer("saved-id")
    expect(invokedChannels.at(-1)).toBe("curated:forget-server")
    expect(invokedArgs.at(-1)).toEqual(["saved-id"])
    await api.getDesktopProxyStatus()
    const draft = { proxyMode: "direct", proxyUrl: "" }
    await api.saveDesktopProxy(draft)
    expect(invokedChannels.slice(-2)).toEqual(["curated:desktop-proxy-status", "curated:save-desktop-proxy"])
    expect(invokedArgs.slice(-2)).toEqual([[], [draft]])
    const notifications: unknown[][] = []
    const stop = api.onDesktopProxyChanged((...args) => notifications.push(args))
    listeners.get("curated:desktop-proxy-changed")?.({ sensitiveIpcEvent: true })
    expect(notifications).toEqual([[]])
    stop()
    expect(listeners.size).toBe(0)
    if (supported) {
      const { desktopLaunchAtLogin: login } = exposed.javLibrary as {
        desktopLaunchAtLogin: { get(): Promise<boolean>; set(enabled: boolean): Promise<boolean>; onChanged(callback: (enabled: boolean) => void): () => void }
      }
      await login.get()
      await login.set(true)
      expect(invokedChannels.slice(-2)).toEqual(["curated:desktop-launch-at-login", "curated:set-desktop-launch-at-login"])
      expect(invokedArgs.slice(-2)).toEqual([[], [true]])
      // 登录项通知只包含布尔状态，不泄漏 IPC 事件。
      const stopLogin = login.onChanged((...args) => notifications.push(args))
      listeners.get("curated:desktop-launch-at-login-changed")?.({ sensitiveIpcEvent: true }, false)
      expect(notifications.at(-1)).toEqual([false])
      stopLogin()
      expect(listeners.size).toBe(0)
    }
    const received: unknown[] = []
    const unsubscribe = api.playback.subscribe(value => { received.push(value) })
    listeners.get("curated:playback-state")?.({ sensitiveIpcEvent: true }, { sessionId: "current" })
    expect(received).toEqual([{ sessionId: "current" }])
    unsubscribe()
    expect(listeners.size).toBe(0)
    await api.playback.command("current", { action: "pause" })
    expect(invokedArgs.at(-1)).toEqual(["current", { action: "pause" }])
  })
})
