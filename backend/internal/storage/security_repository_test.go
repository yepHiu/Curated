package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newSecurityTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "security.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return store
}

func parseSecurityTestTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("time.Parse(%q) error = %v", value, err)
	}
	return parsed
}

func TestSecuritySettingsDefaultDisabled(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	settings, err := store.GetAppSecuritySettings(context.Background())
	if err != nil {
		t.Fatalf("GetAppSecuritySettings() error = %v", err)
	}

	if settings.PINEnabled {
		t.Fatal("PINEnabled = true, want false by default")
	}
	if settings.SessionTTLMinutes != 60 {
		t.Fatalf("SessionTTLMinutes = %d, want 60", settings.SessionTTLMinutes)
	}
	if !settings.LANRequiresPIN {
		t.Fatal("LANRequiresPIN = false, want true by default")
	}
	if !settings.LockOnRestart {
		t.Fatal("LockOnRestart = false, want true by default")
	}
}

func TestSecuritySetPINStoresHashWithoutPlaintext(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	if err := store.SetAppPIN(context.Background(), "1234"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}

	settings, err := store.GetAppSecuritySettings(context.Background())
	if err != nil {
		t.Fatalf("GetAppSecuritySettings() error = %v", err)
	}
	if !settings.PINEnabled {
		t.Fatal("PINEnabled = false, want true after SetAppPIN")
	}
	if settings.PINHash == "" || settings.PINSalt == "" || settings.PINKDF == "" {
		t.Fatalf("expected hash, salt, and kdf; got hash=%q salt=%q kdf=%q", settings.PINHash, settings.PINSalt, settings.PINKDF)
	}
	if settings.PINHash == "1234" || settings.PINSalt == "1234" {
		t.Fatalf("security settings stored plaintext PIN: %+v", settings)
	}
	if settings.PINLength != 4 {
		t.Fatalf("PINLength = %d, want 4", settings.PINLength)
	}

	ok, err := store.VerifyAppPIN(context.Background(), "1234")
	if err != nil {
		t.Fatalf("VerifyAppPIN(correct) error = %v", err)
	}
	if !ok {
		t.Fatal("VerifyAppPIN(correct) = false, want true")
	}
	ok, err = store.VerifyAppPIN(context.Background(), "654321")
	if err != nil {
		t.Fatalf("VerifyAppPIN(wrong) error = %v", err)
	}
	if ok {
		t.Fatal("VerifyAppPIN(wrong) = true, want false")
	}
}

func TestSecurityVerifyPINBackfillsMissingPINLength(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	if err := store.SetAppPIN(context.Background(), "1234"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}
	if _, err := store.db.Exec(`UPDATE app_security_settings SET pin_length = 0 WHERE id = 1`); err != nil {
		t.Fatalf("clear pin_length: %v", err)
	}

	ok, err := store.VerifyAppPIN(context.Background(), "1234")
	if err != nil {
		t.Fatalf("VerifyAppPIN() error = %v", err)
	}
	if !ok {
		t.Fatal("VerifyAppPIN() = false, want true")
	}
	settings, err := store.GetAppSecuritySettings(context.Background())
	if err != nil {
		t.Fatalf("GetAppSecuritySettings() error = %v", err)
	}
	if settings.PINLength != 4 {
		t.Fatalf("PINLength = %d, want 4 after successful legacy unlock", settings.PINLength)
	}
}

func TestSecurityTrustedForeverSessionHasNoExpiry(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	session, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ClientKey:      "client-a",
		UserAgent:      "test-browser",
		IP:             "127.0.0.1",
		TrustedForever: true,
		TTLMinutes:     15,
		Now:            parseSecurityTestTime(t, "2026-05-15T10:00:00Z"),
	})
	if err != nil {
		t.Fatalf("CreateAuthSession() error = %v", err)
	}
	if session.ID == "" {
		t.Fatal("expected generated session ID")
	}
	if session.PublicID == "" || session.PublicID == session.ID {
		t.Fatalf("PublicID = %q, want a separate non-secret identifier", session.PublicID)
	}
	if !session.TrustedForever {
		t.Fatal("TrustedForever = false, want true")
	}
	if session.ExpiresAt != "" {
		t.Fatalf("ExpiresAt = %q, want empty for trusted forever", session.ExpiresAt)
	}

	valid, ok, err := store.GetValidAuthSession(context.Background(), session.ID, parseSecurityTestTime(t, "2036-05-15T10:00:00Z"))
	if err != nil {
		t.Fatalf("GetValidAuthSession() error = %v", err)
	}
	if !ok {
		t.Fatal("trusted forever session should still be valid without expiry")
	}
	if valid.ID != session.ID || !valid.TrustedForever {
		t.Fatalf("valid session = %+v, want trusted session %q", valid, session.ID)
	}
}

