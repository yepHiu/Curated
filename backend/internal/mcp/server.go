// Package mcp exposes Curated's strictly read-only agent tools, resources, and
// prompts over the MCP Streamable HTTP JSON-RPC 2.0 protocol.
// Every tool invocation passes through agent/core.Gateway with ChannelMCP and
// non-full sanitization; write tools are never advertised or callable.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// Tools excluded from MCP even though they are registered with PermissionRead:
// - UI card/finalization helpers belong only to Curated's internal chat window.
// - External scraper/URL fetch tools are withheld by default to avoid unexpected outbound traffic.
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
	WritesPerMinute func() int
	ReadsPerMinute  int
	Now             func() time.Time
}

// ToolSummary describes one tool exposed over MCP.
type ToolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Permission  string `json:"permission"`
}

// Server handles MCP Streamable HTTP requests using core.Gateway.
type Server struct {
	gateway         *core.Gateway
	serverName      string
	serverVersion   string
	sanitizeLevel   func() string
	writeEnabled    func() bool
	writesPerMinute func() int
	readsPerMinute  int
	now             func() time.Time

	mu         sync.Mutex
	sessions   map[string]time.Time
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
		writesPerMinute: writesPerMinute,
		readsPerMinute:  rpm,
		now:             now,
		sessions:        map[string]time.Time{},
	}
}

// ExposedTools returns the deterministic allowlist of read-only tools visible over MCP.
func (s *Server) ExposedTools() []ToolSummary {
	defs := s.exposedDefinitions()
	out := make([]ToolSummary, 0, len(defs))
	for _, def := range defs {
		out = append(out, ToolSummary{
			Name:        def.Name,
			Description: def.Description,
			Permission:  def.Permission,
		})
	}
	return out
}

