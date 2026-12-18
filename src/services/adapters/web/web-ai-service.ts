import { webTagOrganization } from "./web-topic-service"
import { resolveApiBaseUrl } from "@/api/http-client"
import type { AIService } from "@/services/contracts/ai-service"
import { AIServiceError } from "@/services/contracts/ai-service"

function requestDeadline(parent: AbortSignal | undefined, milliseconds: number) {
  const controller = new AbortController()
  let timedOut = false
  const timer = setTimeout(() => { timedOut = true; controller.abort() }, milliseconds)
  const abort = () => controller.abort()
  if (parent?.aborted) abort()
  else parent?.addEventListener("abort", abort, { once: true })
  return {
    signal: controller.signal,
    check(error: unknown): never {
      if (timedOut) throw new AIServiceError("AI request timed out. Please try again.", "AI_TIMEOUT")
      throw error
    },
    dispose() { clearTimeout(timer); parent?.removeEventListener("abort", abort) },
  }
}

async function postJSON<T>(path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  const deadline = requestDeadline(signal, 120_000)
  try {
    return await fetchJSON<T>(path, body, deadline.signal)
  } catch (err) {
    return deadline.check(err)
  } finally {
    deadline.dispose()
  }
}

async function fetchJSON<T>(path: string, body: unknown, signal: AbortSignal): Promise<T> {
  const base = resolveApiBaseUrl(import.meta.env)
  let resp: Response
  try {
    resp = await fetch(`${base}${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      credentials: "include",
      body: JSON.stringify(body),
      signal,
    })
  } catch (err) {
    throw new AIServiceError((err as Error).message ?? "network error")
  }
  const text = await resp.text()
  let parsed: unknown
  if (text.trim()) {
    try {
      parsed = JSON.parse(text) as unknown
    } catch {
      parsed = undefined
    }
  }
  if (!resp.ok) {
    const apiErr = parsed as { code?: string; message?: string } | undefined
    throw new AIServiceError(apiErr?.message || `HTTP ${resp.status}`, apiErr?.code)
  }
  return parsed as T
}

export const webAIService: AIService = {
  ...webTagOrganization,
  runAction: (name, body, signal) => postJSON(`/ai/actions/${encodeURIComponent(name)}`, body, signal),
  confirmTool: (body) => postJSON("/ai/confirm", body),
}
