CREATE TABLE IF NOT EXISTS mcp_snapshot_batches (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'mcp',
  status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','closed','reverted','partially_reverted')),
  change_count INTEGER NOT NULL DEFAULT 0,
  reverted_count INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  closed_at TEXT NOT NULL DEFAULT '',
  reverted_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_mcp_snapshot_batches_created
  ON mcp_snapshot_batches(created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_mcp_snapshot_batches_session
  ON mcp_snapshot_batches(session_id, status, updated_at DESC);

CREATE TABLE IF NOT EXISTS mcp_snapshot_entries (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  batch_id TEXT NOT NULL REFERENCES mcp_snapshot_batches(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  tool_name TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  entity_label TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL CHECK(action IN ('create','update')),
  before_json TEXT NOT NULL,
  after_json TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'applied' CHECK(status IN ('applied','reverted')),
  created_at TEXT NOT NULL,
  reverted_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_mcp_snapshot_entries_batch
  ON mcp_snapshot_entries(batch_id, seq ASC, id ASC);

CREATE INDEX IF NOT EXISTS idx_mcp_snapshot_entries_status_id
  ON mcp_snapshot_entries(status, id DESC);
