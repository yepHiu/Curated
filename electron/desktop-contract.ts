/** Desktop proxy preferences exclude login and Server settings. */
export type DesktopProxyMode = "system" | "direct" | "manual"
export interface DesktopProxyPreferences {
  proxyMode: DesktopProxyMode
  proxyUrl: string
}
export interface DesktopProxyStatus extends DesktopProxyPreferences {
  active: DesktopProxyMode
  restartRequired: boolean
}

export interface DesktopInfo {
  /** Actual backend origin selected by main; absent on older Desktop versions. */
  serverOrigin?: string
  version: string
  buildStamp: string
  development: boolean
  distribution: "legacy" | "desktop"
  platform: string
  arch: string
}

export type DesktopUpdateStatus = "development" | "bundled" | "not-configured" | "unsupported" | "no-artifact" | "up-to-date" | "update-available" | "error"

export interface DesktopUpdateResult {
  status: DesktopUpdateStatus
  latestVersion?: string
  downloadUrl?: string
  sha256?: string
}

export type DesktopUpdateInstallPhase = "idle" | "downloading" | "verifying" | "ready" | "launching" | "error"

export interface DesktopUpdateInstallState {
  phase: DesktopUpdateInstallPhase
  version?: string
  receivedBytes?: number
  totalBytes?: number
  percent?: number
  error?: string
}

/** Read-only connection summary exposed to the selected Server UI. */
export interface DesktopServerConnections {
  servers: { id: string; name: string; url: string }[]
  currentServerUrl?: string
  connecting: boolean
}
