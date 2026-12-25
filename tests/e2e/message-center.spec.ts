import { expect, test } from "@playwright/test"

test("recent results survive opening, queue drains and clearing history preserves outstanding paths", async ({ page }) => {
  let busy = true
  let initial = true
  await page.addInitScript(() => {
    localStorage.setItem("curated-locale", "zh-CN")
    localStorage.setItem("curated-dev-performance-bar-hidden-v1", "true")
    Object.defineProperty(window, "EventSource", { value: undefined })
  })
  await page.route(/^https?:\/\/[^/]+\/api\//, async route => {
    const url = new URL(route.request().url())
    const reply = (json: object) => route.fulfill({ json })
    switch (url.pathname) {
      case "/api/auth/status": return reply({ pinEnabled: false, unlocked: true, setupRequired: false })
      case "/api/library/movies": return reply({ items: [], limit: 500, offset: 0, total: 0 })
      case "/api/settings": return reply({ libraryPaths: [], comicLibraryEnabled: false, photoLibraryEnabled: false })
      case "/api/health": return reply({ status: "ok", version: "e2e" })
      case "/api/library/paths/storage-status":
      case "/api/library/paths/storage-status/check":
        return reply({ items: ["A", "B"].map(id => ({ libraryPathId: id, title: "Archive " + id, status: "offline" })) })
      case "/api/tasks/recent": {
        const tasks = initial ? [] : [1, 2].map(n => ({
          taskId: "watch-" + n, type: "scan.library", status: "completed",
          finishedAt: "2026-01-01T10:00:00Z", metadata: { trigger: "fsnotify", scanImported: n, scanUpdated: 0, scanTotal: n },
        }))
        if (url.searchParams.get("limit") === "100") initial = false
        return reply({ tasks, scrapeQueue: busy ? { running: 2, waiting: 3, finished: 4 } : { running: 0, waiting: 0, finished: 0 } })
      }
      default: return reply({ items: [], total: 0, pendingCount: 0, movieIds: [], enabled: false })
    }
  })
  await page.goto("http://127.0.0.1:4174/#/library", { waitUntil: "domcontentloaded" })
  const trigger = page.locator("[data-notification-trigger]")
  await expect(trigger).toHaveText("2")
  await trigger.click()
  const panel = page.getByRole("dialog")
  await expect(panel.getByText(/已结束 4\/9.*运行中 2.*等待 3/)).toBeVisible()
  await expect(panel.getByText(/新入库 3 部/)).toHaveCount(1)
  await expect(panel.getByText("暂无新消息")).toHaveCount(0)
  await expect(panel.locator('[data-test="notification-row-action"]')).toHaveCount(2)
  busy = false
  await expect(panel.locator('[data-test="message-center-now-item"]')).toHaveCount(0)
  await page.keyboard.press("Escape")
  await expect(trigger).toHaveText("2")
  await trigger.click()
  await expect(panel.getByText(/新入库 3 部/)).toBeVisible()
  await panel.getByRole("button", { name: "查看全部" }).click()
  await panel.getByRole("button", { name: "清空" }).click()
  await expect(panel.getByText(/新入库/)).toHaveCount(0)
  await expect(trigger).toHaveText("2")
  await panel.locator('[data-test="notification-row-dismiss"]').first().click()
  await expect(trigger).toHaveText("1")
})
