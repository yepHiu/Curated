import { HttpClientError, httpClient, resolveApiBaseUrl } from "./http-client"

export interface PortableRoot { key: string; path: string; files: number }
export interface PortableSummary {
  id: string
  created: string
  roots: PortableRoot[]
  movies: number
  parts: number
  mediaBytes: number
  extraFiles: number
  extraExamples: string[] | null
  extraBytes: number
  missing: number
  missingExamples: string[] | null
  package?: string
}
export interface MigrationReport { available: number; deferred: number; missing: number; conflicts: number; problems: string[] }
export interface PortableResult {
  library?: PortableSummary
  report?: MigrationReport
  state?: { active: string; pending?: string; prepared?: string; previous?: string; failure?: string }
  receipt?: { created: string; roots: PortableRoot[]; bindings: Record<string, string>; report: MigrationReport }
  prepared?: { created: string; report: MigrationReport }
  database?: string
  movies: number
  suggestions?: Record<string, string>
  candidate?: string
}
export type MigrationAction = "inventory" | "export" | "inspect" | "check" | "prepare" | "activate" | "cancel" | "rollback" | "reconnect"
const resource = "/maintenance/migration"
export interface PortableProgress { phase: string; completed: number; total: number }
interface Job { id: string; action: MigrationAction; done: boolean; error?: string; result?: PortableResult; progress: PortableProgress }
type Observer = (action: MigrationAction, value: PortableProgress) => void
const backgroundActions = new Set<MigrationAction>(["inventory", "check", "export", "prepare", "reconnect"])
const sessionKey = () => "curated-migration-job:" + resolveApiBaseUrl(import.meta.env)

async function waitForJob(id: string, signal?: AbortSignal, notify?: Observer): Promise<PortableResult> {
  while (!signal?.aborted) {
    const job = await httpClient.get<Job>(resource + "/jobs/" + encodeURIComponent(id), undefined, signal)
    notify?.(job.action, job.progress)
    if (job.done) {
      try { if (sessionStorage.getItem(sessionKey()) === id) sessionStorage.removeItem(sessionKey()) } catch { /* Storage is optional. */ }
      if (job.error || !job.result) throw new Error(job.error ?? "Migration returned no result")
      return job.result
    }
    await new Promise(resolve => setTimeout(resolve, 400))
  }
  throw new DOMException("Aborted", "AbortError")
}

export const portableLibrary = {
  status: () => httpClient.get<PortableResult>(resource),
  async resume(signal?: AbortSignal, notify?: Observer) {
    let id: string | null = null
    try { id = sessionStorage.getItem(sessionKey()) } catch { /* Storage is optional. */ }
    if (!id) return undefined
    try { return await waitForJob(id, signal, notify) } catch (error) {
      if (error instanceof HttpClientError && error.status === 404) {
        try { sessionStorage.removeItem(sessionKey()) } catch { /* Storage is optional. */ }
        return undefined
      }
      throw error
    }
  },
  async run(action: MigrationAction, request: object, signal?: AbortSignal, notify?: Observer) {
    if (!backgroundActions.has(action)) return httpClient.post<PortableResult>(resource + "/" + action, request, signal)
    const job = await httpClient.post<Job>(resource + "/" + action + "?async=1", request, signal)
    if (["export", "prepare", "reconnect"].includes(action)) {
      try { sessionStorage.setItem(sessionKey(), job.id) } catch { /* Polling still works. */ }
    }
    return waitForJob(job.id, signal, notify)
  },
}
