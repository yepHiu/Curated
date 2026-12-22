// Package mcp exposes Curated's library tools, resources, resource templates, and
// prompts over the MCP Streamable HTTP JSON-RPC 2.0 protocol.
// Every tool invocation passes through agent/core.Gateway with ChannelMCP and
// non-full sanitization. Exposed surfaces follow Capability Packs, Beta gates,
// write/action tier switches, and per-session protocol negotiation.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/version"
)

const (
	DefaultProtocolVersion = "2025-03-26"
	MaxRequestBodyBytes    = 256 * 1024
	DefaultReadsPerMinute  = 120
	maxSessions            = 128
	sessionIdleTTL         = 2 * time.Hour
)

var supportedProtocolVersions = map[string]bool{
	"2025-06-18": true,
	"2025-03-26": true,
	"2024-11-05": true,
}

// Keep retired chat and external lookup names blocked even if a future registry reuses them.
var mcpExcludedReadTools = map[string]bool{
	core.PresentMoviesName:        true,
	core.PresentComicsName:        true,
	core.PresentPhotosName:        true,
	core.SubmitAnswerName:         true,
	core.SearchProviderTitlesName: true,
	core.GetSourcePageName:        true,
}

// Options configures an MCP Server backed by core.Gateway.
type Options struct {
	ServerName      string
	ServerVersion   string
	SanitizeLevel   func() string
	WriteEnabled    func() bool
	ActionsEnabled  func() bool
	PackEnabled     func(pack string) bool
	WritesPerMinute func() int
	ReadsPerMinute  int
	Now             func() time.Time
}

// ToolSummary describes one tool exposed over MCP.
type ToolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Permission  string `json:"permission"`
	Pack        string `json:"pack,omitempty"`
	Tier        string `json:"tier,omitempty"`
}

type sessionState struct {
	lastSeen        time.Time
	protocolVersion string
}

// Server handles MCP Streamable HTTP requests using core.Gateway.
type Server struct {
	gateway         *core.Gateway
	serverName      string
	serverVersion   string
	sanitizeLevel   func() string
	writeEnabled    func() bool
	actionsEnabled  func() bool
	packEnabled     func(string) bool
	writesPerMinute func() int
	readsPerMinute  int
	now             func() time.Time

	mu         sync.Mutex
	sessions   map[string]sessionState
	readTimes  []time.Time
	writeTimes []time.Time
}

