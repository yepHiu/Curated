import {
  clampMCPWriteLimit,
  defaultMCPSettings,
  MCP_ALL_PACKS,
  type MCPService,
  type MCPSettings,
  type MCPSnapshotBatchDetail,
  type MCPSnapshotBatchList,
  type MCPToolSummary,
} from "@/services/contracts/mcp-service"

const STORAGE_KEY = "curated-mcp-settings-mock-v1"

const MOCK_TOOLS: MCPToolSummary[] = [
  { name: "library_overview", description: "Read-only library capacity overview.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "library_facets", description: "Aggregate library tag, studio, year, and resolution distributions.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "movies_search", description: "Search and sort movies with canonical filters.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "movies_get", description: "Get full metadata, files, provenance, and subtitles for one movie.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "movies_batch_get", description: "Fetch up to 50 movie cards in one call.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "movies_related", description: "Find related movies by shared actors, studio, and tags.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "actors_list", description: "List library actors and movie counts.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "actors_get", description: "Get actor aliases, summary, and tags.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "actors_collaborations", description: "Analyze co-stars, studios, and tags for an actor.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "topics_list", description: "List curated topics and movie counts.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "topics_get", description: "Get one topic with description and aliases.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "views_list", description: "List saved library filter views.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "views_run", description: "Execute a saved library view with its filters and ordering.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "insights_overview", description: "Personal watch overview statistics.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "insights_breakdown", description: "Watch breakdown by actor, studio, or tag.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "watch_history", description: "Recent playback history rows.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "watch_time_daily", description: "Daily watch-time totals.", permission: "read", pack: "core.catalog", tier: "tier0_read" },
  { name: "entities_resolve", description: "Resolve movie or actor references.", permission: "read", pack: "core.catalog", tier: "tier0_read" },

  { name: "curation_metadata_gaps", description: "Find missing catalog fields.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "curation_org_status", description: "Read topic coverage and issue codes.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "resume_candidates", description: "Find unfinished parts within a remaining time budget.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "movies_preview_topics", description: "Preview movie topic membership changes without writing.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "changes_list", description: "List recent MCP snapshot change batches.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "changes_get", description: "Inspect row-level diffs for a snapshot batch.", permission: "read", pack: "core.curation", tier: "tier0_read" },
  { name: "changes_begin_batch", description: "Start a named snapshot change batch.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "changes_end_batch", description: "Close the active snapshot change batch.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "movies_update", description: "Update movie favorite, rating, overrides, and user tags.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "movies_set_comment", description: "Set or clear a movie note.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "movies_batch_set_topics", description: "Batch assign or remove topics (supports dryRun).", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "topics_upsert", description: "Create or update a library topic.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "views_create", description: "Create a saved library filter view.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "views_update", description: "Update a saved library filter view.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },
  { name: "actors_update", description: "Update actor user tags and external links.", permission: "snapshot-write", pack: "core.curation", tier: "tier1_snapshot_write" },

  { name: "wishlist_search", description: "Search wishlist items by status and query.", permission: "read", pack: "discovery.wishlist", tier: "tier0_read" },
  { name: "wishlist_check", description: "Batch-check up to 100 movie codes.", permission: "read", pack: "discovery.wishlist", tier: "tier0_read" },
  { name: "wishlist_add", description: "Add a movie code to the wishlist.", permission: "snapshot-write", pack: "discovery.wishlist", tier: "tier1_snapshot_write" },
  { name: "wishlist_update", description: "Update wishlist note or completed state.", permission: "snapshot-write", pack: "discovery.wishlist", tier: "tier1_snapshot_write" },
  { name: "recommendations_get", description: "Get homepage daily recommendations with reasons.", permission: "read", pack: "discovery.wishlist", tier: "tier0_read" },
  { name: "recommendations_feedback_list", description: "List active recommendation feedback rules.", permission: "read", pack: "discovery.wishlist", tier: "tier0_read" },
  { name: "recommendations_feedback_submit", description: "Submit recommendation feedback.", permission: "snapshot-write", pack: "discovery.wishlist", tier: "tier1_snapshot_write" },
  { name: "import_check_codes", description: "Check candidate filenames against library codes.", permission: "read", pack: "discovery.wishlist", tier: "tier0_read" },

  { name: "subtitles_list", description: "List completed subtitle assets for a movie.", permission: "read", pack: "media.subtitles", tier: "tier0_read" },
  { name: "subtitles_read", description: "Read parsed subtitle cues.", permission: "read", pack: "media.subtitles", tier: "tier0_read" },
  { name: "subtitles_search", description: "Search dialogue text across subtitles.", permission: "read", pack: "media.subtitles", tier: "tier0_read" },

  { name: "frames_search", description: "Search curated stills by query, actor, or tag.", permission: "read", pack: "media.visual", tier: "tier0_read" },
  { name: "frames_stats", description: "Curated frame count and facets.", permission: "read", pack: "media.visual", tier: "tier0_read" },
  { name: "frames_insights", description: "Capture preference insights.", permission: "read", pack: "media.visual", tier: "tier0_read" },
  { name: "frames_update_tags", description: "Update tags on a curated frame.", permission: "snapshot-write", pack: "media.visual", tier: "tier1_snapshot_write" },
  { name: "frames_get_image", description: "Return a curated frame as a resized JPEG image block.", permission: "read", pack: "media.visual", tier: "tier0_read" },
  { name: "movies_get_cover_image", description: "Return a movie poster or preview as an image block.", permission: "read", pack: "media.visual", tier: "tier0_read" },

  { name: "scrape_batches_list", description: "List recent metadata scrape batches.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "scrape_batches_get", description: "Inspect one scrape batch diff.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "file_recovery_list", description: "List vanished files and recovery candidates.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "app_deep_link", description: "Generate canonical Curated UI routes.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "tasks_list_recent", description: "List recent finished background tasks.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "tasks_get", description: "Look up a background task status.", permission: "read", pack: "ops.control", tier: "tier0_read" },
  { name: "playback_launch", description: "Launch local native playback.", permission: "action", pack: "ops.control", tier: "tier2_action" },
  { name: "movies_mark_played", description: "Mark a movie as played.", permission: "action", pack: "ops.control", tier: "tier2_action" },
  { name: "recommendations_refresh", description: "Force-refresh daily recommendations.", permission: "action", pack: "ops.control", tier: "tier2_action" },
  { name: "library_scan_start", description: "Start an async library scan.", permission: "action", pack: "ops.control", tier: "tier2_action" },
]

interface StoredMockMCP {
  enabled: boolean
  writeEnabled: boolean
  actionsEnabled: boolean
  enabledPacks: string[]
  maxWritesPerMinute: number
  maxWritesPerBatch: number
  privacy: "sanitized" | "minimal"
  hasToken: boolean
  tokenHint?: string
  tokenSetAt?: string
}

function normalizePacks(raw?: unknown): string[] {
  if (!Array.isArray(raw) || raw.length === 0) return [...MCP_ALL_PACKS]
  const allowed = new Set<string>(MCP_ALL_PACKS)
  const out = new Set<string>(["core.catalog"])
  for (const item of raw) {
    if (typeof item === "string" && allowed.has(item)) out.add(item)
  }
  return [...out]
}

function readStored(): StoredMockMCP {
  try {
    const raw = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "{}")
    return {
      enabled: Boolean(raw.enabled),
      writeEnabled: typeof raw.writeEnabled === "boolean" ? raw.writeEnabled : defaultMCPSettings().writeEnabled,
      actionsEnabled: Boolean(raw.actionsEnabled),
      enabledPacks: normalizePacks(raw.enabledPacks),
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
      actionsEnabled: false,
      enabledPacks: [...MCP_ALL_PACKS],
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
  const allowActions = stored.enabled && stored.actionsEnabled
  const packSet = new Set(stored.enabledPacks)
  const tools = MOCK_TOOLS.filter((tool) => {
    if (tool.pack && !packSet.has(tool.pack)) return false
    if (tool.permission === "snapshot-write" && !allowWrite) return false
    if (tool.permission === "action" && !allowActions) return false
    return true
  })
  return {
    ...defaultMCPSettings(),
    enabled: stored.enabled,
    readOnly: !stored.writeEnabled,
    writeEnabled: stored.writeEnabled,
    actionsEnabled: stored.actionsEnabled,
    enabledPacks: [...stored.enabledPacks],
    availablePacks: [...MCP_ALL_PACKS],
    maxWritesPerMinute: stored.maxWritesPerMinute,
    maxWritesPerBatch: stored.maxWritesPerBatch,
    privacy: stored.privacy,
    hasToken: stored.hasToken,
    tokenHint: stored.tokenHint,
    tokenSetAt: stored.tokenSetAt,
    issuedToken,
    tools,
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
      ...(patch.actionsEnabled !== undefined ? { actionsEnabled: patch.actionsEnabled } : {}),
      ...(patch.enabledPacks !== undefined ? { enabledPacks: normalizePacks(patch.enabledPacks) } : {}),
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
