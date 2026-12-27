import { useI18n } from "vue-i18n"
import type { MCPSnapshotEntry } from "@/services/contracts/mcp-service"

const prefix = "aiSettings.mcp.snapshots."
const typeKeys = new Map([
  ["movie_user_prefs", "movie"], ["movie_comment", "movieNote"], ["topic", "topic"],
  ["saved_view", "view"], ["comic_book", "comic"], ["comic_comment", "comicNote"],
  ["photo_book", "photo"], ["photo_comment", "photoNote"], ["actor_profile_data", "actor"],
  ["curated_frame", "frame"], ["wishlist_item", "wishlist"], ["recommendation_feedback", "feedback"],
])

const viewFields = new Map([
  ["playState", "savedViewPlayState"], ["sort", "savedViewSort"], ["resolution", "savedViewResolution"],
  ["addedWithinDays", "savedViewAddedWindow"], ["year", "savedViewYear"], ["runtime", "savedViewRuntime"],
  ["catalog", "savedViewCatalog"], ["actor", "savedViewActor"], ["studio", "savedViewStudio"], ["tag", "savedViewTag"],
])
const viewValues = new Map([
  ["playState", "savedViewPlay"], ["sort", "savedViewSortValue"],
  ["runtime", "savedViewRuntimeValue"], ["catalog", "savedViewCatalogValue"],
])

interface FieldChange {
  key: string
  before: unknown
  after: unknown
}

/** 数组按完整字段比较，保留标签及外链的顺序。 */
function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
}

/** 展开嵌套筛选条件和元数据，兼顾新增、移除和旧版非对象快照。 */
function changes(before: unknown, after: unknown, path = ""): FieldChange[] {
  if (before === after) return []
  if ((isRecord(before) || before == null) && (isRecord(after) || after == null)) {
    const left = before ?? {}
    const right = after ?? {}
    const rows: FieldChange[] = []
    for (const key of new Set([...Object.keys(left), ...Object.keys(right)])) {
      rows.push(...changes(left[key], right[key], path ? path + "." + key : key))
    }
    if (rows.length || (isRecord(before) && isRecord(after))) return rows
  }
  if (Array.isArray(before) && Array.isArray(after) && JSON.stringify(before) === JSON.stringify(after)) return []
  return [{ key: path || "value", before, after }]
}

/** 为摘要、详情和整批搜索生成一致的本地化内容。 */
export function useSnapshotChanges() {
  const { t, te } = useI18n()

  /** 优先使用资料库已有的筛选字段名，未知字段保留原始路径。 */
  function fieldName(path: string) {
    const key = path.replace(/^filters[.]/, "")
    const viewField = viewFields.get(key)
    if (viewField) return t("library." + viewField)
    const label = prefix + "fields." + (path === "filters.userRating" ? "minimumRating" : key)
    return te(label) ? t(label) : path
  }

  /** 视图枚举与资料库使用同样的文案，保留未知值及空值的区别。 */
  function displayValue(path: string, value: unknown): string {
    if (value == null) return "—"
    if (typeof value === "boolean") return t(prefix + (value ? "yes" : "no"))
    if (typeof value !== "string") return JSON.stringify(value)
    const group = viewValues.get(path.replace(/^filters[.]/, ""))
    const label = "library." + group + "." + value
    return group && te(label) ? t(label) : value || '""'
  }

  /** 保留条目身份与原始序号，同一对象的多次写入分别展示。 */
  function describe(entry: MCPSnapshotEntry) {
    const kind = typeKeys.get(entry.entityType)
    const type = kind ? t(prefix + "types." + kind) : entry.entityType
    const name = entry.entityLabel || entry.entityId
    const title = kind ? t(prefix + entry.action, { name }) : entry.summary || name
    const terms = [entry.seq, entry.entityType, entry.entityId, entry.summary, entry.toolName, name, type, title]
    const rows = changes(entry.before, entry.after).map((field) => {
      // 只对实际变化的字段生成展示值，搜索也不会命中未变的字段。
      const label = fieldName(field.key)
      const before = displayValue(field.key, field.before)
      const after = displayValue(field.key, field.after)
      terms.push(field.key, label, before, after)
      if (typeof field.before === "string" && field.before !== before) terms.push(field.before)
      if (typeof field.after === "string" && field.after !== after) terms.push(field.after)
      return { key: field.key, label, before, after }
    })
    const labels = new Set<string>()
    for (const row of rows) {
      if (row.key !== "id" && row.key !== "filters.schemaVersion" && row.key !== "exists") labels.add(row.label)
    }
    const summary = kind ? [...labels].join(" · ") || entry.summary : name
    return { entry, title, type, summary, rows, search: terms.join("\n").toLowerCase() }
  }

  return { describe }
}