func NewServer(gateway *core.Gateway, opts Options) *Server {
	name := strings.TrimSpace(opts.ServerName)
	if name == "" {
		name = version.MCPServerName
	}
	ver := strings.TrimSpace(opts.ServerVersion)
	if ver == "" {
		ver = core.ToolsetVersion
	}
	sanitize := opts.SanitizeLevel
	if sanitize == nil {
		sanitize = func() string { return core.SanitizeSanitized }
	}
	writeEnabled := opts.WriteEnabled
	if writeEnabled == nil {
		writeEnabled = func() bool { return false }
	}
	actionsEnabled := opts.ActionsEnabled
	if actionsEnabled == nil {
		actionsEnabled = func() bool { return false }
	}
	packEnabled := opts.PackEnabled
	if packEnabled == nil {
		packEnabled = func(string) bool { return true }
	}
	writesPerMinute := opts.WritesPerMinute
	if writesPerMinute == nil {
		writesPerMinute = func() int { return 60 }
	}
	rpm := opts.ReadsPerMinute
	if rpm <= 0 {
		rpm = DefaultReadsPerMinute
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Server{
		gateway:         gateway,
		serverName:      name,
		serverVersion:   ver,
		sanitizeLevel:   sanitize,
		writeEnabled:    writeEnabled,
		actionsEnabled:  actionsEnabled,
		packEnabled:     packEnabled,
		writesPerMinute: writesPerMinute,
		readsPerMinute:  rpm,
		now:             now,
		sessions:        map[string]sessionState{},
	}
}

// ExposedTools returns the deterministic allowlist of tools currently visible over MCP.
func (s *Server) ExposedTools() []ToolSummary {
	defs := s.exposedDefinitions()
	out := make([]ToolSummary, 0, len(defs))
	for _, def := range defs {
		out = append(out, ToolSummary{
			Name:        def.Name,
			Description: def.Description,
			Permission:  def.Permission,
			Pack:        def.Pack,
			Tier:        def.Tier,
		})
	}
	return out
}

func (s *Server) exposedDefinitions() []core.ToolDefinition {
	if s == nil || s.gateway == nil || s.gateway.Registry() == nil {
		return nil
	}
	allowWrites := s.isWriteEnabled()
	allowActions := s.isActionsEnabled()
	all := s.gateway.Registry().List()
	out := make([]core.ToolDefinition, 0, len(all))
	for _, def := range all {
		if !isMCPReadOnlyTool(def) && !(allowWrites && isMCPWriteTool(def)) && !(allowActions && isMCPActionTool(def)) {
			continue
		}
		if def.Available != nil && !def.Available() {
			continue
		}
		if !s.isPackEnabled(def.Pack) {
			continue
		}
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Server) isWriteEnabled() bool {
	return s != nil && s.writeEnabled != nil && s.writeEnabled()
}

func (s *Server) isActionsEnabled() bool {
	return s != nil && s.actionsEnabled != nil && s.actionsEnabled()
}

func (s *Server) isPackEnabled(pack string) bool {
	if s == nil || s.packEnabled == nil {
		return true
	}
	return s.packEnabled(pack)
}

func isMCPReadOnlyTool(def core.ToolDefinition) bool {
	if def.Permission != core.PermissionRead {
		return false
	}
	if def.Domain != core.DomainQuery {
		return false
	}
	if mcpExcludedReadTools[def.Name] {
		return false
	}
	return true
}

func isMCPWriteTool(def core.ToolDefinition) bool {
	return def.Permission == core.PermissionSnapshotWrite && def.Domain == core.DomainMCPWrite
}

func isMCPActionTool(def core.ToolDefinition) bool {
	return def.Permission == core.PermissionAction && def.Domain == core.DomainMCPAction
}

func (s *Server) currentSanitize() string {
	level := strings.TrimSpace(s.sanitizeLevel())
	if level == core.SanitizeMinimal {
		return core.SanitizeMinimal
	}
	// External MCP never emits SanitizeFull so filesystem paths stay hidden.
	return core.SanitizeSanitized
}

// ServeHTTP implements MCP Streamable HTTP (POST JSON-RPC, DELETE session, GET 405).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	case http.MethodDelete:
		sid := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
		if sid != "" {
			s.deleteSession(sid)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes))
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "invalid or oversized request body")
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "parse error")
		return
	}
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		writeRPCError(w, http.StatusBadRequest, req.ID, -32600, "invalid JSON-RPC 2.0 request")
		return
	}

	// JSON-RPC notifications (omitted id) receive 202 Accepted with no response body.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
	if req.Method == "initialize" {
		result, proto := s.handleInitialize(req.Params)
		newSessionID := s.createSession(proto)
		w.Header().Set("Mcp-Session-Id", newSessionID)
		writeRPCResult(w, req.ID, result)
		return
	}

	protoVersion := DefaultProtocolVersion
	if sessionID != "" {
		var ok bool
		protoVersion, ok = s.touchSession(sessionID)
		if !ok {
			writeRPCError(w, http.StatusNotFound, req.ID, -32001, "unknown or expired MCP session")
			return
		}
	} else {
		sessionID = "mcp_ephemeral_" + randomHex(8)
	}

	switch req.Method {
	case "ping":
		writeRPCResult(w, req.ID, map[string]any{})
	case "tools/list":
		writeRPCResult(w, req.ID, s.handleToolsList())
	case "tools/call":
		res, rpcErr := s.handleToolsCall(r.Context(), sessionID, protoVersion, req.Params)
		if rpcErr != nil {
			writeRPCError(w, http.StatusOK, req.ID, rpcErr.Code, rpcErr.Message)
			return
		}
		writeRPCResult(w, req.ID, res)
	case "resources/list":
		writeRPCResult(w, req.ID, s.handleResourcesList())
	case "resources/templates/list":
		writeRPCResult(w, req.ID, s.handleResourceTemplatesList())
	case "resources/read":
		res, rpcErr := s.handleResourcesRead(r.Context(), sessionID, req.Params)
		if rpcErr != nil {
			writeRPCError(w, http.StatusOK, req.ID, rpcErr.Code, rpcErr.Message)
			return
		}
		writeRPCResult(w, req.ID, res)
	case "prompts/list":
		writeRPCResult(w, req.ID, s.handlePromptsList())
	case "prompts/get":
		res, rpcErr := s.handlePromptsGet(req.Params)
		if rpcErr != nil {
			writeRPCError(w, http.StatusOK, req.ID, rpcErr.Code, rpcErr.Message)
			return
		}
		writeRPCResult(w, req.ID, res)
	default:
		writeRPCError(w, http.StatusOK, req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}

func (s *Server) handleInitialize(raw json.RawMessage) (map[string]any, string) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(raw, &params)
	proto := DefaultProtocolVersion
	if supportedProtocolVersions[params.ProtocolVersion] {
		proto = params.ProtocolVersion
	}
	instructions := "Curated v2 MCP server. Tools use orthogonal <domain>_<verb> naming with filesystem paths redacted. "
	if s.isWriteEnabled() {
		instructions += "Transactional row-level snapshot writes (Tier 1) are enabled; call changes_begin_batch before grouped edits, use dryRun=true on batch tools to preview, and call changes_end_batch when finished. Use changes_list/changes_get to inspect diffs. "
	} else {
		instructions += "Write mode is currently disabled (read-only). "
	}
	if s.isActionsEnabled() {
		instructions += "High-privilege Tier 2 actions (playback launch, mark played, recommendation refresh, library scan) are enabled. "
	} else {
		instructions += "Tier 2 actions are disabled in Curated Settings -> AI."
	}
	return map[string]any{
		"protocolVersion": proto,
		"capabilities": map[string]any{
			"tools":     map[string]any{"listChanged": false},
			"resources": map[string]any{"subscribe": false, "listChanged": false},
			"prompts":   map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    s.serverName,
			"version": s.serverVersion,
		},
		"instructions": strings.TrimSpace(instructions),
	}, proto
}

