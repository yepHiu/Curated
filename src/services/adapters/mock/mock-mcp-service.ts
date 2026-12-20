import {
  clampMCPWriteLimit,
  defaultMCPSettings,
  type MCPService,
  type MCPSettings,
  type MCPSnapshotBatchDetail,
  type MCPSnapshotBatchList,
  type MCPToolSummary,
} from "@/services/contracts/mcp-service"

const STORAGE_KEY = "curated-mcp-settings-mock-v1"

const MOCK_READ_TOOLS: MCPToolSummary[] = [
  { name: "get_library_overview", description: "Read-only library capacity overview.", permission: "read" },
  { name: "search_movies", description: "Search movies in the local library.", permission: "read" },
  { name: "list_metadata_gaps", description: "Find missing covers and summaries in the catalog.", permission: "read" },
  { name: "get_movie_detail", description: "Get metadata, note, and playback progress for one movie.", permission: "read" },
  { name: "list_actors", description: "List library actors and movie counts.", permission: "read" },
  { name: "get_actor_profile", description: "Get actor aliases, summary, and tags.", permission: "read" },
  { name: "get_insights_overview", description: "Personal watch overview statistics.", permission: "read" },
  { name: "get_insights_breakdown", description: "Watch breakdown by actor, studio, or tag.", permission: "read" },
  { name: "list_resume_candidates", description: "Find unfinished parts within a remaining time budget.", permission: "read" },
  { name: "get_watch_history", description: "Recent playback history rows.", permission: "read" },
  { name: "search_curated_frames", description: "Search curated stills by query, actor, or tag.", permission: "read" },
  { name: "get_curated_frames_stats", description: "Total curated frame count.", permission: "read" },
  { name: "run_saved_view", description: "Execute a saved library view with its filters and ordering.", permission: "read" },
  { name: "list_saved_views", description: "List saved library filter views.", permission: "read" },
  { name: "search_wishlist", description: "Search wishlist items by status and query.", permission: "read" },
  { name: "get_topic_organization_status", description: "Read topic coverage and outstanding issue codes.", permission: "read" },
  { name: "preview_movie_topic_changes", description: "Preview movie topic membership changes without writing.", permission: "read" },
  { name: "list_topics", description: "List curated topics and movie counts.", permission: "read" },
  { name: "list_recent_tasks", description: "List recent finished background tasks.", permission: "read" },
  { name: "get_task_status", description: "Look up a background task status.", permission: "read" },
  { name: "resolve_entities", description: "Resolve movie or actor references.", permission: "read" },
]

const MOCK_WRITE_TOOLS: MCPToolSummary[] = [
  { name: "mcp_begin_change_batch", description: "Start a named snapshot change batch.", permission: "snapshot-write" },
  { name: "mcp_end_change_batch", description: "Close the active snapshot change batch.", permission: "snapshot-write" },
  { name: "mcp_update_movie_user_data", description: "Update movie favorite, rating, overrides, and user tags.", permission: "snapshot-write" },
  { name: "mcp_set_movie_comment", description: "Set or clear a movie note.", permission: "snapshot-write" },
  { name: "mcp_upsert_topic", description: "Create or update a library topic.", permission: "snapshot-write" },
  { name: "mcp_update_movie_topics", description: "Assign or remove topics on a movie.", permission: "snapshot-write" },
  { name: "mcp_create_saved_view", description: "Create a saved library filter view.", permission: "snapshot-write" },
  { name: "mcp_update_saved_view", description: "Update a saved library filter view.", permission: "snapshot-write" },
  { name: "mcp_update_comic_metadata", description: "Update comic display title and metadata.", permission: "snapshot-write" },
  { name: "mcp_set_comic_comment", description: "Set or clear a comic note.", permission: "snapshot-write" },
  { name: "mcp_update_photo_metadata", description: "Update photo book display title and metadata.", permission: "snapshot-write" },
  { name: "mcp_set_photo_comment", description: "Set or clear a photo book note.", permission: "snapshot-write" },
  { name: "mcp_update_actor_data", description: "Update actor user tags and external links.", permission: "snapshot-write" },
]

interface StoredMockMCP {
  enabled: boolean
  writeEnabled: boolean
  maxWritesPerMinute: number
  maxWritesPerBatch: number
  privacy: "sanitized" | "minimal"
  hasToken: boolean
  tokenHint?: string
  tokenSetAt?: string
}

