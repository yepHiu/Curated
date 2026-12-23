import { BrowserWindow, screen } from "electron"
import { expect, it, vi } from "vitest"
import { createNativePlayerOverlay } from "./native-player-overlay"

vi.mock("electron", async () => {
  const { EventEmitter } = await import("node:events")
  return {
    screen: { screenToDipRect: vi.fn() },
    BrowserWindow: vi.fn(function () {
      return Object.assign(new EventEmitter(), { setMinimumSize: vi.fn(), setMaximumSize: vi.fn() })
    }),
  }
})

it("starts on the host display and releases Electron's fixed size without enabling independent drag or resize", () => {
  const pixels = { x: -1800, y: 60, width: 1701, height: 1002 }
  const dip = { x: -1200, y: 40, width: 1134, height: 668 }
  vi.mocked(screen.screenToDipRect).mockReturnValue(dip)
  const overlay = createNativePlayerOverlay(pixels, "Curated", "playback-preload.cjs")
  expect(screen.screenToDipRect).toHaveBeenCalledWith(null, pixels)
  expect(BrowserWindow).toHaveBeenCalledWith(expect.objectContaining({
    ...dip, frame: false, thickFrame: false, resizable: false, movable: false, show: false,
  }))
  expect(overlay.setMinimumSize).toHaveBeenCalledWith(0, 0)
  expect(overlay.setMaximumSize).toHaveBeenCalledWith(0, 0)
  for (const action of ["will-move", "will-resize"]) {
    const preventDefault = vi.fn()
    overlay.emit(action, { preventDefault })
    expect(preventDefault).toHaveBeenCalledOnce()
  }
})
