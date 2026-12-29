/// <reference types="vite/client" />

/** Electron / 桌面壳注入：返回本机绝对路径 */
interface Window {
  curatedPlayer?: import("../electron/playback-contract").DesktopPlayerBridge
  nativePlayerLab?: import("../electron/native-player-contract").NativeLabBridge
  javLibrary?: {
    desktopLaunchAtLogin?: {
      get(): Promise<boolean>
      set(enabled: boolean): Promise<boolean>
      onChanged(callback: (enabled: boolean) => void): () => void
    }
    playback?: import("../electron/playback-contract").DesktopPlaybackBridge
    openServerConnections?: (serverId?: string) => Promise<void>
    forgetServer?: (id: string) => Promise<void>
    onServersChanged?: (callback: () => void) => () => void
    addServer?: (input: { name: string; url: string }) => Promise<void>
    getServerConnections?: () => Promise<import("../electron/desktop-contract").DesktopServerConnections>
    getDesktopProxyStatus?: () => Promise<import("../electron/desktop-contract").DesktopProxyStatus>
    onDesktopProxyChanged?: (callback: () => void) => () => void
    saveDesktopProxy?: (input: import("../electron/desktop-contract").DesktopProxyPreferences) => Promise<import("../electron/desktop-contract").DesktopProxyStatus | null>
    readonly windowChrome?: "macos" | "native"
    getDesktopInfo?: () => Promise<import("../electron/desktop-contract").DesktopInfo>
    checkDesktopUpdate?: () => Promise<import("../electron/desktop-contract").DesktopUpdateResult>
    downloadDesktopUpdate?: () => Promise<import("../electron/desktop-contract").DesktopUpdateInstallState>
    installDesktopUpdate?: () => Promise<import("../electron/desktop-contract").DesktopUpdateInstallState>
    onDesktopUpdateProgress?: (callback: (state: import("../electron/desktop-contract").DesktopUpdateInstallState) => void) => () => void
    pickDirectory?: () => Promise<{ path: string } | null | undefined>
  }
  /** File System Access API（Chromium）；类型定义可能未随 lib 一并更新 */
  showDirectoryPicker?: (options?: { mode?: "read" | "readwrite" }) => Promise<FileSystemDirectoryHandle>
}

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_USE_WEB_API?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
