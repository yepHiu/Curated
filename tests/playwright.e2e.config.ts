import { defineConfig } from "@playwright/test"

const MOCK_BASE_URL = "http://127.0.0.1:4173"
const WEB_BASE_URL = "http://127.0.0.1:4174"

export default defineConfig({
  testDir: "./e2e",
  outputDir: "../.workspace/test-results",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  // Keep local cold-start transforms bounded; five parallel first loads can
  // otherwise consume the full per-test timeout before the app is interactive.
  workers: process.env.CI ? 1 : 2,
  reporter: "list",
  timeout: 30_000,
  expect: {
    timeout: 10_000,
  },
  use: {
    browserName: "chromium",
    headless: true,
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
    viewport: { width: 1280, height: 800 },
  },
  webServer: [
    {
      cwd: "..",
      command: "pnpm exec vite --mode e2e-mock --host 127.0.0.1 --port 4173 --strictPort",
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      url: MOCK_BASE_URL,
    },
    {
      cwd: "..",
      command: "pnpm exec vite --mode e2e-web --host 127.0.0.1 --port 4174 --strictPort",
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      url: WEB_BASE_URL,
    },
  ],
})
