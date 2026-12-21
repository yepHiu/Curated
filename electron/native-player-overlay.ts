import { BrowserWindow, screen, type Rectangle } from "electron"

/** Windows 正式播放器和原型共用同一套透明层窗口约束。 */
export function createNativePlayerOverlay({ x, y, width, height }: Rectangle, title: string, preload: string): BrowserWindow {
  // 仅创建时用宿主客户区所在屏幕的 DIP，附着后由 Win32 SetWindowPos 独占物理几何。
  const bounds = screen.screenToDipRect(null, { x, y, width, height })
  const window = new BrowserWindow({
    ...bounds, title, show: false, frame: false, transparent: true, backgroundColor: "#00000000",
    thickFrame: false, skipTaskbar: true, autoHideMenuBar: true, resizable: false, movable: false,
    maximizable: false, minimizable: false, fullscreenable: false,
    webPreferences: { preload, sandbox: true, contextIsolation: true, nodeIntegration: false, backgroundThrottling: false },
  })
  // Electron 42.11.18 在创建不可缩放窗口时会把上下限都锁为初始尺寸。
  // 在 attach 前解除尺寸限制，保留禁止用户独立移动或缩放透明层的设置。
  window.setMinimumSize(0, 0)
  window.setMaximumSize(0, 0)
  window.on("will-move", event => event.preventDefault())
  window.on("will-resize", event => event.preventDefault())
  return window
}
