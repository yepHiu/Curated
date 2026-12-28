import fs from "node:fs"
import path from "node:path"
import process from "node:process"

const ROOT = process.cwd()
const BOARD_DIR = path.join(ROOT, "src/dev/control-board")
const REGISTRY_DIR = path.join(BOARD_DIR, "registry")
const MANIFEST_FILE = path.join(BOARD_DIR, "coverage-manifest.ts")
const UI_DIR = path.join(ROOT, "src/components/ui")

/** 提取字符串数组/字段里的候选路径或 ID（静态正则扫描，零运行依赖）。 */
function readFileIfExists(filePath) {
  return fs.existsSync(filePath) ? fs.readFileSync(filePath, "utf8") : ""
}

function listFiles(dir, extFilter) {
  if (!fs.existsSync(dir)) return []
  const result = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      result.push(...listFiles(full, extFilter))
    } else if (!extFilter || extFilter(entry.name)) {
      result.push(full)
    }
  }
  return result
}

function isValidRepoRelativePath(value) {
  if (!value || value.includes("\\")) return false
  if (value.startsWith("/") || value.startsWith("file://")) return false
  if (/^[a-zA-Z]:/.test(value)) return false
  if (value.includes("..")) return false
  return true
}

function collectObjectStringValues(content, key) {
  const regex = new RegExp(`\\b${key}:\\s*"([^"]+)"`, "g")
  const values = []
  let match
  while ((match = regex.exec(content)) !== null) {
    values.push(match[1])
  }
  return values
}

function collectArrayStringValues(content, key) {
  const regex = new RegExp(`\\b${key}:\\s*\\[([\\s\\S]*?)\\]`, "g")
  const values = []
  let match
  while ((match = regex.exec(content)) !== null) {
    const strRegex = /"([^"]+)"/g
    let s
    while ((s = strRegex.exec(match[1])) !== null) {
      values.push(s[1])
    }
  }
  return values
}

function main() {
  const errors = []
  const registryFiles = listFiles(REGISTRY_DIR, (name) => name.endsWith(".ts") && name !== "index.ts")
  const manifestText = readFileIfExists(MANIFEST_FILE)

  if (!manifestText) {
    errors.push("缺少 src/dev/control-board/coverage-manifest.ts")
  }

  const activeIds = new Map()
  const deprecatedIds = new Map()
  const specimenRefCandidates = new Set()

  for (const file of registryFiles) {
    const rel = path.relative(ROOT, file).replaceAll("\\", "/")
    const content = fs.readFileSync(file, "utf8")
    const isDeprecatedFile = path.basename(file) === "deprecated.ts"

    for (const id of collectObjectStringValues(content, "id")) {
      const targetMap = isDeprecatedFile ? deprecatedIds : activeIds
      if (targetMap.has(id)) {
        errors.push(`重复标识 "${id}"：${targetMap.get(id)} 与 ${rel}`)
      } else {
        targetMap.set(id, rel)
      }
      if (!isDeprecatedFile) specimenRefCandidates.add(id)
    }

    for (const sourceFile of collectObjectStringValues(content, "sourceFile")) {
      if (!isValidRepoRelativePath(sourceFile)) {
        errors.push(`${rel} 中 sourceFile 不是合法相对路径："${sourceFile}"`)
      } else if (!fs.existsSync(path.join(ROOT, sourceFile))) {
        errors.push(`${rel} 中 sourceFile 不存在："${sourceFile}"`)
      }
    }

    for (const usage of collectArrayStringValues(content, "usedIn")) {
      if (!isValidRepoRelativePath(usage)) {
        errors.push(`${rel} 中 usedIn 不是合法相对路径："${usage}"`)
      } else if (!fs.existsSync(path.join(ROOT, usage))) {
        errors.push(`${rel} 中 usedIn 不存在："${usage}"`)
      }
    }
  }

  for (const [id, file] of activeIds) {
    if (deprecatedIds.has(id)) {
      errors.push(`禁止复用已退役标识 "${id}"（退役于 ${deprecatedIds.get(id)}，复用于 ${file}）`)
    }
  }

  // 检查 src/components/ui 下每个目录是否都已登记进 coverage-manifest.ts
  const manifestPaths = new Set(collectObjectStringValues(manifestText, "path"))
  if (fs.existsSync(UI_DIR)) {
    for (const entry of fs.readdirSync(UI_DIR, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue
      const uiRel = `src/components/ui/${entry.name}`
      if (!manifestPaths.has(uiRel)) {
        errors.push(`UI 目录未登记在 coverage-manifest.ts：${uiRel}`)
      }
    }
  }

  // 检查 manifest 引用的所有路径和样例 ID
  for (const p of manifestPaths) {
    if (!isValidRepoRelativePath(p)) {
      errors.push(`coverage-manifest.ts 中 path 不是合法相对路径："${p}"`)
    } else if (!fs.existsSync(path.join(ROOT, p))) {
      errors.push(`coverage-manifest.ts 中 path 不存在："${p}"`)
    }
  }

  for (const refId of collectArrayStringValues(manifestText, "specimenIds")) {
    if (!activeIds.has(refId)) {
      errors.push(`coverage-manifest.ts 引用了不存在的样例标识："${refId}"`)
    }
  }

  // 检查画板样例包装文件是否直接从产品目录引入（禁止在 src/dev/control-board/ 内放置业务仿制目录）
  const boardVueFiles = listFiles(BOARD_DIR, (name) => name.endsWith(".vue"))
  for (const file of boardVueFiles) {
    const rel = path.relative(ROOT, file).replaceAll("\\", "/")
    if (rel.includes("/samples/")) {
      const content = fs.readFileSync(file, "utf8")
      const importsProduct =
        content.includes("@/components/ui/") ||
        content.includes("@/components/jav-library/") ||
        content.includes("@/desktop-connection/") ||
        content.includes("@/desktop-player/") ||
        content.includes("@/lib/") ||
        content.includes("lucide-vue-next") ||
        content.includes("vue-sonner") ||
        content.includes("glass-") ||
        content.includes("font-curated") ||
        content.includes("var(--")
      if (!importsProduct) {
        errors.push(`样例文件 ${rel} 未引用任何产品实现或设计令牌，疑似副本实现`)
      }
    }
  }

  if (errors.length > 0) {
    console.error(`FAIL: control-board 静态审计发现 ${errors.length} 个问题：`)
    for (const err of errors) console.error(`  - ${err}`)
    process.exitCode = 1
    return
  }

  console.log(
    `OK: control-board audit passed (${activeIds.size} active specimens, ${deprecatedIds.size} deprecated, ${manifestPaths.size} manifest entries)`,
  )
}

main()
