package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/mcp"
	"curated-backend/internal/storage"
)

type stubMCPProvider struct {
	stubAIChatProvider
	cfg      config.MCPConfig
	mcpSrv   *mcp.Server
	rawToken string
}

func newStubMCPProvider(t *testing.T) *stubMCPProvider {
	t.Helper()
	reg := core.NewRegistry()
	boolFalse := false
	if err := reg.Register(core.ToolDefinition{
		Name:         "get_library_overview",
		Description:  "Overview",
		ParamsSchema: core.Schema{Type: "object", AdditionalProperties: &boolFalse},
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Handler: func(context.Context, core.Call) (core.Result, error) {
			return core.Result{OK: true, Data: map[string]any{"movieCount": 5, "location": `C:\hidden`}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	p := &stubMCPProvider{cfg: config.DefaultMCPConfig()}
	gw := core.NewGateway(reg, nil, nil, func() core.Settings {
		return core.Settings{Disabled: true, MCPEnabled: p.cfg.Enabled, MCPWriteExposed: false}
	})
	p.mcpSrv = mcp.NewServer(gw, mcp.Options{
		SanitizeLevel: func() string {
			if p.cfg.Privacy == config.MCPPrivacyMinimal {
				return core.SanitizeMinimal
			}
			return core.SanitizeSanitized
		},
	})
	return p
}

func (s *stubMCPProvider) MCPConfig() config.MCPConfig { return s.cfg }
func (s *stubMCPProvider) MCPSettings(canManage bool) contracts.MCPSettingsDTO {
	dto := contracts.MCPSettingsDTO{
		Enabled:      s.cfg.Enabled,
		ReadOnly:     true,
		Privacy:      s.cfg.Privacy,
		HasToken:     s.cfg.TokenHash != "",
		EndpointPath: "/api/mcp",
		CanManage:    canManage,
		Tools:        []contracts.MCPToolSummaryDTO{{Name: "get_library_overview", Permission: "read"}},
	}
	if canManage {
		dto.TokenHint = s.cfg.TokenHint
	}
	return dto
}
func (s *stubMCPProvider) UpdateMCPSettings(req contracts.PatchMCPSettingsRequest) (contracts.MCPSettingsDTO, error) {
	if req.Enabled != nil {
		s.cfg.Enabled = *req.Enabled
	}
	if req.Privacy != nil {
		s.cfg.Privacy = *req.Privacy
	}
	issued := ""
	if s.cfg.Enabled && s.cfg.TokenHash == "" {
		tok, hash, hint, err := config.GenerateMCPToken()
		if err != nil {
			return contracts.MCPSettingsDTO{}, err
		}
		s.rawToken = tok
		s.cfg.TokenHash = hash
		s.cfg.TokenHint = hint
		issued = tok
	}
	dto := s.MCPSettings(true)
	dto.IssuedToken = issued
	return dto, nil
}
func (s *stubMCPProvider) RotateMCPToken() (contracts.MCPSettingsDTO, error) {
	tok, hash, hint, err := config.GenerateMCPToken()
	if err != nil {
		return contracts.MCPSettingsDTO{}, err
	}
	s.rawToken = tok
	s.cfg.TokenHash = hash
	s.cfg.TokenHint = hint
	dto := s.MCPSettings(true)
	dto.IssuedToken = tok
	return dto, nil
}
func (s *stubMCPProvider) RevokeMCPToken() (contracts.MCPSettingsDTO, error) {
	s.rawToken = ""
	s.cfg.Enabled = false
	s.cfg.TokenHash = ""
	s.cfg.TokenHint = ""
	return s.MCPSettings(true), nil
}
func (s *stubMCPProvider) ValidateMCPBearerToken(token string) bool {
	return s.cfg.Enabled && config.VerifyMCPToken(token, s.cfg.TokenHash)
}
func (s *stubMCPProvider) MCPServer() *mcp.Server { return s.mcpSrv }
func (s *stubMCPProvider) ListMCPSnapshotBatches(context.Context, int, int) (contracts.MCPSnapshotBatchListDTO, error) {
	return contracts.MCPSnapshotBatchListDTO{Items: []contracts.MCPSnapshotBatchDTO{}, Limit: 20}, nil
}
func (s *stubMCPProvider) GetMCPSnapshotBatchDetail(context.Context, string) (contracts.MCPSnapshotBatchDetailDTO, error) {
	return contracts.MCPSnapshotBatchDetailDTO{}, storage.ErrMCPSnapshotBatchNotFound
}
func (s *stubMCPProvider) RevertMCPSnapshotBatch(context.Context, string, string, bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	return contracts.MCPSnapshotRevertResultDTO{Mode: "batch", Conflicts: []contracts.MCPSnapshotConflictDTO{}}, nil
}
func (s *stubMCPProvider) RevertMCPSnapshotEntry(context.Context, int64, bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	return contracts.MCPSnapshotRevertResultDTO{Mode: "entry", Conflicts: []contracts.MCPSnapshotConflictDTO{}}, nil
}

func TestMCPProtocolSecurityAndPINIndependence(t *testing.T) {
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "mcp-auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Enable PIN lock to verify:
	// 1) /api/ai/mcp/* management endpoints STILL require PIN;
	// 2) /api/mcp enforces its own Bearer token and works for external clients even when PIN is enabled.
	if err := store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatal(err)
	}

	mcpProv := newStubMCPProvider(t)
	h := NewHandler(Deps{
		Cfg:            config.Config{HttpAddr: "127.0.0.1:8080"},
		Logger:         zap.NewNop(),
		Store:          store,
		AIChatProvider: mcpProv,
	})
	routes := h.Routes()

	// Management routes must stay locked behind PIN.
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/ai/mcp/settings"},
		{http.MethodPatch, "/api/ai/mcp/settings"},
		{http.MethodPost, "/api/ai/mcp/token/rotate"},
		{http.MethodDelete, "/api/ai/mcp/token"},
	} {
		req := httptest.NewRequest(route.method, "http://127.0.0.1:8080"+route.path, nil)
		req.RemoteAddr = "127.0.0.1:50000"
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusLocked {
			t.Fatalf("%s %s bypassed PIN: got %d", route.method, route.path, rec.Code)
		}
	}

	// Disabled MCP returns 403.
	rpcInit := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
	req.RemoteAddr = "127.0.0.1:50001"
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled MCP status = %d, want 403", rec.Code)
	}

	// Enable MCP and mint token.
	enable := true
	updated, err := mcpProv.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &enable})
	if err != nil {
		t.Fatal(err)
	}
	token := updated.IssuedToken

	// Missing or wrong bearer token returns 401.
	for _, authHeader := range []string{"", "Bearer wrong-token", "Basic abc"} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
		req.RemoteAddr = "127.0.0.1:50002"
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("auth %q status = %d, want 401", authHeader, rec.Code)
		}
	}

	// LAN access is off. Forwarded connections are also rejected.
	remoteReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
	remoteReq.RemoteAddr = "192.168.1.55:50003"
	remoteReq.Header.Set("Authorization", "Bearer "+token)
	remoteRec := httptest.NewRecorder()
	routes.ServeHTTP(remoteRec, remoteReq)
	if remoteRec.Code != http.StatusForbidden {
		t.Fatalf("remote MCP status = %d, want 403", remoteRec.Code)
	}

	forwardedReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
	forwardedReq.RemoteAddr = "127.0.0.1:50003"
	forwardedReq.Header.Set("X-Forwarded-For", "192.168.1.55")
	forwardedReq.Header.Set("Authorization", "Bearer "+token)
	forwardedRec := httptest.NewRecorder()
	routes.ServeHTTP(forwardedRec, forwardedReq)
	if forwardedRec.Code != http.StatusForbidden {
		t.Fatalf("forwarded MCP status = %d, want 403", forwardedRec.Code)
	}

	// Browser Origin header is rejected with 403 even from localhost origin.
	originReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
	originReq.RemoteAddr = "127.0.0.1:50004"
	originReq.Header.Set("Origin", "http://127.0.0.1:5173")
	originReq.Header.Set("Authorization", "Bearer "+token)
	originRec := httptest.NewRecorder()
	routes.ServeHTTP(originRec, originReq)
	if originRec.Code != http.StatusForbidden {
		t.Fatalf("browser-origin MCP status = %d, want 403", originRec.Code)
	}

	// Valid loopback request with Bearer token succeeds even while PIN lock is active.
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", strings.NewReader(rpcInit))
	okReq.RemoteAddr = "127.0.0.1:50005"
	okReq.Header.Set("Authorization", "Bearer "+token)
	okRec := httptest.NewRecorder()
	routes.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("valid MCP init status = %d body=%s", okRec.Code, okRec.Body.String())
	}
	sid := okRec.Header().Get("Mcp-Session-Id")
	if sid == "" {
		t.Fatal("expected Mcp-Session-Id header")
	}

	// Call read tool and verify path redaction.
	callBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "get_library_overview", "arguments": map[string]any{}},
	})
	callReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/mcp", bytes.NewReader(callBody))
	callReq.RemoteAddr = "127.0.0.1:50005"
	callReq.Header.Set("Authorization", "Bearer "+token)
	callReq.Header.Set("Mcp-Session-Id", sid)
	callRec := httptest.NewRecorder()
	routes.ServeHTTP(callRec, callReq)
	if callRec.Code != http.StatusOK {
		t.Fatalf("tool call status = %d body=%s", callRec.Code, callRec.Body.String())
	}
	if strings.Contains(callRec.Body.String(), "hidden") {
		t.Fatalf("location leaked in HTTP MCP response: %s", callRec.Body.String())
	}
}

