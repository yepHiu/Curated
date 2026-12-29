// Run against a local Mock Vite server. Report timing separately from E2E pass/fail
// because animation frame cadence depends on the machine and browser.
import { chromium } from "@playwright/test"

const url = new URL(process.argv[2] ?? "http://127.0.0.1:5173/")
if (!["localhost", "127.0.0.1", "[::1]"].includes(url.hostname)) throw new Error("Use a local Mock server")
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  await page.goto(url.href)
  const trigger = page.locator("[data-control-board-trigger]")
  await trigger.waitFor()
  await page.waitForTimeout(650)
  const results = []
  for (let run = 0; run < 4; run++) {
    const result = await page.evaluate(async () => {
      const start = performance.now()
      const opening = [start]
      let firstView, previewsReady
      let previews = 0
      const tasks = []
      const observer = new PerformanceObserver(list => tasks.push(...list.getEntries()))
      observer.observe({ type: "longtask" })
      const tick = () => new Promise(resolve => requestAnimationFrame(() => resolve(performance.now())))
      document.querySelector("[data-control-board-trigger]").click()
      do {
        const now = await tick()
        opening.push(now)
        if (!firstView && document.querySelector("[data-board-viewport]")) firstView = now
        const count = document.querySelectorAll("iframe[data-board-preview]:not(.invisible)").length
        if (count !== previews) previewsReady = now
        previews = count
        if (!firstView && now - start > 15000) throw new Error("Control board did not open")
      } while (!firstView || opening.at(-1) - firstView < 4800)
      observer.disconnect()
      const viewport = document.querySelector("[data-board-viewport]")
      if (!previews || document.querySelector("[aria-busy=true][data-board-section], [data-preview-pending], [data-specimen-render-error], [data-board-preview].invisible, [data-board-content][aria-busy=true]")) {
        throw new Error("Previews did not settle in the sampling window")
      }
      function intervals(times) {
        return times.slice(1).map((time, i) => Math.round(time - times[i])).sort((a, b) => a - b)
      }
      async function gesture(zoom) {
        const times = [await tick()]
        while (times.at(-1) - times[0] <= 1600) {
          viewport.dispatchEvent(new WheelEvent("wheel", {
            deltaX: zoom ? 0 : 6, deltaY: zoom ? -2 : 4, clientX: 700, clientY: 400,
            ctrlKey: zoom, bubbles: true, cancelable: true,
          }))
          times.push(await tick())
        }
        return intervals(times)
      }
      const pan = await gesture(false)
      const zoom = await gesture(true)
      return {
        firstViewMs: Math.round(firstView - start), openMaxMs: intervals(opening).at(-1),
        longTasks: tasks.length, previews, previewsReadyMs: Math.round(previewsReady - start),
        panFrames: pan.length, zoomFrames: zoom.length, zoomP95Ms: zoom[Math.floor(zoom.length * 0.95)],
      }
    })
    results.push({ run: run || "first", ...result })
    await page.locator("[data-board-close]").click()
    await trigger.waitFor()
    await page.waitForTimeout(500)
  }
  console.table(results)
} finally {
  await browser.close()
}