func (s *Server) handleToolsList() map[string]any {
	defs := s.exposedDefinitions()
	tools := make([]map[string]any, 0, len(defs))
	for _, def := range defs {
		isRead := isMCPReadOnlyTool(def)
		ann := map[string]any{
			"readOnlyHint":    isRead,
			"destructiveHint": false,
			"idempotentHint":  isRead,
			"openWorldHint":   false,
		}
		if def.Annotations != nil {
			ann = map[string]any{
				"readOnlyHint":    def.Annotations.ReadOnly,
				"destructiveHint": def.Annotations.Destructive,
				"idempotentHint":  def.Annotations.Idempotent,
				"openWorldHint":   def.Annotations.OpenWorld,
			}
		}
		tools = append(tools, map[string]any{
			"name":        def.Name,
			"description": def.Description,
			"inputSchema": def.ParamsSchema.JSONSchemaMap(),
			"annotations": ann,
		})
	}
	return map[string]any{"tools": tools}
}

func (s *Server) handleToolsCall(ctx context.Context, sessionID, protoVersion string, raw json.RawMessage) (map[string]any, *rpcErrorObj) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return nil, &rpcErrorObj{Code: -32602, Message: "invalid tools/call params: name is required"}
	}
	name := strings.TrimSpace(params.Name)
	def, ok := s.gateway.Registry().Get(name)
	if !ok {
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("tool %q is not available on MCP", name)}
	}
	if def.Available != nil && !def.Available() {
		return toolErrorResultWithHint(core.ErrCodeUnavailable, fmt.Sprintf("tool %q is currently unavailable because its library Beta is disabled", name), "Enable the corresponding library Beta in Curated Settings."), nil
	}
	if !s.isPackEnabled(def.Pack) {
		return toolErrorResultWithHint(core.ErrCodePackDisabled, fmt.Sprintf("capability pack %q is disabled in Curated Settings -> AI", def.Pack), "Ask the user to enable this capability pack in Curated Settings -> AI."), nil
	}
	if isMCPReadOnlyTool(def) {
		if !s.allowReadRate() {
			return toolErrorResultWithHint("AI_RATE_LIMITED", "MCP read rate limit exceeded; retry shortly", "Wait a few seconds before issuing more read calls."), nil
		}
	} else if isMCPWriteTool(def) {
		if !s.isWriteEnabled() {
			return toolErrorResultWithHint("AI_TOOL_PERMISSION_DENIED", "MCP write mode is disabled in Curated Settings -> AI", "Ask the user to enable snapshot-backed writes in Curated Settings -> AI."), nil
		}
		if !s.allowWriteRate() {
			return toolErrorResultWithHint("AI_RATE_LIMITED", "MCP write rate limit exceeded; retry shortly", "Batch changes with batch tools or retry after a short pause."), nil
		}
	} else if isMCPActionTool(def) {
		if !s.isActionsEnabled() {
			return toolErrorResultWithHint(core.ErrCodeActionsDisabled, "MCP Tier 2 action tools are disabled in Curated Settings -> AI", "Ask the user to explicitly enable high-privilege actions in Curated Settings -> AI."), nil
		}
		if !s.allowWriteRate() {
			return toolErrorResultWithHint("AI_RATE_LIMITED", "MCP action rate limit exceeded; retry shortly", "Retry after a short pause."), nil
		}
	} else {
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("tool %q is not available on MCP", name)}
	}
	args := params.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	result := s.gateway.Invoke(ctx, core.Call{
		Name:      name,
		Args:      args,
		SessionID: sessionID,
		Channel:   core.ChannelMCP,
		Sanitize:  s.currentSanitize(),
	})
	return formatToolResult(result, protoVersion), nil
}

