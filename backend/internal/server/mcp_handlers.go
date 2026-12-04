package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/mcp"
	"curated-backend/internal/storage"
)

// MCPProvider is implemented by app.App to serve MCP governance, snapshots, and protocol traffic.
type MCPProvider interface {
	MCPConfig() config.MCPConfig
	MCPSettings(canManage bool) contracts.MCPSettingsDTO
	UpdateMCPSettings(contracts.PatchMCPSettingsRequest) (contracts.MCPSettingsDTO, error)
	RotateMCPToken() (contracts.MCPSettingsDTO, error)
	RevokeMCPToken() (contracts.MCPSettingsDTO, error)
	ValidateMCPBearerToken(token string) bool
	MCPServer() *mcp.Server
	ListMCPSnapshotBatches(ctx context.Context, limit, offset int) (contracts.MCPSnapshotBatchListDTO, error)
	GetMCPSnapshotBatchDetail(ctx context.Context, batchID string) (contracts.MCPSnapshotBatchDetailDTO, error)
	RevertMCPSnapshotBatch(ctx context.Context, batchID, mode string, force bool) (contracts.MCPSnapshotRevertResultDTO, error)
	RevertMCPSnapshotEntry(ctx context.Context, entryID int64, force bool) (contracts.MCPSnapshotRevertResultDTO, error)
}

func (h *Handler) mcpProvider() (MCPProvider, bool) {
	p, ok := h.aiChatProvider.(MCPProvider)
	return p, ok
}

// Only a direct socket peer may use MCP. The request Host is never used to
// advertise a destination for a bearer token.
func (h *Handler) mcpLANActive() bool {
	if h.lanAccessCtl != nil {
		return h.lanAccessCtl.LANEnabled() && h.lanAccessCtl.LANListening()
	}
	return h.cfg.LANEnabled && !config.HTTPAddrIsLoopback(h.cfg.HttpAddr)
}

func (h *Handler) directMCPLANRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(peer)
	return err == nil && lanAddressAllowed(ip) && !ip.IsLoopback() && h.mcpLANActive() && !hasForwardingHeaders(r)
}

func (h *Handler) mcpLANEndpointURL(r *http.Request, path string) string {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || !lanAddressAllowed(addr.IP) || addr.IP.IsLoopback() || !h.directMCPLANRequest(r) {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: addr.String(), Path: path}).String()
}

func (h *Handler) handleMCPSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		dto := p.MCPSettings(isDirectLocalRequest(r))
		dto.LANEndpointURL = h.mcpLANEndpointURL(r, dto.EndpointPath)
		writeJSON(w, http.StatusOK, dto)
		return
	}
	var req contracts.PatchMCPSettingsRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid MCP settings")
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid MCP settings")
		return
	}
	updated, err := p.UpdateMCPSettings(req)
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleMCPRotateToken(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	updated, err := p.RotateMCPToken()
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleMCPRevokeToken(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	updated, err := p.RevokeMCPToken()
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleMCPListSnapshots(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	limit := 20
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid limit")
			return
		}
		limit = v
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 100000 {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid offset")
			return
		}
		offset = v
	}
	res, err := p.ListMCPSnapshotBatches(r.Context(), limit, offset)
	if err != nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleMCPGetSnapshotDetail(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	batchID := strings.TrimSpace(r.PathValue("batchId"))
	detail, err := p.GetMCPSnapshotBatchDetail(r.Context(), batchID)
	if err != nil {
		if errors.Is(err, storage.ErrMCPSnapshotBatchNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "snapshot batch not found")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) handleMCPRevertSnapshotBatch(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	batchID := strings.TrimSpace(r.PathValue("batchId"))
	var req contracts.MCPSnapshotRevertRequest
	if r.Body != nil {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid revert request")
			return
		}
	}
	res, err := p.RevertMCPSnapshotBatch(r.Context(), batchID, req.Mode, req.Force)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrMCPSnapshotBatchNotFound):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "snapshot batch not found")
		case errors.Is(err, storage.ErrMCPSnapshotInvalidMode):
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		default:
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleMCPRevertSnapshotEntry(w http.ResponseWriter, r *http.Request) {
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	entryID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("entryId")), 10, 64)
	if err != nil || entryID <= 0 {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid entryId")
		return
	}
	var req struct {
		Force bool `json:"force"`
	}
	if r.Body != nil {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid revert request")
			return
		}
	}
	res, err := p.RevertMCPSnapshotEntry(r.Context(), entryID, req.Force)
	if err != nil {
		if errors.Is(err, storage.ErrMCPSnapshotEntryNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "snapshot entry not found")
			return
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleMCPProtocol(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// Local clients and direct LAN peers share the same bearer-token checks.
	if !isDirectLocalRequest(r) && !h.directMCPLANRequest(r) {
		writeAppError(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "MCP requires a direct local or enabled LAN connection")
		return
	}
	// 2. Reject browser Origin headers to block cross-site webpage access to local MCP.
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		writeAppError(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "browser origin is not allowed for MCP")
		return
	}
	p, ok := h.mcpProvider()
	if !ok {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "MCP service unavailable")
		return
	}
	// 3. Explicit opt-in switch must be enabled.
	if !p.MCPConfig().Enabled {
		writeAppError(w, http.StatusForbidden, "MCP_DISABLED", "MCP is disabled in settings")
		return
	}
	// 4. Mandatory cryptographic Bearer token verification (independent of browser PIN cookies).
	token, ok := extractBearerToken(r.Header.Get("Authorization"))
	if !ok || !p.ValidateMCPBearerToken(token) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="Curated MCP"`)
		writeAppError(w, http.StatusUnauthorized, "MCP_UNAUTHORIZED", "valid MCP bearer token is required")
		return
	}
	p.MCPServer().ServeHTTP(w, r)
}

func extractBearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	return token, token != ""
}
