// @vitest-environment node
import { describe, expect, it } from "vitest"
import { renderCI } from "../../scripts/build/ci-summary"

const env = {
  GITHUB_SERVER_URL: "https://github.com", GITHUB_REPOSITORY: "org/repo", GITHUB_RUN_ID: "123",
  GITHUB_RUN_NUMBER: "14", GITHUB_RUN_ATTEMPT: "2", GITHUB_REF_NAME: "master", CI_SOURCE: "abc12345",
}
const success = { result: "success" }
const skipped = { result: "skipped" }
const checks = {
  "frontend-quality": { ...success, outputs: { frontend: '{"passed":10,"failed":0,"skipped":1}', electron: "invalid" } },
  "backend-quality": success, "runtime-e2e": success, "web-build": success, "linux-server": success, "bundle-snapshot": skipped,
}

/** Reproduce a matrix called through a release workflow, including a partial rerun. */
function linux(arch: string, id: number) {
  return {
    id, name: `release / linux-server (${arch}) / package`, conclusion: "success", run_attempt: 2,
    started_at: "2026-01-01T00:01:00Z", completed_at: "2026-01-01T00:01:25Z", steps: [],
  }
}

describe("CI report", () => {
  it("links the failed architecture and step without adding concurrent durations", () => {
    const jobs = [linux("amd64", 20), {
      ...linux("arm64", 21), conclusion: "failure", steps: [{ name: "Test headless runtime", conclusion: "failure", number: 10 }],
    }]
    const summary = renderCI(env, { ...checks, "linux-server": { result: "failure" } }, jobs, [])
    expect(summary).toContain("CI 失败")
    expect(summary).toContain("5 项通过 · 1 项失败 · 1 项跳过")
    expect(summary).toContain("检查耗时 25 秒")
    expect(summary).toContain("/job/21#step:10:1")
    expect(summary).toContain("Test headless runtime")
    expect(summary).toContain("前端 | 10 | 0 | 1")
    expect(summary).toContain("Electron | 未获取")
  })

  it("reports unavailable data without inventing a matrix result or a zero size", () => {
    const summary = renderCI(env, { ...checks, "linux-server": { result: "failure" } }, [], [])
    expect(summary).toContain("CI 失败")
    expect(summary).toContain("双架构汇总")
    expect(summary).toContain("未获取体积数据")
    expect(summary).not.toMatch(/NaN|Infinity|0\.00 kB/)
    expect(renderCI(env, { ...checks, "runtime-e2e": skipped }, [], [])).toContain("CI 未完成")
    expect(renderCI(env, { ...checks, "runtime-e2e": { result: "cancelled" } }, [], [])).toContain("CI 已取消")
  })

  it("distinguishes Desktop scope from an incomplete run", () => {
    const summary = renderCI({ ...env, CI_COMPONENT: "desktop" }, { ...checks, "web-build": skipped, "linux-server": skipped }, [], [])
    expect(summary).toContain("CI 通过")
    expect(summary).toContain("本次只检查 Desktop")
    expect(summary).not.toContain("未获取体积数据")
  })

  it("labels reused checks and links only current unexpired artifacts", () => {
    const file = { id: 42, name: "server-web-abc12345-2", size_in_bytes: 1024, expired: false }
    const summary = renderCI(env, checks, [{ ...linux("amd64", 1), run_attempt: 1 }, linux("arm64", 2)], [
      { ...file, id: 43, name: "server-web-abc12345-1" }, { ...file, id: 44, expired: true }, file,
    ])
    expect(summary).toContain("沿用第 1 次")
    expect(summary).toContain("/artifacts/42")
    expect(summary).not.toMatch(/artifacts\/4[34]/)
  })
})
