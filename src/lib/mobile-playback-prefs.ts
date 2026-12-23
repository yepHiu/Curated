export const MOBILE_NATIVE_CONTROLS_STORAGE_KEY = "curated-mobile-native-controls-v1"

export function readMobileNativeControlsPref(): boolean {
  if (typeof localStorage === "undefined") return false
  try {
    return localStorage.getItem(MOBILE_NATIVE_CONTROLS_STORAGE_KEY) === "1"
  } catch {
    return false
  }
}

export function writeMobileNativeControlsPref(enabled: boolean): void {
  if (typeof localStorage === "undefined") return
  try {
    localStorage.setItem(MOBILE_NATIVE_CONTROLS_STORAGE_KEY, enabled ? "1" : "0")
  } catch {
    /* ignore storage quota / private mode */
  }
}