func TestSecurityListsAndRevokesTrustedSessionsByPublicID(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	now := time.Now().UTC()
	current, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ID:             "current-secret-token",
		ClientKey:      "current-client",
		TrustedForever: true,
		Now:            now,
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ID:             "other-secret-token",
		ClientKey:      "other-client",
		TrustedForever: true,
		Now:            now.Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	regular, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ID:        "regular-secret-token",
		ClientKey: "regular-client",
		Now:       now,
	})
	if err != nil {
		t.Fatal(err)
	}

	sessions, err := store.ListTrustedAuthSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("trusted sessions = %+v, want 2", sessions)
	}
	if sessions[0].ID != current.ID || sessions[1].ID != other.ID {
		t.Fatalf("trusted session order = %+v", sessions)
	}

	revoked, err := store.RevokeTrustedAuthSessionByPublicID(context.Background(), other.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Fatal("expected other trusted session to be revoked")
	}
	if _, ok, err := store.GetValidAuthSession(context.Background(), other.ID, now); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("revoked trusted session is still valid")
	}

	third, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ID:             "third-secret-token",
		ClientKey:      "third-client",
		TrustedForever: true,
		Now:            now,
	})
	if err != nil {
		t.Fatal(err)
	}
	count, err := store.RevokeOtherTrustedAuthSessions(context.Background(), current.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("revoked other trusted sessions = %d, want 1", count)
	}
	if _, ok, err := store.GetValidAuthSession(context.Background(), current.ID, now); err != nil {
		t.Fatal(err)
	} else if !ok {
		t.Fatal("current trusted session should remain valid")
	}
	if _, ok, err := store.GetValidAuthSession(context.Background(), third.ID, now); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("other trusted session should be revoked")
	}
	if _, ok, err := store.GetValidAuthSession(context.Background(), regular.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	} else if !ok {
		t.Fatal("regular session should not be affected by trusted-session revocation")
	}
}

func TestSecurityRegularSessionExtendsExpiryOnActivity(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	start := parseSecurityTestTime(t, "2026-05-15T10:00:00Z")
	session, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ClientKey:  "regular-client",
		TTLMinutes: 15,
		Now:        start,
	})
	if err != nil {
		t.Fatalf("CreateAuthSession() error = %v", err)
	}

	activityAt := start.Add(10 * time.Minute)
	active, ok, err := store.GetValidAuthSession(context.Background(), session.ID, activityAt)
	if err != nil {
		t.Fatalf("GetValidAuthSession(activity) error = %v", err)
	}
	if !ok {
		t.Fatal("session should still be valid before idle timeout")
	}
	if active.LastSeenAt != nowRFC3339(activityAt) {
		t.Fatalf("LastSeenAt = %q, want %q", active.LastSeenAt, nowRFC3339(activityAt))
	}
	if active.ExpiresAt != nowRFC3339(activityAt.Add(15*time.Minute)) {
		t.Fatalf("ExpiresAt = %q, want idle expiry %q", active.ExpiresAt, nowRFC3339(activityAt.Add(15*time.Minute)))
	}

	_, ok, err = store.GetValidAuthSession(context.Background(), session.ID, activityAt.Add(14*time.Minute))
	if err != nil {
		t.Fatalf("GetValidAuthSession(after extension) error = %v", err)
	}
	if !ok {
		t.Fatal("session should remain valid after activity extends idle expiry")
	}
}

func TestSecurityStartupPolicyKeepsTrustedForeverSessions(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	if err := store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}
	now := parseSecurityTestTime(t, "2026-05-15T10:00:00Z")
	regular, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ClientKey:  "regular-client",
		TTLMinutes: 60,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("CreateAuthSession(regular) error = %v", err)
	}
	trusted, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ClientKey:      "trusted-client",
		TTLMinutes:     60,
		TrustedForever: true,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("CreateAuthSession(trusted) error = %v", err)
	}

	if err := store.ApplyAuthStartupPolicy(context.Background()); err != nil {
		t.Fatalf("ApplyAuthStartupPolicy() error = %v", err)
	}

	if _, ok, err := store.GetValidAuthSession(context.Background(), regular.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("GetValidAuthSession(regular) error = %v", err)
	} else if ok {
		t.Fatal("regular session should be revoked on startup")
	}
	if _, ok, err := store.GetValidAuthSession(context.Background(), trusted.ID, now.Add(365*24*time.Hour)); err != nil {
		t.Fatalf("GetValidAuthSession(trusted) error = %v", err)
	} else if !ok {
		t.Fatal("trusted forever session should survive startup lock")
	}
}

