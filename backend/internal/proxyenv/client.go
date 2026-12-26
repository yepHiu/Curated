// Package proxyenv resolves Server outbound proxy policies and provides clients
// for saved settings, draft connectivity checks, and legacy SDK requests.
package proxyenv

import (
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"curated-backend/internal/config"
)

var activeProxy atomic.Pointer[config.ProxyConfig]
var dynamicTransportOnce sync.Once
var dynamicTransport atomic.Pointer[http.Transport]
var bridgeTransport atomic.Pointer[http.Transport]

// DynamicTransport returns a shared *http.Transport that resolves the active Server proxy per request.
func DynamicTransport() *http.Transport {
	dynamicTransportOnce.Do(func() {
		var tr *http.Transport
		if dt, ok := http.DefaultTransport.(*http.Transport); ok {
			tr = dt.Clone()
		} else {
			tr = &http.Transport{}
		}
		tr.Proxy = ProxyFromEnvironment
		dynamicTransport.Store(tr)
	})
	return dynamicTransport.Load()
}

func closeIdleSharedTransports() {
	if dt, ok := http.DefaultTransport.(*http.Transport); ok && dt != nil {
		dt.CloseIdleConnections()
	}
	if tr := dynamicTransport.Load(); tr != nil {
		tr.CloseIdleConnections()
	}
	if tr := bridgeTransport.Load(); tr != nil {
		tr.CloseIdleConnections()
	}
}

// ProxyFromEnvironment is the shared dynamic Server policy, including legacy SDK requests.
func ProxyFromEnvironment(request *http.Request) (*url.URL, error) {
	if cfg := activeProxy.Load(); cfg != nil {
		return resolveProxy(*cfg, request)
	}
	env := environmentConfig()
	return env.ProxyFunc()(request.URL)
}

func resolveProxy(cfg config.ProxyConfig, request *http.Request) (*url.URL, error) {
	switch cfg.EffectiveMode() {
	case config.ProxyModeDirect:
		return nil, nil
	case config.ProxyModeSystem:
		return systemProxy(request)
	case config.ProxyModeManual:
		if localTarget(request.URL) {
			return nil, nil
		}
		return buildProxyURL(cfg)
	default:
		return nil, fmt.Errorf("invalid proxy mode")
	}
}

const defaultOutboundTestTimeout = 20 * time.Second

// NewHTTPClientForProxy uses an explicit policy for draft tests and individual operations.
func NewHTTPClientForProxy(cfg config.ProxyConfig, timeout time.Duration) (*http.Client, error) {
	normalized, err := config.NormalizeProxy(cfg)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = defaultOutboundTestTimeout
	}
	dt, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("http.DefaultTransport is not *http.Transport")
	}
	tr := dt.Clone()
	tr.Proxy = func(req *http.Request) (*url.URL, error) { return resolveProxy(normalized, req) }
	return &http.Client{Transport: tr, Timeout: timeout}, nil
}
