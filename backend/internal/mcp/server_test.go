package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/version"
)

type spyAudit struct {
	mu      sync.Mutex
	records []core.AuditRecord
}

func (s *spyAudit) RecordInvocation(_ context.Context, rec core.AuditRecord) error {
	s.mu.Lock()
	s.records = append(s.records, rec)
	s.mu.Unlock()
	return nil
}

func newTestMCPServer(t *testing.T, sanitize string, rpm int) (*Server, *spyAudit) {
	t.Helper()
	reg := core.NewRegistry()
	boolFalse := false
	mustReg := func(def core.ToolDefinition) {
		if err := reg.Register(def); err != nil {
			t.Fatal(err)
		}
	}
	mustReg(core.ToolDefinition{
		Name:         "library_overview",
		Description:  "Overview",
		ParamsSchema: core.Schema{Type: "object", AdditionalProperties: &boolFalse},
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		Handler: func(context.Context, core.Call) (core.Result, error) {
			return core.Result{OK: true, Data: map[string]any{
				"movieCount": 12,
				"title":      "Private Title",
				"location":   `D:\private\movie.mp4`,
			}}, nil
		},
	})
	mustReg(core.ToolDefinition{
		Name:         core.PresentMoviesName,
		Description:  "UI only",
		ParamsSchema: core.Schema{Type: "object", AdditionalProperties: &boolFalse},
		Permission:   core.PermissionRead,
		Domain:       core.DomainPresent,
		Handler:      func(context.Context, core.Call) (core.Result, error) { return core.Result{OK: true}, nil },
	})
	mustReg(core.ToolDefinition{
		Name:         core.GetSourcePageName,
		Description:  "External page",
		ParamsSchema: core.Schema{Type: "object", AdditionalProperties: &boolFalse},
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Handler:      func(context.Context, core.Call) (core.Result, error) { return core.Result{OK: true}, nil },
	})
	mustReg(core.ToolDefinition{
		Name:         core.SaveMovieCommentName,
		Description:  "Write comment",
		ParamsSchema: core.Schema{Type: "object", AdditionalProperties: &boolFalse},
		Permission:   core.PermissionWritePreview,
		Domain:       core.DomainUserWrite,
		Handler:      func(context.Context, core.Call) (core.Result, error) { return core.Result{OK: true}, nil },
		Apply:        func(context.Context, core.Call) (core.Result, error) { return core.Result{OK: true}, nil },
	})

	audit := &spyAudit{}
	gw := core.NewGateway(reg, core.NewConfirmStore(), audit, func() core.Settings {
		return core.Settings{Disabled: true, MCPEnabled: true, MCPWriteExposed: false}
	})
	srv := NewServer(gw, Options{
		ServerVersion:  "1.0.0",
		SanitizeLevel:  func() string { return sanitize },
		ReadsPerMinute: rpm,
	})
	return srv, audit
}

func doRPC(t *testing.T, srv http.Handler, sessionID string, payload any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response (%d): %v body=%s", rec.Code, err, rec.Body.String())
		}
	}
	return rec, out
}

