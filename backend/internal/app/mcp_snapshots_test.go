package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// TestMCPWriteEndToEndWithSnapshotRollbackAndChannelIsolation exercises a real MCP session in both permission modes.
func TestMCPWriteEndToEndWithSnapshotRollbackAndChannelIsolation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(dir, "curated.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	defer func() { _ = store.Close() }()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Seed one movie for MCP write testing.
	seeded, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-seed",
		Path:     filepath.Join(dir, "MCP-101.mp4"),
		FileName: "MCP-101.mp4",
		Number:   "MCP-101",
	})
	if err != nil {
		t.Fatalf("seed movie: %v", err)
	}
	movieID := seeded.MovieID
	origDetail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("original movie detail: %v", err)
	}

	cfgPath := filepath.Join(dir, "library-config.cfg")
	a := &App{
		cfg:                 config.Default(),
		store:               store,
		librarySettingsPath: cfgPath,
	}

	// Enable MCP without specifying a write preference.
	tTrue := true
	if _, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &tTrue}); err != nil {
		t.Fatalf("enable MCP: %v", err)
	}
	srv := a.MCPServer()

	rpcCall := func(sessionID, method string, params any) (map[string]any, string) {
		t.Helper()
		payload := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", method, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", method, err)
		}
		return out, rec.Header().Get("Mcp-Session-Id")
	}

	_, sid := rpcCall("", "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if sid == "" {
		t.Fatal("missing Mcp-Session-Id")
	}
	// Check channel isolation even when specialist actions are enabled and writable.
	policy := a.AIGovernanceSettings()
	policy.Enabled = true
	if err := a.SetAIGovernanceSettings(policy); err != nil {
		t.Fatal(err)
	}
	actionDenied := a.ensureToolGateway().Invoke(ctx, core.Call{
		Name:      "mcp_set_movie_comment",
		Channel:   core.ChannelAction,
		SessionID: "action-1",
		Args:      json.RawMessage(`{"movieId":"mcp-movie-1","body":"bypass"}`),
	})
	if actionDenied.OK || actionDenied.Error == nil {
		t.Fatalf("ChannelAction should never invoke PermissionSnapshotWrite, got %+v", actionDenied)
	}

	// Run a real named batch of writes over MCP JSON-RPC.
	beginResp, _ := rpcCall(sid, "tools/call", map[string]any{
		"name":      "mcp_begin_change_batch",
		"arguments": map[string]any{"title": "Cursor curation pass"},
	})
	if isErr, _ := beginResp["result"].(map[string]any)["isError"].(bool); isErr {
		t.Fatalf("begin batch failed: %+v", beginResp)
	}

	updResp, _ := rpcCall(sid, "tools/call", map[string]any{
		"name": "mcp_update_movie_user_data",
		"arguments": map[string]any{
			"movieId":     movieID,
			"favorite":    true,
			"userRating":  4.5,
			"userTitle":   "Curated Title",
			"addUserTags": []string{"MustWatch"},
		},
	})
	if isErr, _ := updResp["result"].(map[string]any)["isError"].(bool); isErr {
		t.Fatalf("update movie failed: %+v", updResp)
	}

	commentResp, _ := rpcCall(sid, "tools/call", map[string]any{
		"name":      "mcp_set_movie_comment",
		"arguments": map[string]any{"movieId": movieID, "body": "Curated via MCP"},
	})
	if isErr, _ := commentResp["result"].(map[string]any)["isError"].(bool); isErr {
		t.Fatalf("set comment failed: %+v", commentResp)
	}

	endResp, _ := rpcCall(sid, "tools/call", map[string]any{
		"name":      "mcp_end_change_batch",
		"arguments": map[string]any{},
	})
	if isErr, _ := endResp["result"].(map[string]any)["isError"].(bool); isErr {
		t.Fatalf("end batch failed: %+v", endResp)
	}

	// Verify changes took effect in DB.
	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("GetMovieDetail: %v", err)
	}
	if !detail.IsFavorite || detail.Title != "Curated Title" {
		t.Fatalf("expected updated movie detail, got %+v", detail)
	}
	c, _ := store.GetMovieComment(ctx, movieID)
	if c.Body != "Curated via MCP" {
		t.Fatalf("expected updated comment, got %q", c.Body)
	}

	// An already connected client loses its write tools as soon as the user opts out.
	allowWrites := false
	settings, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{WriteEnabled: &allowWrites})
	if err != nil || !settings.ReadOnly {
		t.Fatalf("disable writes: readOnly=%t err=%v", settings.ReadOnly, err)
	}
	for _, tool := range settings.Tools {
		if tool.Permission != core.PermissionRead {
			t.Fatalf("write tool still advertised: %s", tool.Name)
		}
	}
	checkReadOnlyCurationSession(t, a, sid, movieID, rpcCall)
	deniedResp, _ := rpcCall(sid, "tools/call", map[string]any{
		"name":      "mcp_set_movie_comment",
		"arguments": map[string]any{"movieId": movieID, "body": "should fail"},
	})
	resultMap, _ := deniedResp["result"].(map[string]any)
	if isErr, _ := resultMap["isError"].(bool); !isErr {
		t.Fatalf("expected error calling write tool while writeEnabled=false, got %+v", deniedResp)
	}

	// List batches, inspect detail, and roll back the entire batch!
	batches, err := a.ListMCPSnapshotBatches(ctx, 10, 0)
	if err != nil || len(batches.Items) != 1 || batches.Items[0].ChangeCount != 2 || batches.Items[0].Title != "Cursor curation pass" {
		t.Fatalf("unexpected batches: err=%v items=%+v", err, batches)
	}
	revertRes, err := a.RevertMCPSnapshotBatch(ctx, batches.Items[0].ID, "batch", false)
	if err != nil || revertRes.RevertedCount != 2 || len(revertRes.Conflicts) != 0 {
		t.Fatalf("unexpected revert result: err=%v res=%+v", err, revertRes)
	}

	// Verify movie and comment returned to exact original state.
	restored, err := store.GetMovieDetail(ctx, movieID)
	if err != nil {
		t.Fatalf("GetMovieDetail after revert: %v", err)
	}
	if restored.IsFavorite || restored.Title != origDetail.Title || len(restored.UserTags) != 0 {
		t.Fatalf("movie not restored: %+v", restored)
	}
	cAfter, _ := store.GetMovieComment(ctx, movieID)
	if cAfter.Body != "" {
		t.Fatalf("comment not cleared after revert: %q", cAfter.Body)
	}
}

