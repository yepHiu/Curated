import { formatBytes, metricKeys } from "./vite.bundle-policy.ts"
import type { AssetSize, Finding, Policy, Snapshot } from "./vite.bundle-policy.ts"

export interface BundleReport extends Snapshot {
  policy: Policy
  findings: Finding[]
  assets: AssetSize[]
  initialChunks: string[]
  chunks: (AssetSize & { gzipBytes: number; topModules: { id: string }[] })[]
  comparisons: { recent: Snapshot | null; reviewed: Snapshot | null }
}

/** Keep names inside one Markdown cell, including names originating in a PR. */
export function code(value: string): string {
  return "`" + value.replace(/[\r\n`]/g, " ").replaceAll("|", "\\|") + "`"
}

function delta(current: number, base?: number): string {
  if (base === undefined) return "缺少基线"
  const diff = current - base
  if (diff === 0) return "持平"
  const sign = diff > 0 ? "+" : "−"
  const bytes = Math.abs(diff) < 1000 ? Math.abs(diff) + " B" : formatBytes(Math.abs(diff))
  const ratio = base ? "（" + sign + (100 * Math.abs(diff) / base).toFixed(1) + "%）" : ""
  return sign + bytes + ratio
}

export function bundleVerdict({ findings }: BundleReport): string {
  const errors = findings.filter(item => item.level === "error").length
  const warnings = findings.length - errors
  if (errors) return `🔴 体积超限，${errors} 项阻断，${warnings} 项提醒`
  return warnings ? `🟡 体积检查通过，${warnings} 项提醒（不阻断）` : "🟢 体积检查通过，无提醒"
}

/** The same analysis drives the downloadable Markdown and the CI summary. */
export function renderBundle(report: BundleReport): string {
  const { metrics, policy, comparisons: { recent, reviewed }, findings, assets } = report
  const initial = new Set(report.initialChunks)
  const chunks = report.chunks.filter(chunk => initial.has(chunk.fileName))
  const fonts = assets.filter(asset => /\.(ttf|otf|woff2?)$/i.test(asset.fileName)).reduce((sum, a) => sum + a.rawBytes, 0)
  const lines = [`**${bundleVerdict(report)}** · ${report.mode === "web" ? "Web API" : "Mock"}`, "",
    `首屏 JS 压缩后约 **${formatBytes(metrics.initialGzip)}**。`,
    ...(recent ? [`较最近主分支 **${delta(metrics.initialGzip, recent.metrics.initialGzip)}**。`] : []),
    ...(reviewed ? [`较人工基线 **${delta(metrics.initialGzip, reviewed.metrics.initialGzip)}**。`] : []),
    "", `前端产物共 **${formatBytes(metrics.distRaw)}**（${assets.length} 个文件）。`]
  if (fonts && metrics.distRaw) lines.push(`其中字体 ${formatBytes(fonts)}，占 ${(100 * fonts / metrics.distRaw).toFixed(1)}%。`)
  lines.push("")
  if (!recent) lines.push("- 最近主分支快照不可用，无法判断近期变化。")
  if (!reviewed) lines.push("- 缺少同模式的人工基线，无法判断累计变化。")
  for (const level of ["error", "warning"]) {
    for (const finding of findings.filter(item => item.level === level)) {
      lines.push(`- **${level === "error" ? "阻断" : "提醒"}**　${finding.message}`)
    }
  }
  lines.push("", "| 指标 | 当前 | 较最近主分支 | 较人工基线 | 关注线 | 阻断线 |", "|---|---:|---:|---:|---:|---:|")
  for (const key of metricKeys) {
    const { label, warn, fail } = policy.metrics[key]
    const value = metrics[key]
    const flag = value > fail ? "🔴 " : value > warn ? "🟡 " : ""
    lines.push(`| ${label} | ${flag}**${formatBytes(value)}** | ${delta(value, recent?.metrics[key])} | ${delta(value, reviewed?.metrics[key])} | ${formatBytes(warn)} | ${formatBytes(fail)} |`)
  }
  lines.push("", "raw 为原始大小，gzip 为逐文件压缩估算。首屏包含入口和静态依赖。产物总量含字体及公共资源，不含 Electron、Go、FFmpeg 和安装包。",
    "", "<details><summary>查看基线数值和判定规则</summary>", "",
    "| 指标 | 最近主分支 | 人工基线 |", "|---|---:|---:|")
  for (const key of metricKeys) {
    lines.push(`| ${policy.metrics[key].label} | ${recent ? formatBytes(recent.metrics[key]) : "—"} | ${reviewed ? formatBytes(reviewed.metrics[key]) : "—"} |`)
  }
  lines.push("", "最近主分支取 Web 构建和前端质量检查通过后保存的快照。人工基线由维护者审阅后更新。",
    `近期增长超过 ${policy.growth.recentRatio * 100}%，或累计增长超过 ${policy.growth.reviewedRatio * 100}%，且超过对应的最小增长量时提醒。只有超过阻断线才会使体积检查失败。`,
    "", "</details>", "", `<details><summary>排查体积来源 · 首屏 ${chunks.length} 个 JS 分块和最大资源</summary>`, "",
    "按原始大小列出最大的 5 个首屏分块。优先检查这些分块中的静态导入。", "",
    "| 首屏分块 | raw | gzip | 最大模块 |", "|---|---:|---:|---|")
  for (const chunk of chunks.slice(0, 5)) {
    lines.push(`| ${code(chunk.fileName)} | ${formatBytes(chunk.rawBytes)} | ${formatBytes(chunk.gzipBytes)} | ${code(chunk.topModules[0]?.id ?? "—")} |`)
  }
  lines.push("", "| 最大资源（含按需加载） | 原始大小 |", "|---|---:|")
  for (const asset of assets.slice(0, 15)) lines.push(`| ${code(asset.fileName)} | ${formatBytes(asset.rawBytes)} |`)
  lines.push("", "完整分块、模块和阈值见 `bundle-analysis.json`。", "", "</details>", "")
  return lines.join("\n")
}
