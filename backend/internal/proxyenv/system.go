package proxyenv

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// Capture the launching user's environment before the legacy SDK bridge changes it.
var inheritedEnvironment = environmentConfig()

func environmentConfig() httpproxy.Config {
	c := *httpproxy.FromEnvironment()
	all := os.Getenv("ALL_PROXY")
	if all == "" {
		all = os.Getenv("all_proxy")
	}
	if c.HTTPProxy == "" {
		c.HTTPProxy = all
	}
	if c.HTTPSProxy == "" {
		c.HTTPSProxy = all
	}
	return c
}

func localTarget(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || (ip != nil && ip.IsLoopback())
}

// Windows uses semicolons, macOS uses an exceptions array. Both accept wildcards.
func bypassTarget(u *url.URL, bypass string) bool {
	host := strings.ToLower(u.Hostname())
	for _, rule := range strings.FieldsFunc(strings.ToLower(bypass), func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		if rule == "<local>" && !strings.Contains(host, ".") && !strings.Contains(host, ":") {
			return true
		}
		if _, cidr, err := net.ParseCIDR(rule); err == nil && cidr.Contains(net.ParseIP(host)) {
			return true
		}
		if matched, _ := path.Match(rule, host); matched {
			return true
		}
		if matched, _ := path.Match(rule, strings.ToLower(u.Host)); matched {
			return true
		}
	}
	return false
}

// proxyListURL handles Windows single-proxy and per-protocol proxy lists.
func proxyListURL(u *url.URL, list, bypass string) (*url.URL, error) {
	if localTarget(u) || bypassTarget(u, bypass) {
		return nil, nil
	}
	var fallback string
	for _, entry := range strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ' ' }) {
		protocol, address, keyed := strings.Cut(entry, "=")
		if keyed {
			if strings.EqualFold(protocol, u.Scheme) {
				return parseSystemProxy(address, "http")
			}
			if strings.EqualFold(protocol, "socks") {
				fallback = "socks5://" + address
			}
		} else if fallback == "" {
			fallback = entry
		}
	}
	if fallback == "" {
		return nil, nil
	}
	return parseSystemProxy(fallback, "http")
}

func parseSystemProxy(address, scheme string) (*url.URL, error) {
	if !strings.Contains(address, "://") {
		address = scheme + "://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
		return nil, fmt.Errorf("invalid system proxy address")
	}
	return u, nil
}

// systemResolver is replaceable in isolated tests; production resolves on each request.
var systemResolver = platformSystemProxy

func systemProxy(req *http.Request) (*url.URL, error) {
	if localTarget(req.URL) {
		return nil, nil
	}
	return systemResolver(req)
}
