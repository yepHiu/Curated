const { contextBridge, ipcRenderer } = require("electron")
contextBridge.exposeInMainWorld("curatedConnection", {
  platform: process.platform,
  updateTitleBar: (colors) => ipcRenderer.invoke("curated:connection-titlebar", colors),
  readDebugInfo: () => ipcRenderer.invoke("curated:connection-debug-info"),
  probeDebugServer: (url) => ipcRenderer.invoke("curated:connection-debug-probe", url),
  openDebugDevTools: () => ipcRenderer.invoke("curated:connection-debug-devtools"),
  // 设置通道仅暴露给随包本地连接页。
  readSettings: () => ipcRenderer.invoke("curated:settings-read"),
  // 主窗口更改登录启动时只更新该字段，保留代理草稿。
  onDesktopLaunchAtLoginChanged: callback => {
    // 仅转发已确认的登录项状态。
    const listener = (_event, enabled) => callback(enabled)
    ipcRenderer.on("curated:desktop-launch-at-login-changed", listener)
    // 关闭对话框后释放监听。
    return () => ipcRenderer.removeListener("curated:desktop-launch-at-login-changed", listener)
  },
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
  // 主进程重新校验所有输入，不信任 renderer 的表单约束。
  saveSettings: (value) => ipcRenderer.invoke("curated:settings-save", value),
  checkUpdate: () => ipcRenderer.invoke("curated:desktop-update"),
  discover: () => ipcRenderer.invoke("curated:discover"),
  onError: (callback) => {
    const listener = (_event, message) => callback(message)
    ipcRenderer.on("curated:connection-error", listener)
    return () => ipcRenderer.removeListener("curated:connection-error", listener)
  },
  list: () => ipcRenderer.invoke("curated:connections"),
  connect: (url) => ipcRenderer.invoke("curated:connect", url),
  cancel: () => ipcRenderer.invoke("curated:cancel-connect"),
  forget: (url) => ipcRenderer.invoke("curated:forget", url),
})