// TestSecurityDisablePINClearsSecretAndRevokesSessions 确认关闭 PIN 会清空哈希并撤销会话。
func TestSecurityDisablePINClearsSecretAndRevokesSessions(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	if err := store.SetAppPIN(context.Background(), "1234"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}
	now := time.Now().UTC()
	session, err := store.CreateAuthSession(context.Background(), CreateAuthSessionInput{
		ClientKey:      "disable-client",
		TrustedForever: true,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("CreateAuthSession() error = %v", err)
	}

	disabled := false
	settings, err := store.PatchAppSecuritySettings(context.Background(), AppSecuritySettingsPatch{
		PINEnabled: &disabled,
	})
	if err != nil {
		t.Fatalf("PatchAppSecuritySettings() error = %v", err)
	}
	if settings.PINEnabled {
		t.Fatal("PINEnabled = true, want false after disable")
	}
	if settings.PINHash != "" || settings.PINSalt != "" || settings.PINKDF != "" || settings.PINLength != 0 {
		t.Fatalf("expected cleared PIN secret, got %+v", settings)
	}

	if _, ok, err := store.GetValidAuthSession(context.Background(), session.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("GetValidAuthSession() error = %v", err)
	} else if ok {
		t.Fatal("session should be revoked when PIN is disabled")
	}

	ok, err := store.VerifyAppPIN(context.Background(), "1234")
	if err != nil {
		t.Fatalf("VerifyAppPIN() error = %v", err)
	}
	if ok {
		t.Fatal("VerifyAppPIN() = true, want false after disable")
	}
}

// TestSecurityCannotEnablePINWithoutSecret 确认没有已存哈希时不能只把 pinEnabled 设为 true。
func TestSecurityCannotEnablePINWithoutSecret(t *testing.T) {
	t.Parallel()

	store := newSecurityTestStore(t)
	enabled := true
	_, err := store.PatchAppSecuritySettings(context.Background(), AppSecuritySettingsPatch{
		PINEnabled: &enabled,
	})
	if !errors.Is(err, ErrPINSecretMissing) {
		t.Fatalf("PatchAppSecuritySettings() error = %v, want ErrPINSecretMissing", err)
	}
}

func TestClearRetiredPINDataScrubsLegacyPINAndSessions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newSecurityTestStore(t)
	if err := store.SetAppPIN(ctx, "123456"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}
	now := time.Now().UTC()
	if _, err := store.CreateAuthSession(ctx, CreateAuthSessionInput{
		ClientKey:  "regular-client",
		TTLMinutes: 60,
		Now:        now,
	}); err != nil {
		t.Fatalf("CreateAuthSession(regular) error = %v", err)
	}
	if _, err := store.CreateAuthSession(ctx, CreateAuthSessionInput{
		ClientKey:      "trusted-client",
		TTLMinutes:     60,
		TrustedForever: true,
		Now:            now,
	}); err != nil {
		t.Fatalf("CreateAuthSession(trusted) error = %v", err)
	}

	if err := store.ClearRetiredPINData(ctx); err != nil {
		t.Fatalf("ClearRetiredPINData() error = %v", err)
	}

	settings, err := store.GetAppSecuritySettings(ctx)
	if err != nil {
		t.Fatalf("GetAppSecuritySettings() error = %v", err)
	}
	if settings.PINEnabled || settings.PINHash != "" || settings.PINSalt != "" || settings.PINKDF != "" || settings.PINLength != 0 {
		t.Fatalf("expected retired PIN data to be scrubbed, got %+v", settings)
	}
	var sessionCount int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM auth_sessions`).Scan(&sessionCount); err != nil {
		t.Fatalf("count auth_sessions error = %v", err)
	}
	if sessionCount != 0 {
		t.Fatalf("auth_sessions count = %d, want 0", sessionCount)
	}

	updatedAt := settings.UpdatedAt
	time.Sleep(1100 * time.Millisecond)
	if err := store.ClearRetiredPINData(ctx); err != nil {
		t.Fatalf("second ClearRetiredPINData() error = %v", err)
	}
	after, err := store.GetAppSecuritySettings(ctx)
	if err != nil {
		t.Fatalf("GetAppSecuritySettings() after second cleanup error = %v", err)
	}
	if after.UpdatedAt != updatedAt {
		t.Fatalf("updated_at changed on idempotent no-op: before=%s after=%s", updatedAt, after.UpdatedAt)
	}
}