// checkReadOnlyCurationSession verifies discovery, redaction, and all five curation workflows over JSON-RPC.
func checkReadOnlyCurationSession(t *testing.T, a *App, sid, movieID string, rpcCall func(string, string, any) (map[string]any, string)) {
	t.Helper()
	ctx := context.Background()
	// Validate advertised schemas and projected responses with writes disabled.
	view, err := a.CreateSavedView(ctx, "All movies", contracts.SavedViewFiltersV1{SchemaVersion: 1, Mode: "library"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.UpsertPlaybackProgress(ctx, movieID, 600, 900); err != nil {
		t.Fatal(err)
	}
	privacy := "minimal"
	if _, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Privacy: &privacy}); err != nil {
		t.Fatal(err)
	}
	listed, _ := rpcCall(sid, "tools/list", map[string]any{})
	advertised := map[string]bool{}
	for _, raw := range listed["result"].(map[string]any)["tools"].([]any) {
		tool := raw.(map[string]any)
		advertised[tool["name"].(string)] = tool["annotations"].(map[string]any)["readOnlyHint"] == true
	}
	for _, test := range []struct {
		name  string
		args  map[string]any
		field string
		want  any
	}{
		{"run_saved_view", map[string]any{"viewId": view.ID}, "total", float64(1)},
		{"get_topic_organization_status", map[string]any{"includeIssues": true}, "unorganized", float64(1)},
		{"list_resume_candidates", map[string]any{"maxRemainingMinutes": 5}, "remainingSec", float64(300)},
		{"list_metadata_gaps", map[string]any{"field": "summary"}, "total", float64(1)},
		{"preview_movie_topic_changes", map[string]any{"movieIds": []string{movieID}, "addTopics": []string{"Mystery"}}, "wouldChangeCount", float64(1)},
	} {
		if !advertised[test.name] {
			t.Fatalf("missing read-only tool %s", test.name)
		}
		reply, _ := rpcCall(sid, "tools/call", map[string]any{"name": test.name, "arguments": test.args})
		payload := reply["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
		var result core.Result
		if err := json.Unmarshal([]byte(payload), &result); err != nil || !result.OK || strings.Contains(payload, filepath.Dir(a.librarySettingsPath)) || strings.Contains(payload, `"title":`) {
			t.Fatalf("%s: %s", test.name, payload)
		}
		data := result.Data.(map[string]any)["source"].(map[string]any)
		switch test.name {
		case "get_topic_organization_status":
			data = data["stats"].(map[string]any)
		case "list_resume_candidates":
			items := data["items"].([]any)
			if len(items) != 1 {
				t.Fatalf("expected one unfinished file: %s", payload)
			}
			data = items[0].(map[string]any)
		}
		if data[test.field] != test.want {
			t.Fatalf("%s: %s", test.name, payload)
		}
	}
}
