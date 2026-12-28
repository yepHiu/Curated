import { defineComponent } from "vue"
import { describe, expect, it } from "vitest"
import {
  buildCoverageSummary,
  formatSpecimenReference,
  isValidRepoRelativePath,
  validateBoardCatalog,
} from "./reference-format"
import type { ControlSpecimen, CoverageEntry, DeprecatedSpecimen } from "./types"

const Dummy = defineComponent({ template: "<div />" })

function makeSpecimen(overrides: Partial<ControlSpecimen> = {}): ControlSpecimen {
  return {
    id: "movie.delete-dialog.cancel",
    status: "active",
    section: "overlays",
    group: "确认弹窗",
    title: "影片删除确认 · 取消按钮",
    subtitle: "outline · default · rounded-2xl",
    symbolName: "Button",
    variantLabel: "variant=outline · size=default",
    reuseScope: "local-exception",
    reuseNote: "局部圆角 rounded-2xl",
    implementationKind: "local-variant",
    sourceFile: "src/components/jav-library/MovieDeleteConfirmDialog.vue",
    usedIn: ["src/components/jav-library/MovieDeleteConfirmDialog.vue"],
    platform: "all",
    verificationStatus: "verified",
    specCompliance: "compliant",
    states: ["default", "disabled"],
    component: Dummy,
    ...overrides,
  }
}

describe("control-board reference-format", () => {
  it("formats a four-line sanitized reference matching REQ-0094 §5.1", () => {
    const text = formatSpecimenReference(makeSpecimen(), {
      state: "default",
      theme: "light",
      locale: "zh-CN",
      containerWidth: 448,
    })
    expect(text).toBe(
      [
        "影片删除确认 · 取消按钮 [movie.delete-dialog.cancel]",
        "Button · variant=outline · size=default · 可用 · 局部圆角 rounded-2xl",
        "浅色 · 简体中文 · 容器宽 448 CSS px",
        "src/components/jav-library/MovieDeleteConfirmDialog.vue",
      ].join("\n"),
    )
  })

  it("rejects absolute paths and traversal segments", () => {
    expect(isValidRepoRelativePath("src/components/ui/button/index.ts")).toBe(true)
    expect(isValidRepoRelativePath("/Users/alice/repo/src/a.vue")).toBe(false)
    expect(isValidRepoRelativePath("C:\\repo\\src\\a.vue")).toBe(false)
    expect(isValidRepoRelativePath("../outside/a.vue")).toBe(false)
  })

  it("catches duplicate IDs, reused deprecated IDs, and broken manifest refs", () => {
    const active = [makeSpecimen(), makeSpecimen()]
    const deprecated: DeprecatedSpecimen[] = [
      {
        id: "movie.delete-dialog.cancel",
        status: "deprecated",
        title: "旧取消按钮",
        formerPurpose: "测试退役冲突",
        deprecatedAt: "2026-12-28",
        deprecatedReason: "已被替代",
        replacedById: "missing.id",
      },
    ]
    const manifest: CoverageEntry[] = [
      {
        path: "src/components/ui/button",
        section: "primitives",
        name: "Button",
        classification: "covered",
        specimenIds: ["ui.button.missing"],
      },
      {
        path: "src/components/ui/glass",
        section: "surfaces",
        name: "Glass",
        classification: "excluded",
        specimenIds: [],
      },
    ]
    const issues = validateBoardCatalog(active, deprecated, manifest)
    const codes = new Set(issues.map((item) => item.code))
    expect(codes.has("duplicate-id")).toBe(true)
    expect(codes.has("reused-deprecated-id")).toBe(true)
    expect(codes.has("invalid-replaced-by")).toBe(true)
    expect(codes.has("missing-specimen-ref")).toBe(true)
    expect(codes.has("missing-exclude-reason")).toBe(true)
  })

  it("builds section coverage summary accurately including pending and failed items", () => {
    const specimens = [
      makeSpecimen({ id: "ui.button.default.default", section: "primitives", verificationStatus: "pending-env" }),
    ]
    const manifest: CoverageEntry[] = [
      {
        path: "src/components/ui/button",
        section: "primitives",
        name: "Button",
        classification: "covered",
        specimenIds: ["ui.button.default.default"],
      },
      {
        path: "src/components/ui/badge",
        section: "primitives",
        name: "Badge",
        classification: "covered",
        specimenIds: ["ui.badge.missing"],
      },
    ]
    const rows = buildCoverageSummary(specimens, manifest, new Set(["ui.button.default.default"]))
    const primitives = rows.find((row) => row.section === "primitives")!
    expect(primitives.expected).toBe(2)
    expect(primitives.covered).toBe(1)
    expect(primitives.missing).toBe(1)
    expect(primitives.pendingEnv).toBe(1)
    expect(primitives.renderFailed).toBe(1)
  })
})