func (s *Server) handleResourcesList() map[string]any {
	resources := []map[string]any{}
	if s.toolAvailable("library_overview") {
		resources = append(resources, map[string]any{
			"uri":         "curated://overview",
			"name":        "Library Overview",
			"description": "Read-only summary of Curated movie/comic/photo counts and storage status (paths redacted).",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("views_list") {
		resources = append(resources, map[string]any{
			"uri":         "curated://saved-views",
			"name":        "Saved Views",
			"description": "User's saved library filter views.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("topics_list") {
		resources = append(resources, map[string]any{
			"uri":         "curated://topics",
			"name":        "Library Topics",
			"description": "Curated topics and their movie counts.",
			"mimeType":    "application/json",
		})
	}
	return map[string]any{"resources": resources}
}

func (s *Server) handleResourceTemplatesList() map[string]any {
	templates := []map[string]any{}
	if s.toolAvailable("movies_get") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://movies/{movieId}",
			"name":        "Movie Detail",
			"description": "Full metadata, files, provenance, and comment summary for one movie.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("actors_get") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://actors/{name}",
			"name":        "Actor Profile",
			"description": "Actor profile, aliases, tags, and external links (URL-encoded name).",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("views_run") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://views/{viewId}",
			"name":        "Saved View Results",
			"description": "First page of movies matching a saved view ID.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("subtitles_list") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://subtitles/{movieId}",
			"name":        "Movie Subtitles",
			"description": "Available subtitle assets for one movie.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("recommendations_get") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://recommendations/today",
			"name":        "Today's Recommendations",
			"description": "Daily homepage recommendations with reasons and feedback effects.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("curation_metadata_gaps") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://health/summary",
			"name":        "Catalog Metadata Health Summary",
			"description": "Summary of missing catalog metadata fields.",
			"mimeType":    "application/json",
		})
	}
	if s.toolAvailable("changes_get") {
		templates = append(templates, map[string]any{
			"uriTemplate": "curated://changes/{batchId}",
			"name":        "Snapshot Change Batch",
			"description": "Snapshot batch header and before/after diffs.",
			"mimeType":    "application/json",
		})
	}
	return map[string]any{"resourceTemplates": templates}
}

func (s *Server) toolAvailable(name string) bool {
	if s == nil || s.gateway == nil || s.gateway.Registry() == nil {
		return false
	}
	def, ok := s.gateway.Registry().Get(name)
	if !ok {
		return false
	}
	if !isMCPReadOnlyTool(def) {
		return false
	}
	if def.Available != nil && !def.Available() {
		return false
	}
	return s.isPackEnabled(def.Pack)
}

func (s *Server) handleResourcesRead(ctx context.Context, sessionID string, raw json.RawMessage) (map[string]any, *rpcErrorObj) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		return nil, &rpcErrorObj{Code: -32602, Message: "uri is required"}
	}
	uri := strings.TrimSpace(params.URI)
	toolName, args, ok := resolveResourceURI(uri)
	if !ok {
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("unknown resource uri: %s", uri)}
	}
	if !s.toolAvailable(toolName) {
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("resource %s is unavailable", uri)}
	}
	if !s.allowReadRate() {
		return nil, &rpcErrorObj{Code: -32000, Message: "MCP read rate limit exceeded"}
	}
	result := s.gateway.Invoke(ctx, core.Call{
		Name:      toolName,
		Args:      args,
		SessionID: sessionID,
		Channel:   core.ChannelMCP,
		Sanitize:  s.currentSanitize(),
	})
	if !result.OK {
		msg := "resource read failed"
		if result.Error != nil && result.Error.Message != "" {
			msg = result.Error.Message
		}
		return nil, &rpcErrorObj{Code: -32000, Message: msg}
	}
	encoded, err := json.Marshal(result.Data)
	if err != nil {
		return nil, &rpcErrorObj{Code: -32603, Message: "failed to encode resource"}
	}
	return map[string]any{
		"contents": []map[string]any{{
			"uri":      uri,
			"mimeType": "application/json",
			"text":     string(encoded),
		}},
	}, nil
}

