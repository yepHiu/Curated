package app

import (
	"fmt"
	"strings"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/mcp"
	"curated-backend/internal/version"
)

// MCPConfig returns the current persisted MCP configuration snapshot.
func (a *App) MCPConfig() config.MCPConfig {
	a.aiProviderMu.RLock()
	defer a.aiProviderMu.RUnlock()
	value := config.DefaultMCPConfig()
	if a.cfg.MCP != nil {
		value = *a.cfg.MCP
	}
	return value
}

// MCPServer returns the lazily initialized MCP Streamable HTTP server.
func (a *App) MCPServer() *mcp.Server {
	a.aiRT.mcpOnce.Do(func() {
		a.aiRT.mcpServer = mcp.NewServer(a.ensureToolGateway(), mcp.Options{
			ServerVersion: version.ProductVersion(),
			SanitizeLevel: func() string {
				if a.MCPConfig().Privacy == config.MCPPrivacyMinimal {
					return core.SanitizeMinimal
				}
				return core.SanitizeSanitized
			},
			WriteEnabled: func() bool {
				cfg := a.MCPConfig()
				return cfg.Enabled && cfg.WriteEnabled
			},
			ActionsEnabled: func() bool {
				cfg := a.MCPConfig()
				return cfg.Enabled && cfg.ActionsEnabled
			},
			PackEnabled: func(pack string) bool {
				return a.MCPConfig().IsPackEnabled(pack)
			},
			WritesPerMinute: func() int {
				return a.MCPConfig().MaxWritesPerMinute
			},
		})
	})
	return a.aiRT.mcpServer
}

// MCPSettings builds the settings DTO; remote callers never see token metadata.
func (a *App) MCPSettings(canManage bool) contracts.MCPSettingsDTO {
	cfg := a.MCPConfig()
	return a.buildMCPSettingsDTO(cfg, canManage, "")
}

// UpdateMCPSettings persists MCP switches, guardrails, and privacy mode. Enabling for the first
// time automatically mints a bearer token and returns it once in IssuedToken.
func (a *App) UpdateMCPSettings(req contracts.PatchMCPSettingsRequest) (contracts.MCPSettingsDTO, error) {
	if a.librarySettingsPath == "" {
		return contracts.MCPSettingsDTO{}, fmt.Errorf("library settings path not configured")
	}
	a.aiProviderMu.Lock()
	next := config.DefaultMCPConfig()
	if a.cfg.MCP != nil {
		next = *a.cfg.MCP
	}
	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.WriteEnabled != nil {
		next.WriteEnabled = *req.WriteEnabled
	}
	if req.ActionsEnabled != nil {
		next.ActionsEnabled = *req.ActionsEnabled
	}
	if req.EnabledPacks != nil {
		cleaned := make([]string, 0, len(*req.EnabledPacks))
		seen := map[string]bool{}
		for _, raw := range *req.EnabledPacks {
			p := strings.TrimSpace(raw)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			cleaned = append(cleaned, p)
		}
		if len(cleaned) > 0 && !seen[core.PackCoreCatalog] {
			cleaned = append([]string{core.PackCoreCatalog}, cleaned...)
		}
		next.EnabledPacks = cleaned
	}
	if req.MaxWritesPerMinute != nil {
		next.MaxWritesPerMinute = *req.MaxWritesPerMinute
	}
	if req.MaxWritesPerBatch != nil {
		next.MaxWritesPerBatch = *req.MaxWritesPerBatch
	}
	next.ClampWriteLimits()
	if req.Privacy != nil {
		next.Privacy = strings.TrimSpace(*req.Privacy)
	}
	issuedToken := ""
	if next.Enabled && next.TokenHash == "" {
		token, hash, hint, err := config.GenerateMCPToken()
		if err != nil {
			a.aiProviderMu.Unlock()
			return contracts.MCPSettingsDTO{}, err
		}
		issuedToken = token
		next.TokenHash = hash
		next.TokenHint = hint
		next.TokenSetAt = time.Now().UTC().Format(time.RFC3339)
	}
	if err := next.Validate(); err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	if err := config.WriteLibrarySettingsMerge(a.librarySettingsPath, func(m map[string]any) error {
		m["mcp"] = next
		return nil
	}); err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	copied := next
	a.cfg.MCP = &copied
	a.aiProviderMu.Unlock()
	return a.buildMCPSettingsDTO(next, true, issuedToken), nil
}

