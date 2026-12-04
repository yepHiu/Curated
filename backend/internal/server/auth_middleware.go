package server

import (
	"net/http"
	"strings"

	"curated-backend/internal/contracts"
)

func (h *Handler) withAuthLock(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h == nil || h.store == nil || !isAPIPath(r.URL.Path) || isAuthPublicPath(r.Method, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// 插件提交/成员状态入口受联动开关控制，不授予其他 API 权限。
		if r.Method == http.MethodPost && wishlistIntegrationPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// MCP 协议入口检查直连本机或已启用的 LAN，并强制校验独立 Bearer Token，不授予其他 API 权限。
		if r.URL.Path == "/api/mcp" {
			next.ServeHTTP(w, r)
			return
		}
		settings, err := h.store.GetAppSecuritySettings(r.Context())
		if err != nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to read auth settings")
			return
		}
		if !settings.PINEnabled {
			next.ServeHTTP(w, r)
			return
		}

		if _, ok, err := h.authSessionFromRequest(r); err != nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to validate auth session")
			return
		} else if ok {
			next.ServeHTTP(w, r)
			return
		}

		writeAppError(w, http.StatusLocked, contracts.ErrorCodeAuthLocked, "Curated is locked")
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
	case "/api/health", "/api/server-info":
		return method == http.MethodGet
	case "/api/auth/status":
		return method == http.MethodGet
	case "/api/auth/setup-pin":
		return method == http.MethodPost
	case "/api/auth/unlock":
		return method == http.MethodPost
	case "/api/auth/lock":
		return method == http.MethodPost
	default:
		return false
	}
}
