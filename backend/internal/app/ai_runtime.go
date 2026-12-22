package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/mcp"
	"curated-backend/internal/storage"
)

type aiRuntime struct {
	runsMu     sync.Mutex
	activeRuns map[string]context.CancelFunc
	applyMu    sync.Mutex
	once       sync.Once
	gateway    *core.Gateway
	mcpOnce    sync.Once
	mcpServer  *mcp.Server
}

type agentAuditSink struct {
	store *storage.SQLiteStore
}

func (s agentAuditSink) RecordInvocation(ctx context.Context, rec core.AuditRecord) error {
	if run, ok := ctx.Value(aiRunContextKey{}).(*aiRunObservation); ok {
		run.row.ToolCalls++
		run.row.SessionID = rec.SessionID
		if rec.ErrorCode != "" && run.row.ErrorCode == "" {
			run.row.ErrorCode = rec.ErrorCode
		}
	}
	if s.store == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.store.InsertAIToolInvocation(
		ctx,
		rec.Channel,
		rec.SessionID,
		rec.ToolName,
		rec.Permission,
		"", // New audit records contain metadata only, never user text or arguments.
		rec.Result,
		rec.ErrorCode,
		rec.DurationMs,
	)
}

func (a *App) ensureToolGateway() *core.Gateway {
	a.aiRT.once.Do(func() {
		reg := core.NewRegistry()
		if err := tools.RegisterQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent query tools failed")
		}
		if err := tools.RegisterExtendedQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent extended query tools failed")
		}
		if err := tools.RegisterCurationTools(reg, a.store); err != nil && a.logger != nil {
			a.logger.Warn("register library curation tools failed")
		}
		if err := tools.RegisterBookQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent book query tools failed")
		}
		gw := core.NewGateway(reg, core.NewConfirmStore(), agentAuditSink{store: a.store}, func() core.Settings {
			cfg := a.AIGovernanceSettings()
			mcpCfg := a.MCPConfig()
			return core.Settings{
				Disabled:         !cfg.Enabled,
				ReadOnly:         cfg.ReadOnly,
				GlobalWriteLimit: true,
				MCPEnabled:       mcpCfg.Enabled,
				MCPWriteExposed:  mcpCfg.Enabled && mcpCfg.WriteEnabled,
				MCPActionExposed: mcpCfg.Enabled && mcpCfg.ActionsEnabled,
				WritePerMinute:   cfg.WritePerMinute,
			}
		})
		if err := tools.RegisterWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent write tools failed")
		}
		if err := tools.RegisterBookWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent book write tools failed")
		}
		if err := tools.RegisterBookMetadataTool(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register book metadata tool failed")
		}
		if err := tools.RegisterMCPWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register mcp snapshot write tools failed")
		}
		if err := tools.RegisterMCPv2Tools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register mcp v2 tools failed")
		}
		a.aiRT.gateway = gw
	})
	return a.aiRT.gateway
}

func sanitizeModeForProvider(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Hostname() == "" {
		return core.SanitizeSanitized
	}
	host := u.Hostname()
	if host == "localhost" || host == "::1" {
		return core.SanitizeFull
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return core.SanitizeFull
	}
	return core.SanitizeSanitized
}

func newAgentID(prefix string) string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return prefix + "fallback"
	}
	return prefix + hex.EncodeToString(buf[:])
}
