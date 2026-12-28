import path from "node:path"
import { fileURLToPath } from "node:url"
import vue from "@vitejs/plugin-vue"
import { defineConfig } from "vitest/config"

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)

export default defineConfig({
  envDir: false,
  plugins: [vue()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    env: { VITE_USE_WEB_API: "false", VITE_API_BASE_URL: "" },
    include: ["tests/contract/**/*.test.ts"],
    testTimeout: 60_000,
    hookTimeout: 60_000,
  },
})
