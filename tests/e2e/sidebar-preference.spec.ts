import { expect, test } from "@playwright/test"

test.use({ locale: "en-US" })

test("general settings and the header remember the desktop sidebar across navigation, resize and reload", async ({ page }) => {
  await page.goto("http://127.0.0.1:4173/#/settings?section=general", { waitUntil: "domcontentloaded" })
  const preference = page.getByRole("switch", { name: "Collapse sidebar by default" })
  const toggle = page.locator('[data-sidebar-toggle="desktop"]')
  const compactSidebar = page.locator('[data-shell-sidebar] [data-sidebar-compact="true"]')
  await expect(preference).not.toBeChecked()
  await expect(toggle).toHaveAttribute("aria-expanded", "true")
  await preference.click()
  await expect(compactSidebar).toBeVisible()

  await expect(compactSidebar.getByRole("link", { name: "Original", exact: true })).toBeVisible()
  await compactSidebar.getByRole("link", { name: "Movie", exact: true }).click()
  await expect(page.locator("[data-movie-scroll-region]")).toBeVisible()
  await expect(compactSidebar).toBeVisible()
  await page.setViewportSize({ width: 960, height: 800 })
  await page.locator("[data-mobile-menu-trigger]").click()
  await expect(page.locator("[data-shell-mobile-drawer] [data-sidebar-brand-link]")).toBeInViewport()
  await page.setViewportSize({ width: 1280, height: 800 })
  await expect(compactSidebar).toBeVisible()

  await page.reload({ waitUntil: "domcontentloaded" })
  await expect(compactSidebar).toBeVisible()
  await page.goBack()
  await expect(preference).toBeChecked()
  await toggle.click()
  await expect(preference).not.toBeChecked()
  await page.reload({ waitUntil: "domcontentloaded" })
  await expect(toggle).toHaveAttribute("aria-expanded", "true")
  await expect(preference).not.toBeChecked()
})
