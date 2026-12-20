import { expect, test } from "@playwright/test"

test("MCP and subtitles remain available when in-page AI is disabled", async ({ page }) => {
  const chatRequests: string[] = []
  page.on("request", request => {
    if (/^\/api\/ai\/(chat|sessions)(\/|$)/.test(new URL(request.url()).pathname)) chatRequests.push(request.url())
  })
  await page.goto("http://127.0.0.1:4173/#/settings?section=ai")
  const settings = page.locator("[data-ai-settings]")
  const actions = settings.locator("[data-ai-enabled]")
  const mcp = settings.locator("[data-ai-mcp-enabled]")
  await expect(actions).toHaveAttribute("aria-checked", "false")
  await expect(settings.locator("[data-ai-provider-card]")).toBeHidden()
  await expect(settings.locator("[data-subtitle-settings-card]")).toBeVisible()
  await expect(settings.locator("[data-ai-statistics-card]")).toBeVisible()
  await mcp.click()
  await expect(mcp).toHaveAttribute("aria-checked", "true")
  await actions.click()
  await expect(settings.locator("[data-ai-provider-card]")).toBeVisible()
  await expect(page.locator("[data-agent-entry], #agent-panel, #ai-step-limit-enabled")).toHaveCount(0)
  await actions.click()
  await expect(actions).toHaveAttribute("aria-checked", "false")
  await page.reload()
  await expect(mcp).toHaveAttribute("aria-checked", "true")
  await expect(actions).toHaveAttribute("aria-checked", "false")
  await expect(settings.locator("[data-subtitle-settings-card]")).toBeVisible()
  expect(chatRequests).toEqual([])
})
