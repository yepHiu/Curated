package proxyenv

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/config"
)

// Sync atomically publishes the Server policy. Requests never mutate OS proxy settings.
func Sync(cfg config.ProxyConfig, logger *zap.Logger) {
	normalized, err := config.NormalizeProxy(cfg)
	if err != nil {
		normalized = config.ProxyConfig{Mode: config.ProxyModeDirect}
		if logger != nil {
			logger.Warn("invalid outbound proxy configuration", zap.Error(err))
		}
	}
	activeProxy.Store(&normalized)
	closeIdleSharedTransports()
	if logger != nil {
		logger.Info("outbound proxy mode applied", zap.String("mode", normalized.Mode))
	}
}

func buildProxyURL(cfg config.ProxyConfig) (*url.URL, error) {
	raw := strings.TrimSpace(cfg.URL)
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("proxy URL must include scheme and host")
	}

	normalizeLocalHTTPProxyScheme(u)

	user := strings.TrimSpace(cfg.Username)
	pass := cfg.Password
	hasUserInURL := u.User != nil && (u.User.Username() != "" || passwordSet(u.User))
	if !hasUserInURL && (user != "" || pass != "") {
		u.User = url.UserPassword(user, pass)
	}

	return u, nil
}

func passwordSet(ui *url.Userinfo) bool {
	if ui == nil {
		return false
	}
	_, ok := ui.Password()
	return ok
}

// normalizeLocalHTTPProxyScheme fixes a common mistake: Clash/sing-box etc. expose an HTTP proxy
// (CONNECT over cleartext). Using https://127.0.0.1:port makes Go speak TLS to the proxy and
// causes errors like "proxyconnect tcp: EOF".
func redactProxyRawForLog(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User == nil {
		return raw
	}
	return u.Redacted()
}

func normalizeLocalHTTPProxyScheme(u *url.URL) {
	if u == nil || !strings.EqualFold(u.Scheme, "https") {
		return
	}
	host := strings.Trim(u.Hostname(), "[]")
	if host == "localhost" || host == "::1" {
		u.Scheme = "http"
		return
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		u.Scheme = "http"
	}
}
