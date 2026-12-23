export const MCP_WRITE_LIMIT_MAX = 999

export const MCP_ALL_PACKS = [
  "core.catalog",
  "core.curation",
  "discovery.wishlist",
  "media.subtitles",
  "media.visual",
  "books.library",
  "ops.control",
] as const

export type MCPCapabilityPack = (typeof MCP_ALL_PACKS)[number]

export function clampMCPWriteLimit(value: number): number {
  return Math.min(MCP_WRITE_LIMIT_MAX, Math.max(1, Math.trunc(value)))
}

export interface MCPToolSummary {
  name: string
  description: string
  permission: string
  pack?: string
  tier?: string
}

export type MCPPrivacyMode = "sanitized" | "minimal"

export interface MCPSettings {
  enabled: boolean
  readOnly: boolean
  writeEnabled: boolean
  actionsEnabled: boolean
  enabledPacks: string[]
  availablePacks: string[]
  maxWritesPerMinute: number
  maxWritesPerBatch: number
  privacy: MCPPrivacyMode
  hasToken: boolean
  tokenHint?: string
  tokenSetAt?: string
  issuedToken?: string
  lanEndpointUrl?: string
  serverName?: string // Older servers omit this field.
  endpointPath: string
  canManage: boolean
  tools: MCPToolSummary[]
}

export interface PatchMCPSettings {
  enabled?: boolean
  writeEnabled?: boolean
  actionsEnabled?: boolean
  enabledPacks?: string[]
  maxWritesPerMinute?: number
  maxWritesPerBatch?: number
  privacy?: MCPPrivacyMode
}

export type MCPSnapshotBatchStatus = "open" | "closed" | "reverted" | "partially_reverted"
export type MCPSnapshotEntryStatus = "applied" | "reverted"

export interface MCPSnapshotBatch {
  id: string
  sessionId?: string
  title: string
  source: string
  status: MCPSnapshotBatchStatus
  changeCount: number
  revertedCount: number
  createdAt: string
  updatedAt: string
  closedAt?: string
  revertedAt?: string
}

export interface MCPSnapshotEntry {
  id: number
  batchId: string
  seq: number
  toolName: string
  entityType: string
  entityId: string
  entityLabel: string
  action: "create" | "update"
  summary: string
  before: unknown
  after: unknown
  status: MCPSnapshotEntryStatus
  createdAt: string
  revertedAt?: string
}

export interface MCPSnapshotBatchList {
  items: MCPSnapshotBatch[]
  total: number
  limit: number
  offset: number
}

export interface MCPSnapshotBatchDetail {
  batch: MCPSnapshotBatch
  entries: MCPSnapshotEntry[]
}

export interface MCPSnapshotRevertRequest {
  mode?: "batch" | "to_before"
  force?: boolean
}

export interface MCPSnapshotConflict {
  entryId: number
  batchId: string
  entityType: string
  entityId: string
  entityLabel: string
  reason: string
}

export interface MCPSnapshotRevertResult {
  mode: string
  revertedCount: number
  skippedCount: number
  conflicts: MCPSnapshotConflict[]
}

export const defaultMCPSettings = (): MCPSettings => ({
  enabled: false,
  readOnly: false,
  writeEnabled: true,
  actionsEnabled: false,
  enabledPacks: [...MCP_ALL_PACKS],
  availablePacks: [...MCP_ALL_PACKS],
  maxWritesPerMinute: 60,
  maxWritesPerBatch: 200,
  privacy: "sanitized",
  hasToken: false,
  serverName: import.meta.env.DEV ? "curated-dev-mcp" : "Curated-mcp",
  endpointPath: "/api/mcp",
  canManage: true,
  tools: [],
})

export interface MCPService {
  getSettings(): Promise<MCPSettings>
  updateSettings(patch: PatchMCPSettings): Promise<MCPSettings>
  rotateToken(): Promise<MCPSettings>
  revokeToken(): Promise<MCPSettings>
  listSnapshots(limit?: number, offset?: number): Promise<MCPSnapshotBatchList>
  getSnapshotDetail(batchId: string): Promise<MCPSnapshotBatchDetail>
  revertSnapshotBatch(batchId: string, req?: MCPSnapshotRevertRequest): Promise<MCPSnapshotRevertResult>
  revertSnapshotEntry(entryId: number, force?: boolean): Promise<MCPSnapshotRevertResult>
}
