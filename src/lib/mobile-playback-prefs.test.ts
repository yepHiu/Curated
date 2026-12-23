import { beforeEach, describe, expect, it } from "vitest"
import {
  MOBILE_NATIVE_CONTROLS_STORAGE_KEY,
  readMobileNativeControlsPref,
  writeMobileNativeControlsPref,
} from "./mobile-playback-prefs"

describe("mobile-playback-prefs", () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it("defaults to false and persists changes safely", () => {
    expect(readMobileNativeControlsPref()).toBe(false)
    writeMobileNativeControlsPref(true)
    expect(localStorage.getItem(MOBILE_NATIVE_CONTROLS_STORAGE_KEY)).toBe("1")
    expect(readMobileNativeControlsPref()).toBe(true)
    writeMobileNativeControlsPref(false)
    expect(readMobileNativeControlsPref()).toBe(false)
  })
})
