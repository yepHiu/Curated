const { contextBridge, ipcRenderer } = require("electron")

contextBridge.exposeInMainWorld("javLibrary", {
  ...(["win32", "darwin"].includes(process.platform) && {
    desktopLaunchAtLogin: {
      // 读取系统当前的 Desktop 登录项。
      get: () => ipcRenderer.invoke("curated:desktop-launch-at-login"),
      // 仅传开关值，启动路径由主进程决定。
      set: enabled => ipcRenderer.invoke("curated:set-desktop-launch-at-login", enabled),
      // 同步连接窗口已保存的开关状态。
      onChanged: callback => {
        // 不向页面传递原始 IPC 事件。
        const listener = (_event, enabled) => callback(enabled)
        ipcRenderer.on("curated:desktop-launch-at-login-changed", listener)
        // 离开设置页时移除本次监听。
        return () => ipcRenderer.removeListener("curated:desktop-launch-at-login-changed", listener)
      },
    },
  }),
  playback: {
    capabilities: () => ipcRenderer.invoke("curated:playback-capabilities"),
    setPreferences: input => ipcRenderer.invoke("curated:playback-preferences", input),
    open: input => ipcRenderer.invoke("curated:playback-open", input),
    snapshot: () => ipcRenderer.invoke("curated:playback-snapshot"),
    command: (sessionId, input) => ipcRenderer.invoke("curated:playback-command", sessionId, input),
    subscribe: callback => {
      const listener = (_event, snapshot) => callback(snapshot)
      ipcRenderer.on("curated:playback-state", listener)
      return () => ipcRenderer.removeListener("curated:playback-state", listener)
    },
    onWebFallback: callback => {
      const listener = (_event, input) => callback(input)
      ipcRenderer.on("curated:playback-web", listener)
      return () => ipcRenderer.removeListener("curated:playback-web", listener)
    },
  },
  openServerConnections: (serverId) => ipcRenderer.invoke("curated:open-servers", serverId),
  forgetServer: id => ipcRenderer.invoke("curated:forget-server", id),
  addServer: (input) => ipcRenderer.invoke("curated:add-server", input),
  getServerConnections: () => ipcRenderer.invoke("curated:server-connections"),
  getDesktopProxyStatus: () => ipcRenderer.invoke("curated:desktop-proxy-status"),
  onServersChanged: callback => {
    const listener = () => callback()
    ipcRenderer.on("curated:servers-changed", listener)
    return () => ipcRenderer.removeListener("curated:servers-changed", listener)
  },
  onDesktopProxyChanged: callback => {
    const listener = () => callback()
    ipcRenderer.on("curated:desktop-proxy-changed", listener)
    return () => ipcRenderer.removeListener("curated:desktop-proxy-changed", listener)
  },
  saveDesktopProxy: input => ipcRenderer.invoke("curated:save-desktop-proxy", input),
  windowChrome: process.platform === "darwin" ? "macos" : "native",
  getDesktopInfo: () => ipcRenderer.invoke("curated:desktop-info"),
  checkDesktopUpdate: () => ipcRenderer.invoke("curated:desktop-check-update"),
  downloadDesktopUpdate: () => ipcRenderer.invoke("curated:desktop-download-update"),
  installDesktopUpdate: () => ipcRenderer.invoke("curated:desktop-install-update"),
  onDesktopUpdateProgress: callback => {
    const listener = (_event, state) => callback(state)
    ipcRenderer.on("curated:desktop-update-progress", listener)
    return () => ipcRenderer.removeListener("curated:desktop-update-progress", listener)
  },
  pickDirectory: () => ipcRenderer.invoke("curated:pick-directory"),
})
