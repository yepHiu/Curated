import { describe, expect, it } from "vitest"
import {
  SETTINGS_NAV_GROUPS,
  isSettingsSectionAvailable,
  SETTINGS_NAV_ITEMS,
  isSettingsSectionSlug,
  resolveSettingsSectionSlug,
} from "./settings-nav"

describe("settings navigation", () => {
  it("omits the retired security section while keeping the access group", () => {
    expect(SETTINGS_NAV_ITEMS.map((item) => item.slug)).not.toContain("security")
    expect(isSettingsSectionSlug("security")).toBe(false)
    expect(resolveSettingsSectionSlug("security")).toBeNull()
    expect(SETTINGS_NAV_GROUPS.find((group) => group.labelKey === "settings.navGroupAccess")?.items)
      .toEqual([{ slug: "network", labelKey: "settings.navNetwork" }])
  })

  it("groups content libraries and preserves legacy deep links", () => {
    expect(SETTINGS_NAV_GROUPS.find((group) => group.labelKey === "settings.navGroupLibrary")?.items.map((item) => item.slug))
      .toEqual(["metadata", "library", "comics", "photos"])
    expect(SETTINGS_NAV_GROUPS.find((group) => group.labelKey === "settings.navGroupLibrary")?.items)
      .toEqual(expect.arrayContaining([
        { slug: "comics", labelKey: "settings.navComics" },
        { slug: "photos", labelKey: "settings.navPhotos" },
      ]))
    expect(SETTINGS_NAV_ITEMS.map((item) => item.slug)).not.toContain("experimental")
    expect(resolveSettingsSectionSlug("experimental")).toBe("comics")
    expect(resolveSettingsSectionSlug("logging")).toBe("maintenance")
    expect(resolveSettingsSectionSlug("libraryBehavior")).toBe("library")
  })
})

it("keeps Desktop server switching available on remote connections", () => {
  expect(isSettingsSectionAvailable("network", false, true)).toBe(true)
  expect(isSettingsSectionAvailable("network", false, false)).toBe(false)
  expect(isSettingsSectionAvailable("ai", false, false)).toBe(true)
  for (const slug of ["metadata", "maintenance"] as const) {
    expect(isSettingsSectionAvailable(slug, true, false)).toBe(true)
    expect(isSettingsSectionAvailable(slug, false, true)).toBe(false)
  }
})
