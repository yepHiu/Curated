package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	ProxyModeDirect = "direct"
	ProxyModeSystem = "system"
	ProxyModeManual = "manual"
)

// EffectiveMode preserves the behavior of configurations written before Mode existed.
func (p ProxyConfig) EffectiveMode() string {
	if p.Mode != "" {
		return p.Mode
	}
	if p.Enabled {
		return ProxyModeManual
	}
	return ProxyModeDirect
}

// NormalizeProxy makes Mode authoritative and keeps Enabled for older clients.
func NormalizeProxy(p ProxyConfig) (ProxyConfig, error) {
	p.Mode = p.EffectiveMode()
	p.Enabled = p.Mode != ProxyModeDirect
	switch p.Mode {
	case ProxyModeDirect, ProxyModeSystem:
		p.URL, p.Username, p.Password = "", "", ""
	case ProxyModeManual:
		p.URL = strings.TrimSpace(p.URL)
		u, err := url.Parse(p.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return ProxyConfig{}, fmt.Errorf("manual proxy requires a valid HTTP, HTTPS or SOCKS5 URL")
		}
		if u.Port() != "" {
			port, err := strconv.Atoi(u.Port())
			if err != nil || port < 1 || port > 65535 {
				return ProxyConfig{}, fmt.Errorf("proxy port must be between 1 and 65535")
			}
		}
	default:
		return ProxyConfig{}, fmt.Errorf("proxy.mode must be direct, system or manual")
	}
	return p, nil
}
