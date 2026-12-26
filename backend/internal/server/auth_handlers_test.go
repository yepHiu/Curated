package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func newAuthTestServer(t *testing.T) (*httptest.Server, *storage.SQLiteStore) {
	t.Helper()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	h := NewHandler(Deps{
		Cfg:    config.Config{},
		Logger: zap.NewNop(),
		Store:  store,
	})
	srv := httptest.NewServer(h.Routes())
	t.Cleanup(srv.Close)
	return srv, store
}

func decodeAuthJSON[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var dto T
	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	return dto
}

func TestAuthStatusAlwaysUnlockedEvenWithLegacyPINEnabled(t *testing.T) {
	t.Parallel()
	srv, store := newAuthTestServer(t)
	if err := store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}

	resp, err := http.Get(srv.URL + "/api/auth/status")
	if err != nil {
		t.Fatalf("GET /api/auth/status error = %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	dto := decodeAuthJSON[contracts.AuthStatusDTO](t, resp)
	if dto.PINEnabled || !dto.Unlocked || dto.SetupRequired || dto.PINLength != 0 {
		t.Fatalf("auth status = %+v, want unlocked with PIN disabled", dto)
	}
}

func TestLegacyPINEnabledDoesNotBlockAPIRoutes(t *testing.T) {
	t.Parallel()
	srv, store := newAuthTestServer(t)
	if err := store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatalf("SetAppPIN() error = %v", err)
	}

	for _, path := range []string{"/api/settings", "/api/library/movies"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s error = %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusLocked {
			t.Fatalf("GET %s returned 423 Locked with retired PIN lock", path)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestRetiredAuthMutationRoutesAreUnavailable(t *testing.T) {
	t.Parallel()
	srv, _ := newAuthTestServer(t)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/auth/setup-pin"},
		{http.MethodPost, "/api/auth/unlock"},
		{http.MethodPost, "/api/auth/change-pin"},
		{http.MethodPost, "/api/auth/lock"},
		{http.MethodPatch, "/api/auth/settings"},
		{http.MethodGet, "/api/auth/sessions"},
		{http.MethodDelete, "/api/auth/sessions/abc"},
		{http.MethodPost, "/api/auth/sessions/revoke-others"},
	} {
		req, err := http.NewRequest(tc.method, srv.URL+tc.path, http.NoBody)
		if err != nil {
			t.Fatalf("NewRequest(%s %s) error = %v", tc.method, tc.path, err)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("Do(%s %s) error = %v", tc.method, tc.path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status = %d, want 404 or 405", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestLegacyAuthCookieClearedOnAnyRequest(t *testing.T) {
	t.Parallel()
	srv, _ := newAuthTestServer(t)

	for _, path := range []string{"/api/settings", "/api/auth/status"} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatalf("NewRequest(%s) error = %v", path, err)
		}
		req.AddCookie(&http.Cookie{Name: legacyAuthCookieName, Value: "legacy-token", Path: "/"})
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("GET %s error = %v", path, err)
		}
		_ = resp.Body.Close()

		var cleared *http.Cookie
		for _, cookie := range resp.Cookies() {
			if cookie.Name == legacyAuthCookieName {
				cleared = cookie
				break
			}
		}
		if cleared == nil {
			t.Fatalf("GET %s did not emit clearing %s cookie", path, legacyAuthCookieName)
		}
		if cleared.Value != "" || cleared.MaxAge >= 0 || !cleared.HttpOnly || cleared.Path != "/" {
			t.Fatalf("GET %s clearing cookie = %+v, want empty HttpOnly MaxAge<0 Path=/", path, cleared)
		}
	}

	resp, err := http.Get(srv.URL + "/api/settings")
	if err != nil {
		t.Fatalf("GET /api/settings error = %v", err)
	}
	_ = resp.Body.Close()
	for _, cookie := range resp.Cookies() {
		if cookie.Name == legacyAuthCookieName {
			t.Fatalf("unexpected %s cookie when request had no legacy cookie: %+v", legacyAuthCookieName, cookie)
		}
	}
}
