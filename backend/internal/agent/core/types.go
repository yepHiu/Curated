// Package core implements the MCP and action tool gateway: registry, permission, confirm tokens,
// rate limits, projection, and audit. It must not import business packages.
package core

import (
	"context"
	"encoding/json"
	"time"
)

const (
	PermissionRead          = "read"
	PermissionWritePreview  = "write-preview"
	PermissionWriteApply    = "write-apply"
	PermissionSnapshotWrite = "snapshot-write"
	PermissionAction        = "action"

	// Capability Packs (orthogonal MCP v2 tool groups).
	PackCoreCatalog       = "core.catalog"
	PackCoreCuration      = "core.curation"
	PackDiscoveryWishlist = "discovery.wishlist"
	PackMediaSubtitles    = "media.subtitles"
	PackMediaVisual       = "media.visual"
	PackBooksLibrary      = "books.library"
	PackOpsControl        = "ops.control"

	// Execution Tiers.
	TierRead          = "tier0_read"
	TierSnapshotWrite = "tier1_snapshot_write"
	TierAction        = "tier2_action"
	TierGovernance    = "tier3_governance"

	// Standard recoverable MCP error codes (superseding legacy AI_CHAT_FAILED).
	ErrCodeInvalidArgs       = "MCP_INVALID_ARGS"
	ErrCodeNotFound          = "MCP_NOT_FOUND"
	ErrCodeConflict          = "MCP_CONFLICT"
	ErrCodeInternal          = "MCP_INTERNAL"
	ErrCodeUnavailable       = "MCP_UNAVAILABLE"
	ErrCodePackDisabled      = "MCP_PACK_DISABLED"
	ErrCodeActionsDisabled   = "MCP_ACTIONS_DISABLED"
	ErrCodePrivacyRestricted = "MCP_PRIVACY_RESTRICTED"

	DomainQuery      = "query"
	DomainPresent    = "present"
	DomainUserWrite  = "user-write"
	DomainMCPWrite   = "mcp-write"
	DomainMCPAction  = "mcp-action"
	DomainGovernance = "governance"
	DomainTask       = "task"

	PresentMoviesName               = "present_movies"
	PresentComicsName               = "present_comics"
	PresentPhotosName               = "present_photos"
	SubmitAnswerName                = "submit_answer"
	SearchProviderTitlesName        = "search_provider_titles"
	GetSourcePageName               = "get_source_page"
	SaveMovieCommentName            = "save_movie_comment"
	SaveComicCommentName            = "save_comic_comment"
	SavePhotoCommentName            = "save_photo_comment"
	UpdateMovieDisplayOverridesName = "update_movie_display_overrides"
	UpdateComicTitleName            = "update_comic_title"
	UpdatePhotoTitleName            = "update_photo_title"
	CreateSavedViewName             = "create_saved_view"
	MaxMovieSummaryBytes            = 120_000

	ChannelAction = "action"
	ChannelMCP    = "mcp"

	ResultOK        = "ok"
	ResultError     = "error"
	ResultPreviewed = "previewed"
	ResultConfirmed = "confirmed"
	ResultRejected  = "rejected"

	SanitizeFull      = "full"
	SanitizeSanitized = "sanitized"
	SanitizeMinimal   = "minimal"

	DefaultListLimit   = 50
	DefaultWritePerMin = 10000
	DefaultBatchLimit  = 25
	ReadTimeout        = 10 * time.Second
	WriteTimeout       = 30 * time.Second
	ConfirmTTL         = 10 * time.Minute

	ToolsetVersion = "2.0.0"
)

// AllMCPPacks is the deterministic ordered allowlist of MCP v2 capability packs.
var AllMCPPacks = []string{
	PackCoreCatalog,
	PackCoreCuration,
	PackDiscoveryWishlist,
	PackMediaSubtitles,
	PackMediaVisual,
	PackBooksLibrary,
	PackOpsControl,
}

// ToolAnnotations communicates tool behavioral hints per the MCP specification.
type ToolAnnotations struct {
	ReadOnly    bool `json:"readOnlyHint"`
	Destructive bool `json:"destructiveHint"`
	Idempotent  bool `json:"idempotentHint"`
	OpenWorld   bool `json:"openWorldHint"`
}

// ImageContent represents one image content block returned by multimodal tools.
type ImageContent struct {
	MIMEType   string
	Base64Data string
}

// ToolDefinition is one registered atomic capability.
type ToolDefinition struct {
	Name         string
	Description  string
	ParamsSchema Schema
	Permission   string
	Domain       string
	Pack         string
	Tier         string
	Annotations  *ToolAnnotations
	// Available reports whether this capability is currently usable at runtime (e.g. Beta enabled).
	// When nil, the tool is treated as available.
	Available  func() bool
	Version    string
	Deprecated bool
	Handler    Handler
	// Apply runs the write-apply branch. When set, a call with ConfirmTok
	// consumes the preview token and executes Apply instead of Handler.
	Apply Handler
	// NormalizeArgs rewrites model JSON before schema validation and
	// confirm hashing. Optional.
	NormalizeArgs func(json.RawMessage) (json.RawMessage, error)
}

// Handler executes a validated tool call. Write tools may return preview data
// without persisting when Permission is write-preview.
type Handler func(ctx context.Context, call Call) (Result, error)

// Call is one invocation entering the gateway.
type Call struct {
	// Preconditions come only from the server-issued preview ticket.
	Preconditions []Change
	Name          string
	Args          json.RawMessage
	SessionID     string
	Channel       string
	ConfirmTok    string
	Sanitize      string
}

// Change is one field-level preview row for write-preview.
type Change struct {
	Path   string `json:"path"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// ToolError is a stable tool-level error surfaced to the model and audit log.
type ToolError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
}

func (e *ToolError) Error() string { return e.Message }

// Result is the unified tool envelope.
type Result struct {
	Preconditions []Change       `json:"-"`
	OK            bool           `json:"ok"`
	Data          any            `json:"data,omitempty"`
	Images        []ImageContent `json:"-"`
	Error         *ToolError     `json:"error,omitempty"`
	Truncated     bool           `json:"truncated,omitempty"`
	NextCursor    string         `json:"nextCursor,omitempty"`
	Changes       []Change       `json:"changes,omitempty"`
	ConfirmToken  string         `json:"confirmToken,omitempty"`
	ExpiresAt     string         `json:"expiresAt,omitempty"`
	// ConfirmArgs is the JSON hashed into the preview token. Not sent to the model.
	ConfirmArgs json.RawMessage `json:"-"`
}

// AuditRecord is an append-only invocation row.
type AuditRecord struct {
	Channel     string
	SessionID   string
	ToolName    string
	Permission  string
	ArgsSummary string
	Result      string
	ErrorCode   string
	DurationMs  int64
}

// AuditSink persists invocation records. Implementations must not mutate records.
type AuditSink interface {
	RecordInvocation(ctx context.Context, rec AuditRecord) error
}

// Settings controls permission overlay switches. Zero value is the safe default:
// action writes require confirmation or a task grant. MCP is disabled.
type Settings struct {
	Disabled         bool
	ReadOnly         bool
	GlobalWriteLimit bool
	MCPEnabled       bool
	MCPWriteExposed  bool
	MCPActionExposed bool
	WritePerMinute   int
}

func (s Settings) writePerMinute() int {
	if s.WritePerMinute > 0 {
		return s.WritePerMinute
	}
	return DefaultWritePerMin
}
