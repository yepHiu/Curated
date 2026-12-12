import type { TaskDTO } from "@/api/types"

/** 仅信任成功且计数齐全的终态。缺失计数、部分失败和旧 Server 都保留刷新路径。 */
export function isUnchangedMovieScan(task: TaskDTO): boolean {
  const meta = task.metadata
  return task.type === "scan.library" && task.status === "completed" &&
    meta?.scanImported === 0 && meta.scanUpdated === 0 &&
    typeof meta.scanTotal === "number" && meta.scanProcessed === meta.scanTotal &&
    meta.scanSkipped === meta.scanTotal
}
