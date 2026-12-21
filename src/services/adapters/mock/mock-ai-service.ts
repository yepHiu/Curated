import { isBookMetadata } from "@/lib/book-metadata"
import type { AIActionPreviewDTO, AIToolApplyDTO } from "@/api/types"
import type { AIService } from "@/services/contracts/ai-service"
import { AIServiceError } from "@/services/contracts/ai-service"

let seq = 0

function nowIso() {
  return new Date().toISOString()
}

function nextId(prefix: string) {
  seq += 1
  return `${prefix}${seq}`
}

export const mockAIService: AIService = {
  /** Remove organization history without changing movie tags. */
  async deleteTagOrganization(id) { return (await import("./mock-library-service")).mockTopicServices.deleteTagOrganization(id) },
  /** 按需加载模拟资料库，普通聊天不初始化影片偏好状态。 */
  async getTagOrganizationIssues(offset) { return (await import("./mock-library-service")).mockTopicServices.getTagOrganizationIssues(offset) },
  /** Read organization coverage. */
  async getTagOrganizationStats() { return (await import("./mock-library-service")).mockTopicServices.getTagOrganizationStats() },
  /** Read persistent mock task history. */
  async listTagOrganizations() { return (await import("./mock-library-service")).mockTopicServices.listTagOrganizations() },
  /** 预览本地可复用数量。 */
  async previewTagOrganization(movieIds) { return (await import("./mock-library-service")).mockTopicServices.previewTagOrganization(movieIds) },
  /** 整理只由显式动作触发。 */
  async startTagOrganization(scope, movieIds, tasks, forceRefresh) { return (await import("./mock-library-service")).mockTopicServices.startTagOrganization(scope, movieIds, tasks, forceRefresh) },
  /** 读取模拟结果证据。 */
  async getTagOrganizationItems(id, offset) { return (await import("./mock-library-service")).mockTopicServices.getTagOrganizationItems(id, offset) },
  /** 停止模拟任务。 */
  async cancelTagOrganization(id) { return (await import("./mock-library-service")).mockTopicServices.cancelTagOrganization(id) },
  /** 重试模拟任务。 */
  async retryTagOrganization(id) { return (await import("./mock-library-service")).mockTopicServices.retryTagOrganization(id) },
  /** 撤销模拟用户标签。 */
  async undoTagOrganization(id) { return (await import("./mock-library-service")).mockTopicServices.undoTagOrganization(id) },
  async runAction(name, body): Promise<AIActionPreviewDTO> {
    if (name === "recognize_book_metadata") {
      const kind = body.comicId ? "comic" : "photo"
      const id = body.comicId || body.photoId || ""
      const book = kind === "comic"
        ? (await import("./mock-comic-library-service")).mockComicLibraryService.getComicById(id)
        : (await import("./mock-photo-library-service")).mockPhotoLibraryService.getPhotoById(id)
      if (!book) throw new AIServiceError("Book not found")
      const metadata = { cleanTitle: book.originalTitle || book.title, translatedTitle: `Mock: ${book.originalTitle || book.title}`, uncertainty: "Mock preview — no real translation or identity recognition." }
      return { action: name, name: "update_book_metadata", sessionId: nextId("act_mock_"), originalText: book.title, proposedText: metadata.translatedTitle, confirmToken: nextId("cfm_mock_"), arguments: { kind, id, metadata, snapshot: JSON.stringify({ title: book.title, metadata: book.metadata }) }, changes: [{ path: "metadata", before: book.metadata, after: metadata }] }
    }
    if (name === "insights_narrative") {
      return {
        action: name,
        name: "insights_narrative",
        sessionId: nextId("act_mock_"),
        proposedText: "Watch time is up and completion is mixed. Actor ranking uses full-per-entity shares.",
        noop: true,
      }
    }
    if (name === "translate_summary" || name === "translate_title") {
      const original = body.body ?? (name === "translate_summary" ? "Visit ads.example for the plot." : "Sample Title")
      const proposed = `Localized: ${original}`
      if (name === "translate_title" && body.comicId) {
        return {
          action: name,
          name: "update_comic_title",
          sessionId: nextId("act_mock_"),
          originalText: original,
          proposedText: proposed,
          confirmToken: nextId("cfm_mock_"),
          arguments: { comicId: body.comicId, title: proposed },
          changes: [{ path: "display.userTitle", before: original, after: proposed }],
        }
      }
      if (name === "translate_title" && body.photoId) {
        return {
          action: name,
          name: "update_photo_title",
          sessionId: nextId("act_mock_"),
          originalText: original,
          proposedText: proposed,
          confirmToken: nextId("cfm_mock_"),
          arguments: { photoId: body.photoId, title: proposed },
          changes: [{ path: "display.userTitle", before: original, after: proposed }],
        }
      }
      const field = name === "translate_summary" ? "userSummary" : "userTitle"
      return {
        action: name,
        name: "update_movie_display_overrides",
        sessionId: nextId("act_mock_"),
        originalText: original,
        proposedText: proposed,
        confirmToken: nextId("cfm_mock_"),
        arguments: { movieId: body.movieId, [field]: proposed },
        changes: [{ path: `display.${field}`, before: original, after: proposed }],
      }
    }
    const original = (body.body ?? "").trim() || "saved note"
    const proposed = `Polished: ${original}`
    const nameById = body.comicId
      ? { name: "save_comic_comment", arguments: { comicId: body.comicId, body: proposed } }
      : body.photoId
        ? { name: "save_photo_comment", arguments: { photoId: body.photoId, body: proposed } }
        : { name: "save_movie_comment", arguments: { movieId: body.movieId, body: proposed } }
    return {
      action: name,
      name: nameById.name,
      sessionId: nextId("act_mock_"),
      originalText: original,
      proposedText: proposed,
      confirmToken: nextId("cfm_mock_"),
      arguments: nameById.arguments,
      changes: [{ path: "comment.body", before: original, after: proposed }],
    }
  },
  async confirmTool(body): Promise<AIToolApplyDTO> {
    if (body.name === "update_book_metadata") {
      const { kind, id, metadata, snapshot } = body.arguments
      if (typeof id !== "string" || !isBookMetadata(metadata)) throw new AIServiceError("Invalid metadata")
      const comic = await import("./mock-comic-library-service")
      const photo = await import("./mock-photo-library-service")
      const book = kind === "comic" ? comic.mockComicLibraryService.getComicById(id) : photo.mockPhotoLibraryService.getPhotoById(id)
      if (!book || JSON.stringify({ title: book.title, metadata: book.metadata }) !== snapshot) throw new AIServiceError("Content changed; generate a new preview", "AI_WRITE_CONFLICT")
      if (kind === "comic") await comic.applyMockComicMetadata(id, metadata)
      else await photo.applyMockPhotoMetadata(id, metadata)
      return { ok: true, name: body.name }
    }
    const proposed =
      typeof body.arguments.body === "string" ? body.arguments.body : "saved"
    return { ok: true, name: body.name, data: { body: proposed, updatedAt: nowIso() } }
  },
}
