package installmigration

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/portable"
	"curated-backend/internal/processlock"
)

type testStartupKey struct{ value string }

// StartupCommand reads the simulated current-user login command.
func (k *testStartupKey) StartupCommand() (string, error) { return k.value, nil }

// SetStringValue records the command without using the developer's registry.
func (k *testStartupKey) SetStringValue(name, value string) error {
	if name != "Curated" {
		return errors.New("unexpected startup key")
	}
	k.value = value
	return nil
}

// DeleteValue simulates rollback of the Server value only.
func (k *testStartupKey) DeleteValue(name string) error { return k.SetStringValue(name, "") }

// TestServerLoginOptIn checks active settings, ownership, lock and rollback semantics.
func TestServerLoginOptIn(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "curated.db")
	host := filepath.Join(root, "library-config.cfg")
	const active = "00d2de15-d414-45d0-8d35-e229676d82ac"
	const command = "server tray"
	_, settings := portable.Paths(base, host, active)
	if err := os.WriteFile(base+".migration.json", []byte(`{"active":"`+active+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"preserve":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	key := &testStartupKey{value: "other install"}
	if err := enableInstalledServerLogin(base, host, command, key); err == nil || key.value != "other install" {
		t.Fatal("foreign command overwritten")
	}
	key.value = ""
	lock, err := processlock.Acquire(base + ".runtime.lock")
	if err != nil {
		t.Fatal(err)
	}
	err = enableInstalledServerLogin(base, host, command, key)
	lock.Release()
	if !errors.Is(err, processlock.ErrAlreadyLocked) || key.value != "" {
		t.Fatalf("lock ignored: %v", err)
	}
	if err := enableInstalledServerLogin(base, host, command, key); err != nil {
		t.Fatal(err)
	}
	values, err := config.ReadLibrarySettingsMap(settings)
	if err != nil || values["preserve"] != true || values["launchAtLogin"] != true || key.value != command {
		t.Fatalf("settings mismatch: %v %v", values, err)
	}
	if _, err := os.Stat(host); !os.IsNotExist(err) {
		t.Fatal("inactive settings changed")
	}
	if err := os.WriteFile(settings, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, previous := range []string{"", command} {
		key.value = previous
		if err := enableInstalledServerLogin(base, host, command, key); err == nil || key.value != previous {
			t.Fatal("failed opt-in changed startup")
		}
	}
}