// RotateMCPToken replaces the MCP bearer token hash and returns the new token once.
func (a *App) RotateMCPToken() (contracts.MCPSettingsDTO, error) {
	if a.librarySettingsPath == "" {
		return contracts.MCPSettingsDTO{}, fmt.Errorf("library settings path not configured")
	}
	a.aiProviderMu.Lock()
	next := config.DefaultMCPConfig()
	if a.cfg.MCP != nil {
		next = *a.cfg.MCP
	}
	token, hash, hint, err := config.GenerateMCPToken()
	if err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	next.TokenHash = hash
	next.TokenHint = hint
	next.TokenSetAt = time.Now().UTC().Format(time.RFC3339)
	if err := next.Validate(); err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	if err := config.WriteLibrarySettingsMerge(a.librarySettingsPath, func(m map[string]any) error {
		m["mcp"] = next
		return nil
	}); err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	copied := next
	a.cfg.MCP = &copied
	a.aiProviderMu.Unlock()
	return a.buildMCPSettingsDTO(next, true, token), nil
}

// RevokeMCPToken clears the stored token hash and disables MCP immediately.
func (a *App) RevokeMCPToken() (contracts.MCPSettingsDTO, error) {
	if a.librarySettingsPath == "" {
		return contracts.MCPSettingsDTO{}, fmt.Errorf("library settings path not configured")
	}
	a.aiProviderMu.Lock()
	next := config.DefaultMCPConfig()
	if a.cfg.MCP != nil {
		next = *a.cfg.MCP
	}
	next.Enabled = false
	next.TokenHash = ""
	next.TokenHint = ""
	next.TokenSetAt = ""
	if err := config.WriteLibrarySettingsMerge(a.librarySettingsPath, func(m map[string]any) error {
		m["mcp"] = next
		return nil
	}); err != nil {
		a.aiProviderMu.Unlock()
		return contracts.MCPSettingsDTO{}, err
	}
	copied := next
	a.cfg.MCP = &copied
	a.aiProviderMu.Unlock()
	return a.buildMCPSettingsDTO(next, true, ""), nil
}

// ValidateMCPBearerToken verifies that MCP is enabled and the provided token matches the stored hash.
func (a *App) ValidateMCPBearerToken(token string) bool {
	cfg := a.MCPConfig()
	if !cfg.Enabled || cfg.TokenHash == "" {
		return false
	}
	return config.VerifyMCPToken(token, cfg.TokenHash)
}

func (a *App) buildMCPSettingsDTO(cfg config.MCPConfig, canManage bool, issuedToken string) contracts.MCPSettingsDTO {
	exposed := a.MCPServer().ExposedTools()
	tools := make([]contracts.MCPToolSummaryDTO, 0, len(exposed))
	for _, item := range exposed {
		tools = append(tools, contracts.MCPToolSummaryDTO{
			Name:        item.Name,
			Description: item.Description,
			Permission:  item.Permission,
			Pack:        item.Pack,
			Tier:        item.Tier,
		})
	}
	availablePacks := make([]string, len(core.AllMCPPacks))
	copy(availablePacks, core.AllMCPPacks)
	dto := contracts.MCPSettingsDTO{
		Enabled:            cfg.Enabled,
		ReadOnly:           !cfg.WriteEnabled,
		WriteEnabled:       cfg.WriteEnabled,
		ActionsEnabled:     cfg.ActionsEnabled,
		EnabledPacks:       cfg.EffectiveEnabledPacks(),
		AvailablePacks:     availablePacks,
		MaxWritesPerMinute: cfg.MaxWritesPerMinute,
		MaxWritesPerBatch:  cfg.MaxWritesPerBatch,
		Privacy:            cfg.Privacy,
		HasToken:           cfg.TokenHash != "",
		ServerName:         version.MCPServerName,
		EndpointPath:       "/api/mcp",
		CanManage:          canManage,
		Tools:              tools,
	}
	if canManage {
		dto.TokenHint = cfg.TokenHint
		dto.TokenSetAt = cfg.TokenSetAt
		dto.IssuedToken = issuedToken
	}
	return dto
}
