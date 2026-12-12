import type { TaskDTO } from "@/api/types"
import { resolveApiBaseUrl } from "@/api/http-client"

type BackendEventsEnv = Pick<ImportMetaEnv, "VITE_API_BASE_URL" | "VITE_USE_WEB_API"> & {
  DEV?: boolean
}

export interface BackendEventSubscription {
  close(): void
}

export interface SubscribeBackendEventsOptions {
  onTaskUpdated?: (task: TaskDTO) => void
  onResync?: () => void
  onOpen?: () => void
  onError?: (event: Event) => void
}

interface BackendTaskEventPayload {
  resync?: boolean
  type?: string
  task?: TaskDTO
}

export function resolveBackendEventsUrl(
  env: BackendEventsEnv = import.meta.env,
  origin = window.location.origin,
): string {
  const apiBaseUrl = resolveApiBaseUrl(env, origin)
  return new URL(`${apiBaseUrl.replace(/\/$/, "")}/events`, origin).href
}

export function subscribeBackendEvents(
  options: SubscribeBackendEventsOptions,
): BackendEventSubscription {
  if (typeof EventSource === "undefined") {
    return { close() {} }
  }

  const source = new EventSource(resolveBackendEventsUrl(), {
    withCredentials: true,
  })

  source.onopen = () => {
    options.onOpen?.()
  }
  source.onerror = (event) => {
    options.onError?.(event)
  }
  source.addEventListener("task.updated", (event) => {
    // 缓冲区丢弃旧事件时补查，仍交付最新任务。
    const payload = parseTaskUpdatedEvent((event as MessageEvent<string>).data)
    if (payload?.resync === true) options.onResync?.()
    const task = payload?.task
    if (task) {
      if (task.type === "ai.organize-tags") window.dispatchEvent(new Event("curated:tag-organization-updated"))
      options.onTaskUpdated?.(task)
    }
  })

  return {
    close() {
      source.close()
    },
  }
}

/** 保留补查标记并忽略无效事件。 */
function parseTaskUpdatedEvent(data: string): BackendTaskEventPayload | null {
  try {
    const payload = JSON.parse(data) as BackendTaskEventPayload
    if (payload.type !== "task.updated" || !payload.task?.taskId) {
      return null
    }
    return payload
  } catch {
    return null
  }
}
