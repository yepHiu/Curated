package config

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"curated-backend/internal/agent/core"
)

const (
	MCPPrivacySanitized      = "sanitized"
	MCPPrivacyMinimal        = "minimal"
	mcpTokenPrefix           = "cmcp_"
	DefaultMCPWritesPerMin   = 60
	minMCPWriteLimit         = 1
	maxMCPWriteLimit         = 999
	DefaultMCPWritesPerBatch = 200
)

// MCPConfig controls the external MCP endpoint and its snapshot-guarded write permission.
// Only the SHA-256 hash of the bearer token is persisted; plaintext tokens are never written to disk.
type MCPConfig struct {
	Enabled            bool     `json:"enabled"`
	WriteEnabled       bool     `json:"writeEnabled"`
	ActionsEnabled     bool     `json:"actionsEnabled"`
	EnabledPacks       []string `json:"enabledPacks,omitempty"`
	MaxWritesPerMinute int      `json:"maxWritesPerMinute"`
	MaxWritesPerBatch  int      `json:"maxWritesPerBatch"`
	Privacy            string   `json:"privacy"`
	TokenHash          string   `json:"tokenHash,omitempty"`
	TokenHint          string   `json:"tokenHint,omitempty"`
	TokenSetAt         string   `json:"tokenSetAt,omitempty"`
}

func DefaultMCPConfig() MCPConfig {
	return MCPConfig{
		Enabled:            false,
		WriteEnabled:       true,
		ActionsEnabled:     false,
		MaxWritesPerMinute: DefaultMCPWritesPerMin,
		MaxWritesPerBatch:  DefaultMCPWritesPerBatch,
		Privacy:            MCPPrivacySanitized,
	}
}

// EffectiveEnabledPacks returns the deduplicated list of enabled packs.
// An empty EnabledPacks slice means all packs are enabled (still gated by Beta and tier switches).
// core.PackCoreCatalog is always included so basic discovery cannot be bricked.
func (c MCPConfig) EffectiveEnabledPacks() []string {
	if len(c.EnabledPacks) == 0 {
		out := make([]string, len(core.AllMCPPacks))
		copy(out, core.AllMCPPacks)
		return out
	}
	allowed := map[string]bool{}
	for _, p := range core.AllMCPPacks {
		allowed[p] = true
	}
	seen := map[string]bool{core.PackCoreCatalog: true}
	out := []string{core.PackCoreCatalog}
	for _, raw := range c.EnabledPacks {
		p := strings.TrimSpace(raw)
		if p == "" || !allowed[p] || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// IsPackEnabled reports whether a tool belonging to pack should be exposed.
// Tools with an empty pack are treated as part of core.PackCoreCatalog.
func (c MCPConfig) IsPackEnabled(pack string) bool {
	p := strings.TrimSpace(pack)
	if p == "" || p == core.PackCoreCatalog {
		return true
	}
	if len(c.EnabledPacks) == 0 {
		return true
	}
	for _, item := range c.EnabledPacks {
		if strings.TrimSpace(item) == p {
			return true
		}
	}
	return false
}

func (c *MCPConfig) ClampWriteLimits() {
	c.MaxWritesPerMinute = min(maxMCPWriteLimit, max(minMCPWriteLimit, c.MaxWritesPerMinute))
	c.MaxWritesPerBatch = min(maxMCPWriteLimit, max(minMCPWriteLimit, c.MaxWritesPerBatch))
}

func (c MCPConfig) Validate() error {
	if c.Privacy != MCPPrivacySanitized && c.Privacy != MCPPrivacyMinimal {
		return fmt.Errorf("privacy must be sanitized or minimal")
	}
	if c.MaxWritesPerMinute < minMCPWriteLimit || c.MaxWritesPerMinute > maxMCPWriteLimit {
		return fmt.Errorf("maxWritesPerMinute must be between %d and %d", minMCPWriteLimit, maxMCPWriteLimit)
	}
	if c.MaxWritesPerBatch < minMCPWriteLimit || c.MaxWritesPerBatch > maxMCPWriteLimit {
		return fmt.Errorf("maxWritesPerBatch must be between %d and %d", minMCPWriteLimit, maxMCPWriteLimit)
	}
	if len(c.EnabledPacks) > 0 {
		allowed := map[string]bool{}
		for _, p := range core.AllMCPPacks {
			allowed[p] = true
		}
		for _, raw := range c.EnabledPacks {
			p := strings.TrimSpace(raw)
			if !allowed[p] {
				return fmt.Errorf("unknown MCP pack %q", raw)
			}
		}
	}
	if c.TokenHash != "" {
		if len(c.TokenHash) != sha256.Size*2 {
			return fmt.Errorf("tokenHash must be a 64-char hex sha256 digest")
		}
		if _, err := hex.DecodeString(c.TokenHash); err != nil {
			return fmt.Errorf("tokenHash must be valid hex")
		}
	}
	return nil
}

// GenerateMCPToken creates a fresh random bearer token, its SHA-256 hex digest, and a redacted UI hint.
func GenerateMCPToken() (token, hash, hint string, err error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", "", fmt.Errorf("generate mcp token: %w", err)
	}
	secret := hex.EncodeToString(raw[:])
	token = mcpTokenPrefix + secret
	hash = HashMCPToken(token)
	hint = mcpTokenPrefix + "••••" + secret[len(secret)-4:]
	return token, hash, hint, nil
}

// HashMCPToken returns the lowercase SHA-256 hex digest of a bearer token.
func HashMCPToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

// VerifyMCPToken performs constant-time verification of a bearer token against a stored hex SHA-256 digest.
func VerifyMCPToken(token, storedHash string) bool {
	trimmed := strings.TrimSpace(token)
	stored := strings.ToLower(strings.TrimSpace(storedHash))
	if trimmed == "" || len(stored) != sha256.Size*2 {
		return false
	}
	computed := HashMCPToken(trimmed)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(stored)) == 1
}
