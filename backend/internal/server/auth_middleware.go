package server

import (
	"net/http"
	"strings"
)

const legacyAuthCookieName = "curated_auth"

func clearLegacyAuthCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(legacyAuthCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     legacyAuthCookieName,
				Value:    "",
				Path:     "/",
				HttpOnly: true,
				MaxAge:   -1,
				SameSite: http.SameSiteLaxMode,
			})
		}
		next.ServeHTTP(w, r)
	})
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func isAuthPublicPath(method string, path string) bool {
	if method == http.MethodOptions {
		return true
	}
	switch path {
	case "/api/health", "/api/server-info", "/api/auth/status":
		return method == http.MethodGet
	default:
		return false
	}
}
