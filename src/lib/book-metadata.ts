import type { BookMetadata } from "@/api/types"
import type { TagCountEntry } from "@/lib/library-stats"

export const bookCreditRoles = ["authors", "circles", "models", "photographers"] as const

/** Confirmed credits participate in tag browsing without copying them into editable tags. */
export function bookMetadataTags(metadata?: BookMetadata): string[] {
  return [...new Set(bookCreditRoles.flatMap(role => metadata?.[role]?.map(credit => credit.name) ?? []))]
}

export function bookMetadataSearchText(metadata?: BookMetadata): string {
  if (!metadata) return ""
  return [metadata.cleanTitle, metadata.translatedTitle, ...bookCreditRoles.flatMap(role => metadata[role]?.map(item => item.name) ?? [])].filter(Boolean).join(" ")
}

export function isBookMetadata(value: unknown): value is BookMetadata {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false
  const m = value as Record<string, unknown>
  if (typeof m.cleanTitle !== "string" || typeof m.translatedTitle !== "string") return false
  if (m.uncertainty !== undefined && typeof m.uncertainty !== "string") return false
  return bookCreditRoles.every(role => m[role] === undefined || (Array.isArray(m[role]) && m[role].every(item => item && typeof item === "object" && typeof item.name === "string" && typeof item.evidence === "string")))
}

/** 卡片与筛选菜单只展示已确认的作者或模特名及个人标签。 */
export function bookDisplayTags(book: { metadata?: BookMetadata; tags: string[] }, role: "authors" | "models") {
  const tags = new Set<string>()
  for (const credit of book.metadata?.[role] ?? []) tags.add(credit.name)
  for (const tag of book.tags) tags.add(tag)
  return [...tags]
}

/** 按全库册数排序，精确标签保留大小写，同一本书的同名标签只统计一次。 */
export function bookTagCounts(
  books: readonly { metadata?: BookMetadata; tags: string[] }[],
  role: "authors" | "models",
): TagCountEntry[] {
  const counts = new Map<string, number>()
  for (const book of books) {
    for (const tag of bookDisplayTags(book, role)) {
      if (tag.trim()) counts.set(tag, (counts.get(tag) ?? 0) + 1)
    }
  }
  return Array.from(counts, /* 将标签与册数交给菜单一起显示。 */ ([tag, count]) => ({ tag, count }))
    .sort(/* 同册数时保持名称顺序。 */ (a, b) => b.count - a.count || a.tag.localeCompare(b.tag))
}
