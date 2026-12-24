import { readFileSync } from "node:fs"
import { join } from "node:path"
import { code, renderBundle } from "./bundle-report.ts"
import type { BundleReport } from "./bundle-report.ts"
import { formatBytes, isSnapshot } from "./vite.bundle-policy.ts"

type Checks = Record<string, { result: string; outputs?: Record<string, string> }>
interface Job {
  id: number
  name: string
  conclusion: string | null
  started_at: string
  completed_at: string
  run_attempt: number
  steps: { name: string; conclusion: string; number: number }[]
}
interface Artifact { id: number; name: string; size_in_bytes: number; expired: boolean }
interface Row { title: string; status: string; job?: Job; optional?: boolean }
const labels: Record<string, string> = {
  success: "✅ 通过", failure: "❌ 失败", cancelled: "⏹ 已取消", skipped: "⏭ 跳过", timed_out: "❌ 超时", unknown: "❔ 未知",
}

function duration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "—"
  const seconds = Math.round(ms / 1000)
  return (seconds >= 60 ? `${Math.floor(seconds / 60)} 分 ` : "") + `${seconds % 60} 秒`
}

function testRow(title: string, raw?: string): string {
  try {
    const { passed, failed, skipped, flaky } = JSON.parse(raw || "{}")
    if ([passed, failed, skipped, flaky ?? 0].every(n => Number.isSafeInteger(n) && n >= 0)) {
      return `| ${title} | ${passed} | ${failed} | ${skipped} | ${flaky ?? "—"} |`
    }
  } catch { /* Missing counts must not hide the job result. */ }
  return `| ${title} | 未获取 | — | — | — |`
}

/** A reusable workflow can prefix job names. Keep the runner result if API metadata is incomplete. */
function checkRows(checks: Checks, jobs: Job[], desktop: boolean): Row[] {
  const find = (name: string) => jobs.find(job => job.name === name || job.name.endsWith(" / " + name))
  const rows: Row[] = []
  function add(key: string, title: string, name: string, optional = false) {
    rows.push({ title, status: checks[key]?.result || "unknown", job: find(name), optional })
  }
  add("frontend-quality", "前端、Electron 与发布脚本", "Frontend, Electron, and release scripts")
  add("backend-quality", "Go 测试与静态检查", "Go test and vet")
  add("runtime-e2e", "浏览器端到端测试", "Runtime browser e2e")
  add("web-build", "Server Web 构建", "Server Web build", desktop)
  const linux = ["amd64", "arm64"].map(arch => {
    const job = find(`linux-server (${arch}) / package`)
    return { title: `Linux 与 Docker · ${arch}`, job, status: job?.conclusion || "unknown", optional: desktop }
  })
  const matrix = checks["linux-server"]?.result || "unknown"
  const consistent = matrix === "success" ? linux.every(row => row.status === "success") : linux.some(row => row.status === matrix)
  if (consistent && linux.every(row => row.status !== "unknown")) rows.push(...linux)
  else rows.push({ title: "Linux 与 Docker（双架构汇总）", status: matrix, optional: desktop })
  add("bundle-snapshot", "保存主分支体积快照", "Save successful master bundle snapshot", true)
  return rows
}

