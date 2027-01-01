import { expect, test } from "@playwright/test"

const base = "http://127.0.0.1:4173/#"

test("actor tags survive reload, filter the wall and roll back independently", async ({ page }) => {
  await page.goto(base + "/actors/Mina%20Kaze")
  const dialog = page.getByRole("dialog")
  await page.locator("[data-actor-curation]").click()
  const input = dialog.getByRole("textbox")
  await input.fill("Studio pick")
  await input.press("Enter")
  await input.fill("Portrait")
  await dialog.getByRole("button", { name: "Save", exact: true }).click()
  await expect(dialog).toBeHidden()
  await page.reload()
  await expect(page.getByText("Portrait", { exact: true })).toBeVisible()
  await page.goto(base + "/actors")
  await page.locator("[data-actor-tag-filter]").click()
  for (const tag of ["Studio pick", "Portrait"]) {
    await page.locator('[data-library-facet-picker-option="' + tag + '"]').click()
  }
  await page.keyboard.press("Escape")
  const cards = page.locator("[data-actor-grid] [data-actor-card]")
  await expect(cards).toHaveCount(1)
  await expect(cards).not.toContainText("Studio pick")
  await page.locator('label:has(input[name="actor-view"][value="compact"])').click()
  await expect(cards).toHaveCount(1)
  await expect(cards).toContainText("Studio pick")
  await page.locator('[data-library-filter-chip="Studio pick"]').click()
  await expect(page.locator("[data-library-filter-chip]")).toHaveCount(1)
  const tag = cards.getByRole("button", { name: /Filter list by actor tag.*Studio pick/ })
  await tag.click()
  await expect(page.locator("[data-library-filter-chip]")).toHaveCount(2)
  await tag.press("Enter")
  await expect(page.locator("[data-library-filter-chip]")).toHaveCount(2)
  await expect(cards).toHaveCount(1)
  await page.locator('label:has(input[name="actor-view"][value="wall"])').click()
  await expect(cards).not.toContainText("Studio pick")
  await cards.click()
  await page.locator("[data-actor-curation]").click()
  await dialog.getByRole("button", { name: "Restore", exact: true }).first().click()
  await dialog.getByRole("button", { name: "Save", exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText("Studio pick", { exact: true })).toHaveCount(0)
})

test("batch links an existing model, then undo prevents repeat linking", async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("curated-mock-book-metadata-v1", JSON.stringify({
      "photo:mock-photo-1": { cleanTitle: "Sample", translatedTitle: "Sample", models: [{ name: "Mina Kaze", evidence: "Mina Kaze" }] },
    }))
  })
  await page.goto(base + "/settings?section=photos")
  await page.getByRole("switch", { name: "Enable photos" }).click()
  await page.locator("#link-models").click()
  await expect(page.getByText(/New links · 1/)).toBeVisible()
  await page.goto(base + "/actors/Mina%20Kaze")
  await page.locator("[data-actor-photos] a").click()
  await expect(page.locator("[data-photo-detail-models] a")).toHaveCount(1)
  await page.locator("[data-actor-curation]").click()
  const dialog = page.getByRole("dialog")
  await dialog.getByRole("button", { name: "Restore", exact: true }).first().click()
  await dialog.getByRole("button", { name: "Save", exact: true }).click()
  await expect(page.locator("[data-photo-detail-models] a")).toHaveCount(0)
  await page.goto(base + "/settings?section=photos")
  await page.locator("#link-models").click()
  await expect(page.getByText(/New links · 0/)).toBeVisible()
})

test("manual links, reassignment and unlink preserve the original credit on mobile", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.addInitScript(() => {
    localStorage.setItem("curated-mock-book-metadata-v1", JSON.stringify({
      "photo:mock-photo-1": { cleanTitle: "Sample", translatedTitle: "Sample", models: [{ name: "Unknown model", evidence: "Unknown model" }] },
    }))
  })
  await page.goto(base + "/settings?section=photos")
  await page.getByRole("switch", { name: "Enable photos" }).click()
  await page.goto(base + "/photos/mock-photo-1")
  const dialog = page.getByRole("dialog")
  const link = page.locator("[data-photo-detail-models] a")
  for (const actor of ["Mina Kaze", "Rin Asuka"]) {
    await page.locator("[data-actor-curation]").click()
    await dialog.getByRole("textbox").fill(actor)
    await dialog.getByRole("button", { name: new RegExp(actor) }).click()
    await dialog.getByRole("button", { name: "Save", exact: true }).click()
    await expect(link).toContainText(actor)
    await expect(page.locator('[data-book-credit-tag="Unknown model"]')).toBeVisible()
  }
  await page.locator("[data-actor-curation]").click()
  await dialog.getByRole("button", { name: "Unlink", exact: true }).click()
  await dialog.getByRole("button", { name: "Save", exact: true }).click()
  await expect(link).toHaveCount(0)
  await expect(page.locator('[data-book-credit-tag="Unknown model"]')).toBeVisible()
})
