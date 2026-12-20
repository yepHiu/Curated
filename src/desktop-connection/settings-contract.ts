import type { DesktopProxyPreferences } from "../../electron/desktop-contract"

/** 本地设置 IPC 的可编辑字段；与 Server Settings 合约分离。 */
export interface DesktopSettingsInput extends DesktopProxyPreferences {
  launchAtLogin: boolean
}
export interface DesktopSettingsState extends DesktopSettingsInput {
  loginSupported: boolean
  restartRequired: boolean
}
export interface DesktopSettingsAPI {
  onDesktopLaunchAtLoginChanged?(callback: (enabled: boolean) => void): () => void
  onDesktopProxyChanged?(callback: () => void): () => void
  readSettings(): Promise<DesktopSettingsState>
  saveSettings(value: DesktopSettingsInput): Promise<DesktopSettingsState>
}
