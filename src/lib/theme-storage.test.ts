import { beforeEach, describe, expect, it } from "vitest"
import {
  applyThemeToDocument,
  DARK_THEME_COLOR,
  LIGHT_THEME_COLOR,
} from "./theme-storage"

describe("theme-storage theme-color meta sync", () => {
  beforeEach(() => {
    document.head.innerHTML = '<meta name="theme-color" content="#0d0f1a" />'
    document.documentElement.classList.remove("dark")
  })

  it("syncs meta[name=theme-color] when applying dark and light themes", () => {
    const meta = document.querySelector('meta[name="theme-color"]')!
    applyThemeToDocument("light")
    expect(document.documentElement.classList.contains("dark")).toBe(false)
    expect(meta.getAttribute("content")).toBe(LIGHT_THEME_COLOR)

    applyThemeToDocument("dark")
    expect(document.documentElement.classList.contains("dark")).toBe(true)
    expect(meta.getAttribute("content")).toBe(DARK_THEME_COLOR)
  })
})