func (s *Server) exposedDefinitions() []core.ToolDefinition {
	if s == nil || s.gateway == nil || s.gateway.Registry() == nil {
		return nil
	}
	allowWrites := s.isWriteEnabled()
	all := s.gateway.Registry().List()
	out := make([]core.ToolDefinition, 0, len(all))
	for _, def := range all {
		if isMCPReadOnlyTool(def) || (allowWrites && isMCPWriteTool(def)) {
			out = append(out, def)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Server) isWriteEnabled() bool {
	return s != nil && s.writeEnabled != nil && s.writeEnabled()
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
		newSessionID := s.createSession()
		w.Header().Set("Mcp-Session-Id", newSessionID)
		result := s.handleInitialize(req.Params)
		writeRPCResult(w, req.ID, result)
		return
	}

	if sessionID != "" {
		if !s.touchSession(sessionID) {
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
		res, rpcErr := s.handleToolsCall(r.Context(), sessionID, req.Params)
		if rpcErr != nil {
			writeRPCError(w, http.StatusOK, req.ID, rpcErr.Code, rpcErr.Message)
			return
		}
		writeRPCResult(w, req.ID, res)
	case "resources/list":
		writeRPCResult(w, req.ID, s.handleResourcesList())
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

func (s *Server) handleInitialize(raw json.RawMessage) map[string]any {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(raw, &params)
	proto := DefaultProtocolVersion
	if supportedProtocolVersions[params.ProtocolVersion] {
		proto = params.ProtocolVersion
	}
	instructions := "Curated read-only MCP server. All tools query local library metadata with filesystem paths redacted. Write and delete operations are not available."
	if s.isWriteEnabled() {
		instructions = "Curated MCP server with transactional row-level snapshot writes enabled. Filesystem paths are redacted and destructive/delete/settings operations are never exposed. Before performing a group of writes, call mcp_begin_change_batch with a clear title and call mcp_end_change_batch when finished so the user can review diffs and roll back changes in Curated."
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
		"instructions": instructions,
	}
}

func (s *Server) handleToolsList() map[string]any {
	defs := s.exposedDefinitions()
	tools := make([]map[string]any, 0, len(defs))
	for _, def := range defs {
		isRead := isMCPReadOnlyTool(def)
		tools = append(tools, map[string]any{
			"name":        def.Name,
			"description": def.Description,
			"inputSchema": def.ParamsSchema.JSONSchemaMap(),
			"annotations": map[string]any{
				"readOnlyHint":    isRead,
				"destructiveHint": false,
				"idempotentHint":  isRead,
				"openWorldHint":   false,
			},
		})
	}
	return map[string]any{"tools": tools}
}

func (s *Server) handleToolsCall(ctx context.Context, sessionID string, raw json.RawMessage) (map[string]any, *rpcErrorObj) {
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
	if isMCPReadOnlyTool(def) {
		if !s.allowReadRate() {
			return toolErrorResult("AI_RATE_LIMITED", "MCP read rate limit exceeded; retry shortly"), nil
		}
	} else if isMCPWriteTool(def) {
		if !s.isWriteEnabled() {
			return toolErrorResult("AI_TOOL_PERMISSION_DENIED", "MCP write mode is disabled in Curated Settings -> AI"), nil
		}
		if !s.allowWriteRate() {
			return toolErrorResult("AI_RATE_LIMITED", "MCP write rate limit exceeded; retry shortly"), nil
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
	return formatToolResult(result), nil
}

func (s *Server) handleResourcesList() map[string]any {
	resources := []map[string]any{
		{
			"uri":         "curated://overview",
			"name":        "Library Overview",
			"description": "Read-only summary of Curated movie/comic/photo counts and storage status (paths redacted).",
			"mimeType":    "application/json",
		},
	}
	if def, ok := s.gateway.Registry().Get("list_saved_views"); ok && isMCPReadOnlyTool(def) {
		resources = append(resources, map[string]any{
			"uri":         "curated://saved-views",
			"name":        "Saved Views",
			"description": "User's saved library filter views.",
			"mimeType":    "application/json",
		})
	}
	if def, ok := s.gateway.Registry().Get("list_topics"); ok && isMCPReadOnlyTool(def) {
		resources = append(resources, map[string]any{
			"uri":         "curated://topics",
			"name":        "Library Topics",
			"description": "Curated topics and their movie counts.",
			"mimeType":    "application/json",
		})
	}
	return map[string]any{"resources": resources}
}

func (s *Server) handleResourcesRead(ctx context.Context, sessionID string, raw json.RawMessage) (map[string]any, *rpcErrorObj) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		return nil, &rpcErrorObj{Code: -32602, Message: "uri is required"}
	}
	uri := strings.TrimSpace(params.URI)
	var toolName string
	var args json.RawMessage
	switch uri {
	case "curated://overview":
		toolName = "get_library_overview"
		args = json.RawMessage(`{}`)
	case "curated://saved-views":
		toolName = "list_saved_views"
		args = json.RawMessage(`{}`)
	case "curated://topics":
		toolName = "list_topics"
		args = json.RawMessage(`{"limit":50,"offset":0}`)
	default:
		return nil, &rpcErrorObj{Code: -32602, Message: fmt.Sprintf("unknown resource uri: %s", uri)}
	}
	def, ok := s.gateway.Registry().Get(toolName)
	if !ok || !isMCPReadOnlyTool(def) {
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

func (s *Server) handlePromptsList() map[string]any {
	return map[string]any{
		"prompts": []map[string]any{
			{
				"name":        "pick_movie_tonight",
				"description": "Recommend unwatched movies from Curated based on optional mood or max duration.",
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
				"description": "Inspect library overview, wishlist, and topics to produce a read-only curation checklist.",
				"arguments":   []map[string]any{},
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
		text := "Use Curated's read-only tools (get_library_overview, search_movies with playState='unplayed', and get_watch_history) to recommend 3–5 unwatched movies with clear reasons grounded strictly in tool results. Never invent codes or titles."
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
		text := fmt.Sprintf("Call get_insights_overview and get_insights_breakdown (dimensions actor, studio, tag) for range=%q, then summarize viewing habits clearly with exact figures from tool results.", rng)
		return promptMessages("Personal watch insights summary", text), nil
	case "library_curation_check":
		text := "Inspect get_library_overview, list_topics, list_saved_views, and search_wishlist (status='pending') to produce a read-only curation report with suggested next steps for the user to perform manually in Curated."
		return promptMessages("Read-only library curation checklist", text), nil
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

func formatToolResult(res core.Result) map[string]any {
	encoded := string(core.ResultJSON(res))
	out := map[string]any{
		"content": []map[string]any{{
			"type": "text",
			"text": encoded,
		}},
	}
	if !res.OK || res.Error != nil {
		out["isError"] = true
	}
	return out
}

func toolErrorResult(code, message string) map[string]any {
	return formatToolResult(core.Result{
		OK:    false,
		Error: &core.ToolError{Code: code, Message: message},
	})
}

func (s *Server) createSession() string {
	id := "mcp_" + randomHex(16)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	if len(s.sessions) >= maxSessions {
		// Evict oldest session to stay strictly bounded.
		var oldestID string
		var oldestTime time.Time
		for k, ts := range s.sessions {
			if oldestID == "" || ts.Before(oldestTime) {
				oldestID = k
				oldestTime = ts
			}
		}
		if oldestID != "" {
			delete(s.sessions, oldestID)
		}
	}
	s.sessions[id] = now
	return id
}

func (s *Server) touchSession(id string) bool {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSessionsLocked(now)
	if _, ok := s.sessions[id]; !ok {
		return false
	}
	s.sessions[id] = now
	return true
}

func (s *Server) deleteSession(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func (s *Server) pruneSessionsLocked(now time.Time) {
	cutoff := now.Add(-sessionIdleTTL)
	for id, ts := range s.sessions {
		if ts.Before(cutoff) {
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
