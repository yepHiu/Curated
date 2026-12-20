import type { TagOrganizationService } from "./topic-service"
import type {
  AIActionPreviewDTO,
  AIActionRequestBody,
  AIToolApplyDTO,
  AIToolApplyRequestBody,
} from "@/api/types"

export interface AIService extends TagOrganizationService {
  runAction(name: string, body: AIActionRequestBody, signal?: AbortSignal): Promise<AIActionPreviewDTO>
  confirmTool(body: AIToolApplyRequestBody): Promise<AIToolApplyDTO>
}

/** AI 服务错误；code 对齐后端错误码（如 AI_PROVIDER_UNAVAILABLE / AI_ACTION_FAILED） */
export class AIServiceError extends Error {
  readonly code?: string

  constructor(message: string, code?: string) {
    super(message)
    this.name = "AIServiceError"
    this.code = code
  }
}