func resolveResourceURI(uri string) (toolName string, args json.RawMessage, ok bool) {
	mustJSON := func(v any) json.RawMessage {
		b, _ := json.Marshal(v)
		return b
	}
	switch uri {
	case "curated://overview":
		return "library_overview", json.RawMessage(`{}`), true
	case "curated://saved-views":
		return "views_list", json.RawMessage(`{}`), true
	case "curated://topics":
		return "topics_list", json.RawMessage(`{"limit":50,"offset":0}`), true
	case "curated://recommendations/today":
		return "recommendations_get", json.RawMessage(`{}`), true
	case "curated://health/summary":
		return "curation_metadata_gaps", json.RawMessage(`{"field":"all","limit":20,"offset":0}`), true
	}
	if id, found := strings.CutPrefix(uri, "curated://movies/"); found && id != "" {
		decoded, err := url.PathUnescape(id)
		if err != nil || strings.TrimSpace(decoded) == "" {
			return "", nil, false
		}
		return "movies_get", mustJSON(map[string]any{
			"movieId": decoded,
			"include": []string{"comment", "progress", "files", "provenance"},
		}), true
	}
	if name, found := strings.CutPrefix(uri, "curated://actors/"); found && name != "" {
		decoded, err := url.PathUnescape(name)
		if err != nil || strings.TrimSpace(decoded) == "" {
			return "", nil, false
		}
		return "actors_get", mustJSON(map[string]any{"name": decoded}), true
	}
	if id, found := strings.CutPrefix(uri, "curated://views/"); found && id != "" {
		decoded, err := url.PathUnescape(id)
		if err != nil || strings.TrimSpace(decoded) == "" {
			return "", nil, false
		}
		return "views_run", mustJSON(map[string]any{"viewId": decoded, "limit": 20, "offset": 0}), true
	}
	if id, found := strings.CutPrefix(uri, "curated://subtitles/"); found && id != "" {
		decoded, err := url.PathUnescape(id)
		if err != nil || strings.TrimSpace(decoded) == "" {
			return "", nil, false
		}
		return "subtitles_list", mustJSON(map[string]any{"movieId": decoded}), true
	}
	if id, found := strings.CutPrefix(uri, "curated://changes/"); found && id != "" {
		decoded, err := url.PathUnescape(id)
		if err != nil || strings.TrimSpace(decoded) == "" {
			return "", nil, false
		}
		return "changes_get", mustJSON(map[string]any{"batchId": decoded}), true
	}
	return "", nil, false
}

