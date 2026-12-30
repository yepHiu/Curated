import type {
  BoardLocale,
  BoardThemeMode,
  BoardWidthPreset,
  CatalogValidationIssue,
  ControlSectionId,
  ControlSpecimen,
  CoverageEntry,
  CoverageSummaryRow,
  DeprecatedSpecimen,
  SpecimenReferenceContext,
  SpecimenStateId,
} from "./types"
import { BOARD_SECTIONS } from "./types"

const STATE_LABELS: Record<SpecimenStateId, string> = {
  default: "可用",
  hover: "悬停",
  focus: "键盘聚焦",
  active: "按下",
  selected: "选中",
  disabled: "禁用",
  loading: "加载中",
  empty: "空态",
  error: "错误",
  restricted: "受限",
  confirm: "危险确认",
}

const THEME_LABELS: Record<BoardThemeMode, string> = {
  light: "浅色",
  dark: "深色",
}

const LOCALE_LABELS: Record<BoardLocale, string> = {
  "zh-CN": "简体中文",
  en: "English",
  ja: "日本語",
}

export function formatStateLabel(state: SpecimenStateId): string {
  return STATE_LABELS[state]
}

export function formatWidthLabel(width: BoardWidthPreset, measuredWidthPx?: number): string {
  if (width !== "auto") return `容器宽 ${width} CSS px`
  if (typeof measuredWidthPx === "number" && Number.isFinite(measuredWidthPx) && measuredWidthPx > 0) {
    return `容器宽 ${Math.round(measuredWidthPx)} CSS px`
  }
  return "容器宽 自适应"
}

/**
 * 生成可复制给 Agent 的稳定四行脱敏引用（遵循 REQ-0094 §5.1）。
 */
export function formatSpecimenReference(
  specimen: Pick<
    ControlSpecimen,
    "title" | "id" | "symbolName" | "variantLabel" | "reuseScope" | "reuseNote" | "sourceFile"
  >,
  ctx: SpecimenReferenceContext,
): string {
  const scopeSegment = specimen.reuseScope === "local-exception" ? specimen.reuseNote : "通用实现"
  const line1 = `${specimen.title} [${specimen.id}]`
  const line2 = `${specimen.symbolName} · ${specimen.variantLabel} · ${formatStateLabel(ctx.state)} · ${scopeSegment}`
  const line3 = `${THEME_LABELS[ctx.theme]} · ${LOCALE_LABELS[ctx.locale]} · ${formatWidthLabel(ctx.containerWidth, ctx.measuredWidthPx)}`
  const line4 = specimen.sourceFile
  return [line1, line2, line3, line4].join("\n")
}

export function isValidRepoRelativePath(value: string): boolean {
  if (!value || value.includes("\\")) return false
  if (value.startsWith("/") || value.startsWith("file://")) return false
  if (/^[a-zA-Z]:/.test(value)) return false
  if (value.includes("..")) return false
  return /^[a-zA-Z0-9._/@-]+$/.test(value)
}

export function validateBoardCatalog(
  specimens: readonly ControlSpecimen[],
  deprecated: readonly DeprecatedSpecimen[],
  manifest: readonly CoverageEntry[],
): CatalogValidationIssue[] {
  const issues: CatalogValidationIssue[] = []
  const activeIds = new Set<string>()
  const deprecatedIds = new Set<string>()

  for (const item of deprecated) {
    if (deprecatedIds.has(item.id)) {
      issues.push({
        code: "duplicate-id",
        targetId: item.id,
        message: `退役标识重复：${item.id}`,
      })
    }
    deprecatedIds.add(item.id)
  }

  for (const specimen of specimens) {
    if (deprecatedIds.has(specimen.id)) {
      issues.push({
        code: "reused-deprecated-id",
        targetId: specimen.id,
        message: `禁止复用已退役标识：${specimen.id}`,
      })
    }
    if (activeIds.has(specimen.id)) {
      issues.push({
        code: "duplicate-id",
        targetId: specimen.id,
        message: `样例标识重复：${specimen.id}`,
      })
    }
    activeIds.add(specimen.id)

    if (!isValidRepoRelativePath(specimen.sourceFile)) {
      issues.push({
        code: "invalid-source-path",
        targetId: specimen.id,
        message: `来源路径不是合法的仓库相对路径：${specimen.sourceFile}`,
      })
    }

    for (const usage of specimen.usedIn) {
      if (!isValidRepoRelativePath(usage)) {
        issues.push({
          code: "invalid-used-in-path",
          targetId: specimen.id,
          message: `使用位置不是合法的仓库相对路径：${usage}`,
        })
      }
    }
  }

  for (const item of deprecated) {
    if (item.replacedById && !activeIds.has(item.replacedById)) {
      issues.push({
        code: "invalid-replaced-by",
        targetId: item.id,
        message: `退役样例 ${item.id} 的替代项不存在：${item.replacedById}`,
      })
    }
  }

  for (const entry of manifest) {
    if ((entry.classification === "excluded" || entry.classification === "pending") && !entry.reason?.trim()) {
      issues.push({
        code: "missing-exclude-reason",
        targetId: entry.path,
        message: `清单项 ${entry.path} 缺少排除或待处理说明`,
      })
    }
    if (entry.classification === "covered" || entry.classification === "deduped") {
      if (entry.specimenIds.length === 0) {
        issues.push({
          code: "missing-specimen-ref",
          targetId: entry.path,
          message: `清单项 ${entry.path} 未关联任何样例标识`,
        })
      }
      for (const id of entry.specimenIds) {
        if (!activeIds.has(id)) {
          issues.push({
            code: "missing-specimen-ref",
            targetId: entry.path,
            message: `清单项 ${entry.path} 引用了不存在的样例标识：${id}`,
          })
        }
      }
    }
  }

  return issues
}

export function buildCoverageSummary(
  specimens: readonly ControlSpecimen[],
  manifest: readonly CoverageEntry[],
  failedIds: ReadonlySet<string> = new Set(),
  loadingIds: ReadonlySet<string> = new Set(),
): CoverageSummaryRow[] {
  const byId = new Map<string, ControlSpecimen>()
  for (const s of specimens) byId.set(s.id, s)

  return BOARD_SECTIONS.map((section) => {
    const entries = manifest.filter((item) => item.section === section.id)
    const sectionSpecimens = specimens.filter((item) => item.section === section.id)

    let expected = 0
    let covered = 0
    let missing = 0
    let excluded = 0
    let pendingInventory = 0

    for (const entry of entries) {
      if (entry.classification === "excluded") {
        excluded += 1
        continue
      }
      if (entry.classification === "pending") {
        pendingInventory += 1
        continue
      }
      if (entry.classification === "deduped") continue
      expected += 1
      const allExist = entry.specimenIds.length > 0 && entry.specimenIds.every((id) => byId.has(id))
      if (!allExist) missing += 1
      else if (entry.specimenIds.every(id => !failedIds.has(id) && !loadingIds.has(id) && byId.get(id)?.verificationStatus === "verified")) covered += 1
    }

    const pendingEnv = sectionSpecimens.filter((s) => s.verificationStatus === "pending-env").length
    const renderFailed = sectionSpecimens.filter((s) => failedIds.has(s.id)).length

    return {
      section: section.id as ControlSectionId,
      title: section.title,
      expected,
      covered,
      missing,
      pendingEnv,
      excluded,
      pendingInventory,
      loading: sectionSpecimens.filter(s => loadingIds.has(s.id) && !failedIds.has(s.id)).length,
      renderFailed,
    }
  })
}
