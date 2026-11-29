import { httpClient } from "@/api/http-client"
import type { MCPService } from "@/services/contracts/mcp-service"

export const webMCPService: MCPService = {
  getSettings: () => httpClient.get("/ai/mcp/settings"),
  updateSettings: (patch) => httpClient.patch("/ai/mcp/settings", patch),
  rotateToken: () => httpClient.post("/ai/mcp/token/rotate", {}),
  revokeToken: () => httpClient.delete("/ai/mcp/token"),
  listSnapshots: (limit = 20, offset = 0) =>
    httpClient.get(`/ai/mcp/snapshots?limit=${encodeURIComponent(String(limit))}&offset=${encodeURIComponent(String(offset))}`),
  getSnapshotDetail: (batchId) =>
    httpClient.get(`/ai/mcp/snapshots/${encodeURIComponent(batchId)}`),
  revertSnapshotBatch: (batchId, req = {}) =>
    httpClient.post(`/ai/mcp/snapshots/${encodeURIComponent(batchId)}/revert`, req),
  revertSnapshotEntry: (entryId, force = false) =>
    httpClient.post(`/ai/mcp/snapshots/entries/${encodeURIComponent(String(entryId))}/revert`, { force }),
}