function readStored(): StoredMockMCP {
  try {
    const raw = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "{}")
    return {
      enabled: Boolean(raw.enabled),
      writeEnabled: typeof raw.writeEnabled === "boolean" ? raw.writeEnabled : defaultMCPSettings().writeEnabled,
      maxWritesPerMinute: Number.isFinite(raw.maxWritesPerMinute) ? clampMCPWriteLimit(raw.maxWritesPerMinute) : 60,
      maxWritesPerBatch: Number.isFinite(raw.maxWritesPerBatch) ? clampMCPWriteLimit(raw.maxWritesPerBatch) : 200,
      privacy: raw.privacy === "minimal" ? "minimal" : "sanitized",
      hasToken: Boolean(raw.hasToken),
      tokenHint: typeof raw.tokenHint === "string" ? raw.tokenHint : undefined,
      tokenSetAt: typeof raw.tokenSetAt === "string" ? raw.tokenSetAt : undefined,
    }
  } catch {
    return {
      enabled: false,
      writeEnabled: defaultMCPSettings().writeEnabled,
      maxWritesPerMinute: 60,
      maxWritesPerBatch: 200,
      privacy: "sanitized",
      hasToken: false,
    }
  }
}

function writeStored(next: StoredMockMCP): void {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
}

function mintMockToken(): { token: string; hint: string; setAt: string } {
  const rand = Math.random().toString(16).slice(2).padEnd(12, "0") + Date.now().toString(16)
  const token = `cmcp_mock_${rand}`
  return {
    token,
    hint: `cmcp_••••${token.slice(-4)}`,
    setAt: new Date().toISOString(),
  }
}

function toDTO(stored: StoredMockMCP, issuedToken?: string): MCPSettings {
  const allowWrite = stored.enabled && stored.writeEnabled
  return {
    ...defaultMCPSettings(),
    enabled: stored.enabled,
    readOnly: !stored.writeEnabled,
    writeEnabled: stored.writeEnabled,
    maxWritesPerMinute: stored.maxWritesPerMinute,
    maxWritesPerBatch: stored.maxWritesPerBatch,
    privacy: stored.privacy,
    hasToken: stored.hasToken,
    tokenHint: stored.tokenHint,
    tokenSetAt: stored.tokenSetAt,
    issuedToken,
    tools: allowWrite ? [...MOCK_READ_TOOLS, ...MOCK_WRITE_TOOLS] : MOCK_READ_TOOLS,
  }
}

const mockBatches: MCPSnapshotBatchDetail[] = []

export const mockMCPService: MCPService = {
  async getSettings() {
    return toDTO(readStored())
  },
  async updateSettings(patch) {
    const current = readStored()
    const next: StoredMockMCP = {
      ...current,
      ...(patch.enabled !== undefined ? { enabled: patch.enabled } : {}),
      ...(patch.writeEnabled !== undefined ? { writeEnabled: patch.writeEnabled } : {}),
      ...(patch.maxWritesPerMinute !== undefined ? { maxWritesPerMinute: clampMCPWriteLimit(patch.maxWritesPerMinute) } : {}),
      ...(patch.maxWritesPerBatch !== undefined ? { maxWritesPerBatch: clampMCPWriteLimit(patch.maxWritesPerBatch) } : {}),
      ...(patch.privacy !== undefined ? { privacy: patch.privacy } : {}),
    }
    let issued: string | undefined
    if (next.enabled && !next.hasToken) {
      const minted = mintMockToken()
      next.hasToken = true
      next.tokenHint = minted.hint
      next.tokenSetAt = minted.setAt
      issued = minted.token
    }
    writeStored(next)
    return toDTO(next, issued)
  },
  async rotateToken() {
    const current = readStored()
    const minted = mintMockToken()
    const next: StoredMockMCP = {
      ...current,
      hasToken: true,
      tokenHint: minted.hint,
      tokenSetAt: minted.setAt,
    }
    writeStored(next)
    return toDTO(next, minted.token)
  },
  async revokeToken() {
    const current = readStored()
    const next: StoredMockMCP = {
      ...current,
      enabled: false,
      hasToken: false,
      tokenHint: undefined,
      tokenSetAt: undefined,
    }
    writeStored(next)
    return toDTO(next)
  },
  async listSnapshots(limit = 20, offset = 0): Promise<MCPSnapshotBatchList> {
    const items = mockBatches.slice(offset, offset + limit).map((b) => ({ ...b.batch }))
    return { items, total: mockBatches.length, limit, offset }
  },
  async getSnapshotDetail(batchId: string): Promise<MCPSnapshotBatchDetail> {
    const found = mockBatches.find((b) => b.batch.id === batchId)
    if (!found) throw new Error("snapshot batch not found")
    return { batch: { ...found.batch }, entries: found.entries.map((e) => ({ ...e })) }
  },
  async revertSnapshotBatch(_batchId, req = {}) {
    return { mode: req.mode || "batch", revertedCount: 0, skippedCount: 0, conflicts: [] }
  },
  async revertSnapshotEntry() {
    return { mode: "entry", revertedCount: 0, skippedCount: 0, conflicts: [] }
  },
}