export function renderCI(env: NodeJS.ProcessEnv, checks: Checks, jobs: Job[], artifacts: Artifact[], bundle?: BundleReport): string {
  const repo = `${env.GITHUB_SERVER_URL}/${env.GITHUB_REPOSITORY}`
  const run = `${repo}/actions/runs/${env.GITHUB_RUN_ID}`
  const sha = env.CI_SOURCE || ""
  const attempt = Number(env.GITHUB_RUN_ATTEMPT)
  const desktop = env.CI_COMPONENT === "desktop"
  const scope = desktop ? "Desktop" : env.CI_COMPONENT === "server" ? "Server" : "Server + Desktop"
  const rows = checkRows(checks, jobs, desktop)
  const count = (state: string) => rows.filter(row => row.status === state).length
  const failed = rows.filter(row => !["success", "cancelled", "skipped", "unknown"].includes(row.status))
  const incomplete = rows.some(row => row.status === "unknown" || (row.status === "skipped" && !row.optional))
  const verdict = failed.length ? "🔴 CI 失败" : count("cancelled") ? "⏹ CI 已取消" : incomplete ? "🟠 CI 未完成" : "🟢 CI 通过"
  const timed = rows.flatMap(({ job }) => job?.started_at && job.completed_at && job.run_attempt === attempt && job.conclusion !== "skipped" ? [job] : [])
  const elapsed = duration(Math.max(...timed.map(j => Date.parse(j.completed_at))) - Math.min(...timed.map(j => Date.parse(j.started_at))))
  const link = (row: Row) => row.job ? `[${row.title}](${run}/job/${row.job.id})` : row.title
  const lines = [`# Curated 构建总览 · [#${env.GITHUB_RUN_NUMBER}](${run})`, "",
    `**${verdict}** · ${count("success")} 项通过 · ${failed.length} 项失败 · ${count("skipped")} 项跳过 · ${count("cancelled")} 项取消`,
    "", `${scope} · ${code(env.GITHUB_HEAD_REF || env.GITHUB_REF_NAME || "—")} · [${sha.slice(0, 8)}](${repo}/commit/${sha}) · 第 ${attempt} 次运行 · 检查耗时 ${elapsed}`, ""]
  for (const row of failed) {
    const step = row.job?.steps.find(s => s.conclusion === "failure" || s.conclusion === "timed_out")
    const detail = step && row.job ? `[${code(step.name)}](${run}/job/${row.job.id}#step:${step.number}:1)` : "请查看任务日志"
    lines.push(`> **失败位置**　${link(row)} → ${detail}`, "")
  }
  let details = desktop ? "本次只检查 Desktop，未构建 Server Web。" : "未获取体积数据，请查看 Server Web 构建日志。"
  if (!desktop && isSnapshot(bundle) && bundle.mode === "web") {
    try { details = renderBundle(bundle) } catch { /* Incomplete artifact. */ }
  }
  lines.push(details.split("\n")[0]!, "", "## 检查结果", "", "| 任务与日志 | 结果 | 耗时 |", "|---|---|---:|")
  for (const row of rows) {
    const job = row.job
    const time = job && row.status !== "skipped" ? duration(Date.parse(job.completed_at) - Date.parse(job.started_at)) : "—"
    const reused = job && job.run_attempt < attempt ? `（沿用第 ${job.run_attempt} 次）` : ""
    lines.push(`| ${link(row)} | ${labels[row.status] || code(row.status)}${reused} | ${time} |`)
  }
  lines.push("", "耗时按本次有记录的任务起止时间计算，并行任务不累加。跳过的任务不计入通过数。")
  const unit = checks["frontend-quality"]?.outputs
  lines.push("", "## 测试用例", "", "| 测试范围 | 通过 | 失败 | 跳过或待办 | 重试后通过 |", "|---|---:|---:|---:|---:|",
    testRow("前端", unit?.frontend), testRow("Electron", unit?.electron), testRow("浏览器", checks["runtime-e2e"]?.outputs?.browser),
    "", "浏览器重试后通过的用例单独列出。Go 与 Python 测试结果可在对应任务日志中查看。")
  if (details.includes("\n")) lines.push("", "## Web 构建体积", "", details.slice(details.indexOf("\n") + 1).trim())
  lines.push("", `## 构建产物 · [查看全部](${run}#artifacts)`, "")
  const downloads = []
  for (const [type, title] of Object.entries({
    "server-web": "Server Web", "bundle-size": "体积报告与分析数据", "linux-server-amd64": "Linux amd64",
    "linux-server-arm64": "Linux arm64", "docker-server-amd64": "Docker amd64", "docker-server-arm64": "Docker arm64",
    "playwright-runtime-diagnostics": "浏览器失败诊断",
  })) {
    const suffix = type === "playwright-runtime-diagnostics" ? "" : sha + "-"
    const file = artifacts.find(a => a.name === `${type}-${suffix}${attempt}` && !a.expired)
    if (file) downloads.push(`| [${title}](${run}/artifacts/${file.id}) | ${formatBytes(file.size_in_bytes)} |`)
  }
  if (downloads.length) lines.push("| 本次上传的文件 | 下载大小 |", "|---|---:|", ...downloads)
  else lines.push("没有可列出的本次产物。请在运行页核对上传状态和历史尝试。")
  return lines.join("\n") + "\n"
}

if (import.meta.main) {
  function read(file: string) {
    try { return JSON.parse(readFileSync(join(process.env.RUNNER_TEMP!, file), "utf8")) }
    catch { return undefined }
  }
  console.log(renderCI(process.env, JSON.parse(process.env.CI_CHECKS!), read("jobs.json")?.jobs ?? [],
    read("artifacts.json")?.artifacts ?? [], read("report/bundle-analysis.json")))
}