func TestMCPInitializeListCallAndReadOnlyBoundary(t *testing.T) {
	t.Parallel()
	srv, audit := newTestMCPServer(t, core.SanitizeSanitized, 60)

	// Initialize creates a session.
	rec, resp := doRPC(t, srv, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2025-03-26"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("init status = %d", rec.Code)
	}
	sid := rec.Header().Get("Mcp-Session-Id")
	if !strings.HasPrefix(sid, "mcp_") {
		t.Fatalf("missing Mcp-Session-Id header: %q", sid)
	}
	result := resp["result"].(map[string]any)
	wantName := "curated-dev-mcp"
	if version.Channel == "release" {
		wantName = "Curated-mcp"
	}
	if got := result["serverInfo"].(map[string]any)["name"]; got != wantName {
		t.Fatalf("serverInfo.name = %q, want %q", got, wantName)
	}
	if result["protocolVersion"] != "2025-03-26" {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}

	// Notification returns 202 with empty body.
	notifRec, _ := doRPC(t, srv, sid, map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if notifRec.Code != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", notifRec.Code)
	}

	// tools/list only exposes safe read-only local query tools.
	_, listResp := doRPC(t, srv, sid, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	tools := listResp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("expected exactly 1 safe tool, got %d: %+v", len(tools), tools)
	}
	tool := tools[0].(map[string]any)
	if tool["name"] != "library_overview" {
		t.Fatalf("unexpected tool: %+v", tool)
	}
	ann := tool["annotations"].(map[string]any)
	if ann["readOnlyHint"] != true || ann["destructiveHint"] != false {
		t.Fatalf("unexpected annotations: %+v", ann)
	}

	// Calling write tool or excluded tool is rejected.
	for _, forbidden := range []string{core.SaveMovieCommentName, core.PresentMoviesName, core.GetSourcePageName, "delete_movie"} {
		_, errResp := doRPC(t, srv, sid, map[string]any{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "tools/call",
			"params":  map[string]any{"name": forbidden, "arguments": map[string]any{}},
		})
		if errResp["error"] == nil {
			t.Fatalf("forbidden tool %q succeeded: %+v", forbidden, errResp)
		}
	}

	// Calling allowed read tool strips filesystem location and records audit under channel "mcp".
	_, callResp := doRPC(t, srv, sid, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params":  map[string]any{"name": "library_overview", "arguments": map[string]any{}},
	})
	callResult := callResp["result"].(map[string]any)
	if callResult["isError"] == true {
		t.Fatalf("unexpected tool error: %+v", callResult)
	}
	text := callResult["content"].([]any)[0].(map[string]any)["text"].(string)
	if strings.Contains(text, "location") || strings.Contains(text, `D:\private`) {
		t.Fatalf("filesystem path leaked in MCP output: %s", text)
	}
	if !strings.Contains(text, `"movieCount":12`) {
		t.Fatalf("missing movieCount: %s", text)
	}

	audit.mu.Lock()
	defer audit.mu.Unlock()
	if len(audit.records) != 1 || audit.records[0].Channel != core.ChannelMCP || audit.records[0].ToolName != "library_overview" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}

func TestMCPMinimalSanitizeResourcesPromptsAndRateLimit(t *testing.T) {
	t.Parallel()
	srv, _ := newTestMCPServer(t, core.SanitizeMinimal, 2)
	now := time.Now()
	srv.now = func() time.Time { return now }

	// Minimal privacy strips title as well as location.
	_, res := doRPC(t, srv, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "curated://overview"},
	})
	text := res["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)["text"].(string)
	if strings.Contains(text, "Private Title") || strings.Contains(text, "location") {
		t.Fatalf("minimal projection leaked title or path: %s", text)
	}

	// Second call succeeds, third call hits rate limit.
	_, call2 := doRPC(t, srv, "", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "library_overview", "arguments": map[string]any{}},
	})
	if call2["result"].(map[string]any)["isError"] == true {
		t.Fatalf("call 2 should pass: %+v", call2)
	}
	_, call3 := doRPC(t, srv, "", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "library_overview", "arguments": map[string]any{}},
	})
	if call3["result"].(map[string]any)["isError"] != true {
		t.Fatalf("call 3 should be rate limited: %+v", call3)
	}

	// Prompts list & get work without hitting tool rate limit.
	_, prompts := doRPC(t, srv, "", map[string]any{"jsonrpc": "2.0", "id": 4, "method": "prompts/list"})
	if len(prompts["result"].(map[string]any)["prompts"].([]any)) != 6 {
		t.Fatalf("unexpected prompts: %+v", prompts)
	}
	_, prompt := doRPC(t, srv, "", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "prompts/get",
		"params": map[string]any{"name": "pick_movie_tonight", "arguments": map[string]any{"maxMinutes": "90"}},
	})
	if prompt["error"] != nil {
		t.Fatalf("prompts/get failed: %+v", prompt)
	}

	// GET returns 405 Allow: POST, DELETE.
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/mcp", nil))
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getRec.Code)
	}
}
