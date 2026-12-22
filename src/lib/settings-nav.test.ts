import { describe, expect, it } from "vitest"
import {
  SETTINGS_NAV_GROUPS,
  isSettingsSectionAvailable,
  SETTINGS_NAV_ITEMS,
  isSettingsSectionSlug,
  resolveSettingsSectionSlug,
} from "./settings-nav"

describe("settings navigation", () => {
  it("includes the security section", () => {
    expect(SETTINGS_NAV_ITEMS).toContainEqual({
      slug: "security",
      labelKey: "settings.navSecurity",
    })
    expect(isSettingsSectionSlug("security")).toBe(true)
  })

  it("groups content libraries and preserves legacy deep links", () => {
    expect(SETTINGS_NAV_GROUPS.find((group) => group.labelKey === "settings.navGroupLibrary")?.items)
      .toEqual([
        { slug: "library", labelKey: "settings.navStorage" },
        { slug: "libraries", labelKey: "settings.navLibraries" },
      ])
    for (const slug of ["experimental", "comics", "photos", "anime", "series"]) {
      expect(isSettingsSectionSlug(slug)).toBe(false)
      expect(resolveSettingsSectionSlug(slug)).toBe("library")
    }
    expect(resolveSettingsSectionSlug("logging")).toBe("maintenance")
    expect(resolveSettingsSectionSlug("libraryBehavior")).toBe("library")
  })
})

it("keeps Desktop server switching available on remote connections", () => {
  expect(isSettingsSectionAvailable("network", false, true)).toBe(true)
  expect(isSettingsSectionAvailable("network", false, false)).toBe(false)
  expect(isSettingsSectionAvailable("ai", false, false)).toBe(true)
  expect(isSettingsSectionAvailable("libraries", true, false, false)).toBe(false)
  expect(isSettingsSectionAvailable("libraries", false, true, true)).toBe(false)
  expect(isSettingsSectionAvailable("libraries", true, false, true)).toBe(true)
  for (const slug of ["metadata", "maintenance"] as const) {
    expect(isSettingsSectionAvailable(slug, true, false)).toBe(true)
    expect(isSettingsSectionAvailable(slug, false, true)).toBe(false)
  }
})
