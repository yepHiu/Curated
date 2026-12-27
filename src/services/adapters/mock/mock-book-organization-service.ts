import { randomUuid } from "@/lib/random-uuid"
import type { BookMetadata } from "@/api/types"
import type {
  BookKind,
  BookOrganizationIssue,
  BookOrganizationJob,
  BookOrganizationItem,
  BookOrganizationService,
  BookOrganizationStats,
  BookOrganizationRequest,
} from "@/services/contracts/book-organization-service"
import { useAIPermissions } from "@/lib/ai-permissions"
import { mockComicLibraryService, applyMockComicMetadata } from "./mock-comic-library-service"
import { mockPhotoLibraryService, applyMockPhotoMetadata } from "./mock-photo-library-service"

const key = "curated-mock-book-organization-v1"
type Record = { job: BookOrganizationJob; request: BookOrganizationRequest; items: BookOrganizationItem[] }
function read(): Record[] { try { return JSON.parse(localStorage.getItem(key) ?? "[]") } catch { return [] } }
function save(records: Record[]) { localStorage.setItem(key, JSON.stringify(records)) }
function permitted() { if (!useAIPermissions().writeEnabled.value) throw new Error("AI_READ_ONLY") }
function bookState(kind: BookKind, id: string): BookOrganizationItem["before"] {
  const book = kind === "comic" ? mockComicLibraryService.getComicById(id) : mockPhotoLibraryService.getPhotoById(id)
  if (!book) throw new Error("BOOK_NOT_FOUND")
  return { title: book.title, originalTitle: book.originalTitle || book.title, sourceFileName: book.sourceFileName, metadata: book.metadata }
}
function allBooks(kind: BookKind) {
  return kind === "comic" ? mockComicLibraryService.comics.value : mockPhotoLibraryService.photos.value
}
function hasStructuredMetadata(metadata?: BookMetadata): boolean {
  if (!metadata) return false
  return Boolean(
    metadata.cleanTitle?.trim()
    || metadata.translatedTitle?.trim()
    || metadata.authors?.length
    || metadata.circles?.length
    || metadata.models?.length
    || metadata.photographers?.length
    || metadata.uncertainty?.trim(),
  )
}
type CoverageEntry = { bookId: string; title: string; status: "organized" | "unorganized" | "issues"; reason: string }
function computeCoverage(kind: BookKind, records = read()): CoverageEntry[] {
  const relevant = records
    .filter(r => r.job.kind === kind)
    .sort((a, b) => b.job.updatedAt.localeCompare(a.job.updatedAt) || b.job.createdAt.localeCompare(a.job.createdAt) || b.job.id.localeCompare(a.job.id))
  return allBooks(kind).map(book => {
    if (hasStructuredMetadata(book.metadata)) {
      return { bookId: book.id, title: book.title, status: "organized", reason: "" }
    }
    const latest = relevant.map(r => r.items.find(i => i.bookId === book.id)).find(Boolean)
    if (latest && (latest.status === "failed" || latest.status === "conflict")) {
      return { bookId: book.id, title: book.title, status: "issues", reason: latest.reason }
    }
    return { bookId: book.id, title: book.title, status: "unorganized", reason: "" }
  })
}
function recount(record: Record) {
  const { job, items } = record
  job.processed = items.filter(i => i.status !== "pending").length
  job.pendingReview = items.filter(i => i.status === "ready").length
  job.applied = items.filter(i => i.status === "applied").length
  job.failed = items.filter(i => ["failed", "conflict"].includes(i.status)).length
  job.status = job.pendingReview ? "needs_confirmation" : job.failed ? "partial_failed" : "completed"
  job.stage = job.pendingReview ? "reviewing" : "done"
  job.updatedAt = new Date().toISOString()
}
async function simulateAndApply(record: Record) {
  for (const item of record.items.filter(i => ["pending", "failed", "conflict"].includes(i.status))) {
    item.revision++; item.reason = ""
    try {
      item.before = bookState(record.job.kind, item.bookId)
      item.metadata = { cleanTitle: item.before.originalTitle, translatedTitle: `Mock: ${item.before.originalTitle}`, uncertainty: "Mock — no real translation or identity recognition." }
      if (record.job.kind === "comic") await applyMockComicMetadata(item.bookId, item.metadata)
      else await applyMockPhotoMetadata(item.bookId, item.metadata)
      item.status = "applied"
    } catch { item.status = "failed"; item.reason = "BOOK_RECOGNITION_FAILED" }
  }
  recount(record)
}
export function listMockBookOrganizations() { return read().map(record => record.job) }
export const mockBookOrganizationService: BookOrganizationService = {
  async stats(kind): Promise<BookOrganizationStats> {
    const entries = computeCoverage(kind)
    return {
      total: entries.length,
      organized: entries.filter(e => e.status === "organized").length,
      unorganized: entries.filter(e => e.status === "unorganized").length,
      needsAttention: entries.filter(e => e.status === "issues").length,
    }
  },
  async list(kind) {
    return read()
      .filter(r => r.job.kind === kind)
      .map(r => r.job)
      .sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id.localeCompare(a.id))
      .slice(0, 50)
  },
  async issues(kind, offset = 0): Promise<BookOrganizationIssue[]> {
    return computeCoverage(kind)
      .filter(e => e.status === "issues")
      .slice(offset, offset + 25)
      .map(({ bookId, title, reason }) => ({ bookId, title, reason }))
  },
  async start(request) {
    permitted()
    const records = read(), existing = records.find(r => r.request.requestId === request.requestId)
    if (existing) {
      if (existing.request.kind !== request.kind || existing.request.locale !== request.locale) throw new Error("AI_WRITE_CONFLICT")
      return existing.job
    }
    const scope = request.scope ?? "selected"
    let bookIds: string[]
    if (scope === "unorganized" || scope === "issues" || scope === "all") {
      if (request.bookIds?.length) throw new Error("BAD_REQUEST")
      if (records.some(r => r.job.kind === request.kind && ["queued", "running"].includes(r.job.status))) throw new Error("AI_ORGANIZATION_ACTIVE")
      bookIds = computeCoverage(request.kind, records)
        .filter(e => scope === "all" || e.status === scope)
        .map(e => e.bookId)
      if (!bookIds.length) throw new Error("BOOK_ORGANIZATION_NO_BOOKS")
    } else {
      bookIds = request.bookIds ?? []
      if (!bookIds.length || bookIds.length > 600 || new Set(bookIds).size !== bookIds.length) throw new Error("BAD_REQUEST")
    }
    const now = new Date().toISOString()
    const job: BookOrganizationJob = { id: randomUuid(), kind: request.kind, locale: request.locale, status: "queued", stage: "queued", total: bookIds.length, processed: 0, pendingReview: 0, applied: 0, failed: 0, createdAt: now, updatedAt: now }
    const record: Record = { job, request: { ...request, scope }, items: bookIds.map(bookId => { const before = bookState(request.kind, bookId); return { bookId, title: before.title, before, metadata: { cleanTitle: "", translatedTitle: "" }, status: "pending", revision: 0, reason: "" } }) }
    // Mock resolves and applies immediately; reads never generate work.
    await simulateAndApply(record); records.push(record); save(records)
    return job
  },
  async items(id, offset = 0) { const record = read().find(r => r.job.id === id); if (!record) throw new Error("TASK_NOT_FOUND"); return record.items.slice(offset, offset + 25) },
  async control(id, operation) {
    permitted()
    const records = read(), record = records.find(r => r.job.id === id)
    if (!record) throw new Error("TASK_NOT_FOUND")
    if (operation === "cancel") { if (!["queued", "running"].includes(record.job.status)) throw new Error("AI_WRITE_CONFLICT"); record.job.status = "cancelled" }
    else { if (["queued", "running", "completed"].includes(record.job.status)) throw new Error("AI_WRITE_CONFLICT"); await simulateAndApply(record) }
    save(records)
  },
  async review(id, review) {
    permitted()
    const records = read(), record = records.find(r => r.job.id === id), item = record?.items.find(i => i.bookId === review.bookId)
    if (!record || !item) throw new Error("TASK_NOT_FOUND")
    if (item.revision !== review.revision) throw new Error("AI_WRITE_CONFLICT")
    if (item.status === (review.decision === "apply" ? "applied" : "discarded")) return
    if (item.status !== "ready") throw new Error("AI_WRITE_CONFLICT")
    if (review.decision === "discard") item.status = "discarded"
    else {
      if (JSON.stringify(bookState(record.job.kind, item.bookId)) !== JSON.stringify(item.before)) {
        item.status = "conflict"; item.reason = "AI_WRITE_CONFLICT"; recount(record); save(records); throw new Error("AI_WRITE_CONFLICT")
      }
      if (record.job.kind === "comic") await applyMockComicMetadata(item.bookId, item.metadata)
      else await applyMockPhotoMetadata(item.bookId, item.metadata)
      item.status = "applied"
    }
    recount(record); save(records)
  },
}
