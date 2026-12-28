import { describe, expect, it } from "vitest"
import { requiredVariants } from "./registry/assets"
import { BOARD_SPECIMENS } from "./registry"
import { DEPRECATED_SPECIMENS } from "./registry/deprecated"
import { COVERAGE_MANIFEST } from "./coverage-manifest"
import { buildCoverageSummary, validateBoardCatalog } from "./reference-format"

const sources = Object.keys(import.meta.glob([
  "/src/**/*.vue", "!/src/dev/**", "!/src/native-player-prototype/**",
  "/src/components/jav-library/sidebar-library-icons.ts", "/src/composables/use-app-toast.ts",
  "/src/components/ui/*/index.ts", "/src/style.css", "/package.json", "/src/i18n/index.ts", "/src/components/dev/ControlInspector.vue",
])).map(path => path.slice(1))

describe("control board inventory", () => {
  it("tracks every product file and UI family, including pending reviews", () => {
    const paths = new Set(COVERAGE_MANIFEST.map(entry => entry.path))
    for (const file of sources) {
      if (file.startsWith("src/components/ui/")) {
        const folder = file.split("/").slice(0, 4).join("/") + "/"
        expect([...paths].some(path => path.startsWith(folder)), folder).toBe(true)
      } else if (file.endsWith(".vue") && !file.startsWith("src/components/dev/")) expect(paths.has(file), file).toBe(true)
    }
    for (const path of paths) expect(sources, path).toContain(path)
  })

  it("references product implementations in every sample wrapper", () => {
    const wrappers = import.meta.glob<string>("./samples/*.vue", { eager: true, query: "?raw", import: "default" })
    for (const [path, source] of Object.entries(wrappers)) {
      expect(source, path).toMatch(/from "(?:@\/(?:components|desktop-connection)\/|lucide-vue-next)/)
      expect(source, path).not.toMatch(/from "@\/(?:services|api)\/|localStorage\.|window\.javLibrary/)
    }
  })

  it("assigns a stable reference to every product CVA combination", () => {
    const ids = new Set(BOARD_SPECIMENS.map(item => item.id))
    for (const id of requiredVariants) expect(ids.has(id), id).toBe(true)
  })

  it("counts file reviews separately and waits for isolated documents to render", () => {
    const loading = new Set(["movie.delete-dialog.trash"])
    const rows = buildCoverageSummary(BOARD_SPECIMENS, COVERAGE_MANIFEST, new Set(), loading)
    const dialogs = rows.find(row => row.section === "overlays")!
    expect(dialogs.loading).toBe(1)
    expect(dialogs.covered).toBe(dialogs.expected - 1)
    expect(rows.reduce((sum, row) => sum + row.expected, 0)).toBe(BOARD_SPECIMENS.length)
  })

  it("checks the runtime registry in both directions and catches removed samples", () => {
    expect(validateBoardCatalog(BOARD_SPECIMENS, DEPRECATED_SPECIMENS, COVERAGE_MANIFEST)).toEqual([])
    for (const item of BOARD_SPECIMENS) {
      for (const path of [item.sourceFile, ...item.usedIn]) expect(sources, item.id).toContain(path)
      expect(COVERAGE_MANIFEST.some(entry => entry.section === item.section && entry.path === item.sourceFile
        && entry.specimenIds.includes(item.id)), item.id).toBe(true)
    }
    const remaining = BOARD_SPECIMENS.filter(item => item.id !== "ui.button.link.icon-lg")
    const rows = buildCoverageSummary(remaining, COVERAGE_MANIFEST)
    expect(rows.find(row => row.section === "primitives")?.missing).toBe(1)
  })
})
