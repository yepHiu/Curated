package config

import (
	"path/filepath"
	"testing"
)

func TestProxyModeCompatibilityAndPersistence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		input   ProxyConfig
		want    string
		invalid bool
	}{
		{"legacy direct", ProxyConfig{}, "direct", false},
		{"legacy manual", ProxyConfig{Enabled: true, URL: "http://localhost:7897"}, "manual", false},
		{"system without URL", ProxyConfig{Mode: "system"}, "system", false},
		{"mode wins", ProxyConfig{Mode: "direct", Enabled: true, URL: "http://stale:7897"}, "direct", false},
		{"invalid", ProxyConfig{Mode: "invalid"}, "", true},
		{"missing manual URL", ProxyConfig{Mode: "manual"}, "", true},
		{"bad scheme", ProxyConfig{Mode: "manual", URL: "file:///tmp/proxy"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeProxy(tc.input)
			if tc.invalid {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil || got.Mode != tc.want || got.Enabled != (tc.want != "direct") {
				t.Fatalf("got %+v %v", got, err)
			}
			filename := filepath.Join(t.TempDir(), "library-config.cfg")
			if err := WriteLibrarySettingsMerge(filename, func(m map[string]any) error { m["proxy"] = got; return nil }); err != nil {
				t.Fatal(err)
			}
			var restored Config
			if err := MergeLibrarySettingsFile(&restored, filename); err != nil {
				t.Fatal(err)
			}
			if restored.Proxy != got {
				t.Fatalf("roundtrip %+v != %+v", restored.Proxy, got)
			}
		})
	}
}