func (s *Server) handlePromptsList() map[string]any {
	return map[string]any{
		"prompts": []map[string]any{
			{
				"name":        "pick_movie_tonight",
				"description": "Recommend unwatched movies using homepage recommendations, resume candidates, and filters.",
				"arguments": []map[string]any{
					{"name": "mood", "description": "Optional theme, tag, or mood preference", "required": false},
					{"name": "maxMinutes", "description": "Optional maximum runtime in minutes", "required": false},
				},
			},
			{
				"name":        "watch_insights_summary",
				"description": "Summarize personal viewing habits and top actors/studios/tags over a chosen period.",
				"arguments": []map[string]any{
					{"name": "range", "description": "30d, 90d, 365d, or all (default 30d)", "required": false},
				},
			},
			{
				"name":        "library_curation_check",
				"description": "Inspect library overview, facets, metadata gaps, scrape batches, and wishlist to produce a curation report.",
				"arguments":   []map[string]any{},
			},
			{
				"name":        "organize_movies_by_facets",
				"description": "Inspect library facets, preview topic changes with dryRun=true, apply inside a named batch, and verify diffs.",
				"arguments": []map[string]any{
					{"name": "goal", "description": "Curation goal such as tagging unorganized short films", "required": true},
				},
			},
			{
				"name":        "wishlist_triage_and_check",
				"description": "Check a batch of catalog codes against the library and wishlist, then add missing items with notes.",
				"arguments": []map[string]any{
					{"name": "codes", "description": "Comma-separated movie codes to check", "required": true},
				},
			},
			{
				"name":        "subtitle_and_visual_curation",
				"description": "Inspect movie subtitles and curated frame images to generate grounded summaries and tags.",
				"arguments": []map[string]any{
					{"name": "movieId", "description": "Target movie id", "required": true},
				},
			},
		},
	}
}

func (s *Server) handlePromptsGet(raw json.RawMessage) (map[string]any, *rpcErrorObj) {
	var params struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return nil, &rpcErrorObj{Code: -32602, Message: "prompt name is required"}
	}
	switch strings.TrimSpace(params.Name) {
	case "pick_movie_tonight":
		mood := strings.TrimSpace(params.Arguments["mood"])
		maxMin := strings.TrimSpace(params.Arguments["maxMinutes"])
		text := "Use library_overview, recommendations_get (if enabled), resume_candidates, and movies_search with playState='unwatched' to recommend 3–5 movies grounded strictly in tool results. Include app_deep_link for each pick if available."
		if mood != "" {
			text += fmt.Sprintf(" Preference: %s.", mood)
		}
		if maxMin != "" {
			text += fmt.Sprintf(" Prefer runtime <= %s minutes.", maxMin)
		}
		return promptMessages("Recommend unwatched movies", text), nil
	case "watch_insights_summary":
		rng := strings.TrimSpace(params.Arguments["range"])
		if rng == "" {
			rng = "30d"
		}
		text := fmt.Sprintf("Call insights_overview, insights_breakdown (actor, studio, tag), and watch_time_daily for range=%q, then summarize viewing habits with exact figures from tool results.", rng)
		return promptMessages("Personal watch insights summary", text), nil
	case "library_curation_check":
		text := "Inspect library_overview, library_facets, topics_list, views_list, curation_metadata_gaps, scrape_batches_list, file_recovery_list, and wishlist_search (status='pending') to produce a prioritized curation checklist."
		return promptMessages("Library curation checklist", text), nil
	case "organize_movies_by_facets":
		goal := strings.TrimSpace(params.Arguments["goal"])
		text := fmt.Sprintf("Goal: %s. First call library_facets and topics_list to understand existing vocabulary. Search candidate movies with movies_search. Call movies_batch_set_topics with dryRun=true first and summarize planned changes. Only after verifying, call changes_begin_batch, execute the batch write, close with changes_end_batch, and verify with changes_get.", goal)
		return promptMessages("Organize movies by facets", text), nil
	case "wishlist_triage_and_check":
		codes := strings.TrimSpace(params.Arguments["codes"])
		text := fmt.Sprintf("Check these codes using wishlist_check and import_check_codes: %s. Separate items already in the library, already in the wishlist, and missing. Ask before calling wishlist_add for missing items unless already requested.", codes)
		return promptMessages("Wishlist triage and code check", text), nil
	case "subtitle_and_visual_curation":
		movieID := strings.TrimSpace(params.Arguments["movieId"])
		text := fmt.Sprintf("For movieId=%q, call movies_get (include comment/files/subtitles), subtitles_list (and subtitles_read/subtitles_search if available), and frames_search + frames_get_image (detail='medium') if frames exist. Summarize grounded observations and propose tags or notes.", movieID)
		return promptMessages("Subtitle and visual curation", text), nil
	default:
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("unknown prompt: %s", params.Name)}
	}
}

