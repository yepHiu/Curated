package contracts

import "encoding/json"

// MCPToolSummaryDTO describes one tool advertised by Curated's MCP endpoint.
type MCPToolSummaryDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Permission  string `json:"permission"`
	Pack        string `json:"pack,omitempty"`
	Tier        string `json:"tier,omitempty"`
}

// MCPSettingsDTO is the governance view for the MCP interface.
// IssuedToken is populated once right after initial mint or rotation, never on GET.
type MCPSettingsDTO struct {
	Enabled            bool                `json:"enabled"`
	ReadOnly           bool                `json:"readOnly"`
	WriteEnabled       bool                `json:"writeEnabled"`
	ActionsEnabled     bool                `json:"actionsEnabled"`
	EnabledPacks       []string            `json:"enabledPacks"`
	AvailablePacks     []string            `json:"availablePacks"`
	MaxWritesPerMinute int                 `json:"maxWritesPerMinute"`
	MaxWritesPerBatch  int                 `json:"maxWritesPerBatch"`
	Privacy            string              `json:"privacy"`
	HasToken           bool                `json:"hasToken"`
	TokenHint          string              `json:"tokenHint,omitempty"`
	TokenSetAt         string              `json:"tokenSetAt,omitempty"`
	IssuedToken        string              `json:"issuedToken,omitempty"`
	LANEndpointURL     string              `json:"lanEndpointUrl,omitempty"`
	ServerName         string              `json:"serverName"`
	EndpointPath       string              `json:"endpointPath"`
	CanManage          bool                `json:"canManage"`
	Tools              []MCPToolSummaryDTO `json:"tools"`
}

// PatchMCPSettingsRequest updates the persisted MCP switches, packs, write guardrails, and redaction level.
type PatchMCPSettingsRequest struct {
	Enabled            *bool     `json:"enabled,omitempty"`
	WriteEnabled       *bool     `json:"writeEnabled,omitempty"`
	ActionsEnabled     *bool     `json:"actionsEnabled,omitempty"`
	EnabledPacks       *[]string `json:"enabledPacks,omitempty"`
	MaxWritesPerMinute *int      `json:"maxWritesPerMinute,omitempty"`
	MaxWritesPerBatch  *int      `json:"maxWritesPerBatch,omitempty"`
	Privacy            *string   `json:"privacy,omitempty"`
}

// MCPSnapshotBatchDTO summarizes one transactional change batch recorded for MCP writes.
type MCPSnapshotBatchDTO struct {
	ID            string `json:"id"`
	SessionID     string `json:"sessionId,omitempty"`
	Title         string `json:"title"`
	Source        string `json:"source"`
	Status        string `json:"status"`
	ChangeCount   int    `json:"changeCount"`
	RevertedCount int    `json:"revertedCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
	ClosedAt      string `json:"closedAt,omitempty"`
	RevertedAt    string `json:"revertedAt,omitempty"`
}

// MCPSnapshotEntryDTO represents one atomic row-level before/after snapshot inside a batch.
type MCPSnapshotEntryDTO struct {
	ID          int64           `json:"id"`
	BatchID     string          `json:"batchId"`
	Seq         int             `json:"seq"`
	ToolName    string          `json:"toolName"`
	EntityType  string          `json:"entityType"`
	EntityID    string          `json:"entityId"`
	EntityLabel string          `json:"entityLabel"`
	Action      string          `json:"action"`
	Summary     string          `json:"summary"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
	Status      string          `json:"status"`
	CreatedAt   string          `json:"createdAt"`
	RevertedAt  string          `json:"revertedAt,omitempty"`
}

// MCPSnapshotBatchListDTO is a paginated list of MCP snapshot batches.
type MCPSnapshotBatchListDTO struct {
	Items  []MCPSnapshotBatchDTO `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

// MCPSnapshotBatchDetailDTO combines one batch summary with its ordered entries.
type MCPSnapshotBatchDetailDTO struct {
	Batch   MCPSnapshotBatchDTO   `json:"batch"`
	Entries []MCPSnapshotEntryDTO `json:"entries"`
}

// MCPSnapshotRevertRequest controls batch or point-in-time snapshot rollback.
type MCPSnapshotRevertRequest struct {
	// Mode is "batch" (revert only this batch) or "to_before" (revert this batch and all newer batches).
	Mode  string `json:"mode,omitempty"`
	Force bool   `json:"force,omitempty"`
}

// MCPSnapshotConflictDTO reports one entry that was modified manually after the snapshot.
type MCPSnapshotConflictDTO struct {
	EntryID     int64  `json:"entryId"`
	BatchID     string `json:"batchId"`
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	EntityLabel string `json:"entityLabel"`
	Reason      string `json:"reason"`
}

// MCPSnapshotRevertResultDTO summarizes a snapshot rollback operation.
type MCPSnapshotRevertResultDTO struct {
	Mode          string                   `json:"mode"`
	RevertedCount int                      `json:"revertedCount"`
	SkippedCount  int                      `json:"skippedCount"`
	Conflicts     []MCPSnapshotConflictDTO `json:"conflicts"`
}
