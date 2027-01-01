import { httpClient } from "./http-client"

export type TransferRequest =
  | { action: "preview" | "start"; sourceId: string; targetId: string; merge: boolean; token?: string }
  | { action: "status"; jobId?: string }
  | { action: "pause" | "resume" | "cancel" | "review"; jobId: string }
  | { action: "clean"; jobId: string; token: string; confirm: true }

export interface TransferReport {
  id: string
  sourceId: string
  targetId: string
  source: string
  target: string
  merge: boolean
  state: "preview" | "running" | "paused" | "cancelled" | "partial" | "completed" | "reviewed"
  phase: string
  token?: string
  backup?: string
  current?: string
  problem?: string
  total: number
  free: number
  bytes: number
  copied: number
  movies: number
  videos: number
  assets: number
  done: number
  failed: number
  eligible: number
  retained: number
  cleaned: number
  cleanBytes: number
  originals?: string[]
  processed: number
  planned: number
  operation: string
  issues: { code: string; reason: string; path: string }[]
}

/** 校验本机任务响应，缺失清理凭据时绝不启用删除控件。 */
function isReport(row: unknown): row is TransferReport {
  if (!row || typeof row !== "object") return false
  const v = row as Record<string, unknown>
  return (
    ["id", "state", "phase", "source", "target", "sourceId", "targetId"].every(
      // 路径和任务标识都必须由服务端返回。
      (key) => typeof v[key] === "string",
    ) &&
    [
      "total",
      "free",
      "bytes",
      "copied",
      "movies",
      "videos",
      "assets",
      "done",
      "failed",
      "eligible",
      "retained",
      "cleaned",
      "cleanBytes",
    ].every(
      // 所有进度及容量值必须非负。
      (key) => typeof v[key] === "number" && Number.isFinite(v[key]) && v[key] >= 0,
    ) &&
    Array.isArray(v.issues) &&
    v.issues.every(
      // 仅展示完整的异常说明。
      (item) =>
        item &&
        typeof item.reason === "string" &&
        typeof item.code === "string" &&
        typeof item.path === "string",
    ) &&
    typeof v.merge === "boolean" &&
    (v.token === undefined || typeof v.token === "string") &&
    typeof v.processed === "number" &&
    typeof v.planned === "number" &&
    typeof v.operation === "string" &&
    (v.originals === undefined ||
      (Array.isArray(v.originals) &&
        v.originals.every(
          // 清理列表不得混入客户端无法展示的路径。
          (path) => typeof path === "string" && path.length > 0,
        )))
  )
}

/** 预览和启动需遍历目录，允许大资料库完成检查后再返回。 */
export async function movieTransfer(request: TransferRequest): Promise<TransferReport[]> {
  const data = await httpClient.post<unknown>(
    "/library/transfers",
    request,
    undefined,
    ["preview", "start"].includes(request.action) ? { timeoutMs: 0 } : undefined,
  )
  if (!Array.isArray(data) || !data.every(isReport)) throw new Error("Invalid movie transfer response")
  return data
}