func promptMessages(desc, text string) map[string]any {
	return map[string]any{
		"description": desc,
		"messages": []map[string]any{{
			"role":    "user",
			"content": map[string]any{"type": "text", "text": text},
		}},
	}
}

func formatToolResult(res core.Result, protoVersion string) map[string]any {
	encoded := string(core.ResultJSON(res))
	content := make([]map[string]any, 0, 1+len(res.Images))
	content = append(content, map[string]any{
		"type": "text",
		"text": encoded,
	})
	for _, img := range res.Images {
		if img.Base64Data == "" || img.MIMEType == "" {
			continue
		}
		content = append(content, map[string]any{
			"type":     "image",
			"data":     img.Base64Data,
			"mimeType": img.MIMEType,
		})
	}
	out := map[string]any{
		"content": content,
	}
	if !res.OK || res.Error != nil {
		out["isError"] = true
		return out
	}
	// Emit structuredContent for MCP 2025-06-18+ clients when data is a JSON object.
	if protoVersion >= "2025-06-18" && res.Data != nil {
		var probe map[string]any
		if raw, err := json.Marshal(res.Data); err == nil {
			if json.Unmarshal(raw, &probe) == nil && probe != nil {
				out["structuredContent"] = probe
			}
		}
	}
	return out
}

func toolErrorResultWithHint(code, message, hint string) map[string]any {
	return formatToolResult(core.Result{
		OK:    false,
		Error: &core.ToolError{Code: code, Message: message, Hint: hint},
	}, "")
}

func (s *Server) createSession(protoVersion string) string {
	id := "mcp_" + randomHex(16)
	now := s.now()
	if !supportedProtocolVersions[protoVersion] {
		protoVersion = DefaultProtocolVersion
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	if len(s.sessions) >= maxSessions {
		var oldestID string
		var oldestTime time.Time
		for k, st := range s.sessions {
			if oldestID == "" || st.lastSeen.Before(oldestTime) {
				oldestID = k
				oldestTime = st.lastSeen
			}
		}
		if oldestID != "" {
			delete(s.sessions, oldestID)
		}
	}
	s.sessions[id] = sessionState{lastSeen: now, protocolVersion: protoVersion}
	return id
}

func (s *Server) touchSession(id string) (string, bool) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	st, ok := s.sessions[id]
	if !ok {
		return "", false
	}
	st.lastSeen = now
	s.sessions[id] = st
	return st.protocolVersion, true
}

func (s *Server) deleteSession(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func (s *Server) pruneSessionsLocked(now time.Time) {
	cutoff := now.Add(-sessionIdleTTL)
	for id, st := range s.sessions {
		if st.lastSeen.Before(cutoff) {
			delete(s.sessions, id)
		}
	}
}

func (s *Server) allowReadRate() bool {
	now := s.now()
	cutoff := now.Add(-time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.readTimes[:0]
	for _, ts := range s.readTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	s.readTimes = kept
	if len(s.readTimes) >= s.readsPerMinute {
		return false
	}
	s.readTimes = append(s.readTimes, now)
	return true
}

func (s *Server) allowWriteRate() bool {
	limit := 60
	if s.writesPerMinute != nil {
		if v := s.writesPerMinute(); v > 0 {
			limit = v
		}
	}
	now := s.now()
	cutoff := now.Add(-time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.writeTimes[:0]
	for _, ts := range s.writeTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	s.writeTimes = kept
	if len(s.writeTimes) >= limit {
		return false
	}
	s.writeTimes = append(s.writeTimes, now)
	return true
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErrorObj struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeRPCResult(w http.ResponseWriter, id json.RawMessage, result any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	})
}

func writeRPCError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	var idVal any
	if len(id) > 0 {
		idVal = id
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      idVal,
		"error":   rpcErrorObj{Code: code, Message: message},
	})
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
