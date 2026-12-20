package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

func TestMCPWriteLimitsClampAndPersist(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "library-config.cfg")
	a := &App{cfg: config.Default(), librarySettingsPath: path}
	minute, batch := 1000, 0
	updated, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{MaxWritesPerMinute: &minute, MaxWritesPerBatch: &batch})
	if err != nil {
		t.Fatal(err)
	}
	if updated.MaxWritesPerMinute != 999 || updated.MaxWritesPerBatch != 1 {
		t.Fatalf("updated limits = %d, %d", updated.MaxWritesPerMinute, updated.MaxWritesPerBatch)
	}
	reloaded := config.Default()
	if err := config.MergeLibrarySettingsFile(&reloaded, path); err != nil {
		t.Fatal(err)
	}
	if reloaded.MCP.MaxWritesPerMinute != 999 || reloaded.MCP.MaxWritesPerBatch != 1 {
		t.Fatalf("persisted limits = %d, %d", reloaded.MCP.MaxWritesPerMinute, reloaded.MCP.MaxWritesPerBatch)
	}
}

func TestMCPSettingsLifecycleAndTokenHashing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "library-config.cfg")
	a := &App{
		cfg:                 config.Default(),
		librarySettingsPath: cfgPath,
	}

	initial := a.MCPSettings(true)
	if initial.Enabled || initial.ReadOnly || !initial.WriteEnabled || initial.HasToken || initial.Privacy != config.MCPPrivacySanitized {
		t.Fatalf("initial MCPSettings = %+v", initial)
	}
	if len(initial.Tools) == 0 {
		t.Fatal("expected read-only MCP tools to be advertised")
	}
	for _, tool := range initial.Tools {
		if tool.Permission != "read" {
			t.Fatalf("non-read tool advertised: %+v", tool)
		}
	}

	// Enabling for the first time auto-mints a token and never writes plaintext to disk.
	enable := true
	updated, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &enable})
	if err != nil {
		t.Fatalf("enable MCP: %v", err)
	}
	if !updated.Enabled || !updated.HasToken || !strings.HasPrefix(updated.IssuedToken, "cmcp_") {
		t.Fatalf("enabled MCP = %+v", updated)
	}
	if !a.ValidateMCPBearerToken(updated.IssuedToken) {
		t.Fatal("newly minted MCP token failed validation")
	}
	rawDisk, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(rawDisk), updated.IssuedToken) {
		t.Fatal("plaintext MCP token was written to library-config.cfg")
	}

	// Remote view hides token metadata.
	remote := a.MCPSettings(false)
	if remote.CanManage || remote.TokenHint != "" || remote.IssuedToken != "" {
		t.Fatalf("remote settings leaked metadata: %+v", remote)
	}

	// Rotating invalidates the old token immediately.
	rotated, err := a.RotateMCPToken()
	if err != nil {
		t.Fatalf("rotate token: %v", err)
	}
	if rotated.IssuedToken == "" || rotated.IssuedToken == updated.IssuedToken {
		t.Fatalf("expected fresh token after rotation")
	}
	if a.ValidateMCPBearerToken(updated.IssuedToken) {
		t.Fatal("old token still valid after rotation")
	}
	if !a.ValidateMCPBearerToken(rotated.IssuedToken) {
		t.Fatal("new token failed validation")
	}

	// Revoking disables MCP and invalidates token.
	revoked, err := a.RevokeMCPToken()
	if err != nil {
		t.Fatalf("revoke token: %v", err)
	}
	if revoked.Enabled || !revoked.WriteEnabled || revoked.HasToken || a.ValidateMCPBearerToken(rotated.IssuedToken) {
		t.Fatalf("revoke did not disable/invalidate: %+v", revoked)
	}
}
