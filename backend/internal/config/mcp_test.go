package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPConfigDefaultsAndValidation(t *testing.T) {
	t.Parallel()
	cfg := DefaultMCPConfig()
	if !cfg.WriteEnabled {
		t.Fatal("MCP writes should be allowed by default")
	}
	if cfg.Enabled {
		t.Fatal("default MCP should be disabled")
	}
	if cfg.Privacy != MCPPrivacySanitized {
		t.Fatalf("default privacy = %q, want %q", cfg.Privacy, MCPPrivacySanitized)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default validate: %v", err)
	}

	badPrivacy := cfg
	badPrivacy.Privacy = "full"
	if err := badPrivacy.Validate(); err == nil {
		t.Fatal("expected full privacy to be rejected for MCP")
	}

	badHash := cfg
	badHash.TokenHash = "not-a-sha256"
	if err := badHash.Validate(); err == nil {
		t.Fatal("expected invalid tokenHash to be rejected")
	}
}

func TestMCPTokenGenerateAndVerify(t *testing.T) {
	t.Parallel()
	token, hash, hint, err := GenerateMCPToken()
	if err != nil {
		t.Fatalf("GenerateMCPToken: %v", err)
	}
	if !strings.HasPrefix(token, "cmcp_") {
		t.Fatalf("token prefix = %q", token)
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}
	if strings.Contains(hint, token) || !strings.HasPrefix(hint, "cmcp_") {
		t.Fatalf("unexpected hint %q", hint)
	}
	if !VerifyMCPToken(token, hash) {
		t.Fatal("valid token failed verification")
	}
	if VerifyMCPToken(token+"x", hash) {
		t.Fatal("tampered token passed verification")
	}
	if VerifyMCPToken("", hash) || VerifyMCPToken(token, "") {
		t.Fatal("empty token or hash passed verification")
	}
}

func TestLoadLibrarySettingsMCP(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "library-config.cfg")
	_, hash, hint, err := GenerateMCPToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["mcp"] = MCPConfig{
			MaxWritesPerBatch: 2000,
			Enabled:           true,
			Privacy:           MCPPrivacyMinimal,
			TokenHash:         hash,
			TokenHint:         hint,
			TokenSetAt:        "2026-11-29T00:00:00Z",
		}
		return nil
	}); err != nil {
		t.Fatalf("WriteLibrarySettingsMerge: %v", err)
	}
	cfg := Default()
	if err := MergeLibrarySettingsFile(&cfg, path); err != nil {
		t.Fatalf("MergeLibrarySettingsFile: %v", err)
	}
	if cfg.MCP == nil || !cfg.MCP.Enabled || cfg.MCP.WriteEnabled || cfg.MCP.Privacy != MCPPrivacyMinimal || cfg.MCP.TokenHash != hash {
		t.Fatalf("loaded MCP = %+v", cfg.MCP)
	}
	if cfg.MCP.MaxWritesPerMinute != DefaultMCPWritesPerMin || cfg.MCP.MaxWritesPerBatch != 999 {
		t.Fatalf("legacy limits = %d, %d", cfg.MCP.MaxWritesPerMinute, cfg.MCP.MaxWritesPerBatch)
	}

	if err := os.WriteFile(path, []byte(`{"mcp":{"enabled":true,"privacy":"full"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg2 := Default()
	if err := MergeLibrarySettingsFile(&cfg2, path); err == nil {
		t.Fatal("expected invalid mcp privacy to fail load")
	}
}

func TestMCPWritePreferenceOnLoad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want bool
	}{
		{"missing preference", `{"mcp":{"enabled":true}}`, true},
		{"stored opt-out", `{"mcp":{"enabled":true,"writeEnabled":false}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "library-config.cfg")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if err != nil || cfg.MCP == nil || cfg.MCP.WriteEnabled != tc.want {
				t.Fatalf("base config: MCP=%+v err=%v", cfg.MCP, err)
			}
			cfg = Default()
			if err := MergeLibrarySettingsFile(&cfg, path); err != nil || cfg.MCP == nil || cfg.MCP.WriteEnabled != tc.want {
				t.Fatalf("library config: MCP=%+v err=%v", cfg.MCP, err)
			}
		})
	}
}