func TestMCPLANConnection(t *testing.T) {
	provider := newStubMCPProvider(t)
	enabled := true
	settings, err := provider.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &enabled})
	if err != nil {
		t.Fatal(err)
	}
	lan := &stubLANAccessCtl{enabled: true, listening: true}
	h := NewHandler(Deps{Cfg: config.Config{HttpAddr: ":9123", LANEnabled: true}, Logger: zap.NewNop(), AIChatProvider: provider, LANAccessCtl: lan})
	routes := h.Routes()
	request := func(method, path, peer, token string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://192.168.1.100:9123"+path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.RemoteAddr = peer
		addr := &net.TCPAddr{IP: net.ParseIP("192.168.10.20"), Port: 9123}
		req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, addr))
		req.Header.Set("Authorization", "Bearer "+token)
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		return rec
	}
	const peer = "192.168.10.9:54321"
	const endpoint = "/api/mcp"
	const settingsPath = "/api/ai/mcp/settings"
	getSettings := func() contracts.MCPSettingsDTO {
		rec := request(http.MethodGet, settingsPath, peer, "", nil)
		var dto contracts.MCPSettingsDTO
		if rec.Code != http.StatusOK {
			t.Fatalf("settings status %d", rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
			t.Fatal(err)
		}
		return dto
	}
	dto := getSettings()
	if dto.LANEndpointURL != "http://192.168.10.20:9123/api/mcp" || dto.CanManage || dto.IssuedToken != "" || dto.TokenHint != "" {
		t.Fatal("unexpected LAN settings")
	}
	for _, tc := range []struct {
		name, peer, token string
		headers           map[string]string
		want              int
	}{
		{"direct LAN", peer, settings.IssuedToken, nil, http.StatusOK},
		{"bad token", peer, "wrong", nil, http.StatusUnauthorized},
		{"public peer", "203.0.113.1:8000", settings.IssuedToken, nil, http.StatusForbidden},
		{"forwarded", peer, settings.IssuedToken, map[string]string{"X-Forwarded-Host": "server"}, http.StatusForbidden},
		{"browser", peer, settings.IssuedToken, map[string]string{"Origin": "http://192.168.1.100:9123"}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := request(http.MethodPost, endpoint, tc.peer, tc.token, tc.headers).Code; got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
	for _, path := range []string{"/api/ai/mcp/token/rotate", "/api/ai/mcp/snapshots/example/revert"} {
		if got := request(http.MethodPost, path, peer, settings.IssuedToken, nil).Code; got != http.StatusForbidden {
			t.Fatalf("remote management %s status %d", path, got)
		}
	}
	lan.enabled = false
	if getSettings().LANEndpointURL != "" || request(http.MethodPost, endpoint, peer, settings.IssuedToken, nil).Code != http.StatusForbidden {
		t.Fatal("LAN preference disabled")
	}
	lan.enabled, lan.listening = true, false
	if getSettings().LANEndpointURL != "" || request(http.MethodPost, endpoint, peer, settings.IssuedToken, nil).Code != http.StatusForbidden {
		t.Fatal("LAN listener inactive")
	}
}

func TestAIReportQueryAllowsMCPChannel(t *testing.T) {
	q, err := parseAIReportQuery(httptest.NewRequest(http.MethodGet, "/api/ai/audit?channel=mcp", nil), true)
	if err != nil || q.Channel != "mcp" {
		t.Fatalf("query = %+v, err = %v", q, err)
	}
}
