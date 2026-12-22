package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/browserheaders"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scraper/metatube"
)

func (h *Handler) handlePingProvider(w http.ResponseWriter, r *http.Request) {
	var req contracts.PingProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.Warn("invalid ping provider request body", zap.Error(err))
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Invalid request body")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Provider name is required")
		return
	}

	// Verify provider exists
	found := false
	for _, p := range h.providerHealthChecker.ListProviders() {
		if strings.EqualFold(p, name) {
			found = true
			name = p // Use the canonical name from the list
			break
		}
	}
	if !found {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeProviderNotFound, "Provider not found: "+name)
		return
	}

	status, latencyMs, err := h.providerHealthChecker.CheckProviderHealth(r.Context(), name)
	if err != nil {
		h.logger.Warn("provider health check failed", zap.String("provider", name), zap.Error(err))
	}

	dto := contracts.ProviderHealthDTO{
		Name:      name,
		Status:    contracts.ProviderHealthStatus(status),
		LatencyMs: latencyMs,
	}
	if err != nil {
		dto.Message = err.Error()
		dto.ErrorCategory = classifyProviderHealthError(err)
	}
	h.enrichProviderHealthRuntime(&dto)

	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handlePingAllProviders(w http.ResponseWriter, r *http.Request) {
	providers := h.providerHealthChecker.ListProviders()
	results := make([]contracts.ProviderHealthDTO, 0, len(providers))

	okCount := 0
	failCount := 0

	for _, name := range providers {
		status, latencyMs, err := h.providerHealthChecker.CheckProviderHealth(r.Context(), name)
		dto := contracts.ProviderHealthDTO{
			Name:      name,
			Status:    contracts.ProviderHealthStatus(status),
			LatencyMs: latencyMs,
		}
		if err != nil {
			dto.Message = err.Error()
			dto.ErrorCategory = classifyProviderHealthError(err)
			failCount++
		} else if status == "ok" {
			okCount++
		}
		h.enrichProviderHealthRuntime(&dto)
		results = append(results, dto)
	}

	writeJSON(w, http.StatusOK, contracts.PingAllProvidersResponse{
		Providers: results,
		Total:     len(providers),
		OK:        okCount,
		Fail:      failCount,
	})
}

func (h *Handler) enrichProviderHealthRuntime(dto *contracts.ProviderHealthDTO) {
	if dto == nil {
		return
	}
	checker, ok := h.providerHealthChecker.(*metatube.Service)
	if !ok {
		return
	}
	snap := checker.ProviderRuntimeHealth(dto.Name)
	if dto.ErrorCategory == "" {
		dto.ErrorCategory = snap.ErrorCategory
	}
	dto.CooldownUntil = snap.CooldownUntil
	dto.ConsecutiveFailures = snap.ConsecutiveFailures
	dto.AvgLatencyMs = snap.AvgLatencyMs
}

func classifyProviderHealthError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "lookup "):
		return "dns_failure"
	case strings.Contains(msg, "timeout"):
		return "connect_timeout"
	case strings.Contains(msg, "tls"):
		return "tls_failure"
	case strings.Contains(msg, "restricted"), strings.Contains(msg, "geo"), strings.Contains(msg, "region"):
		return "region_restricted"
	case strings.Contains(msg, "forbidden"), strings.Contains(msg, "referer"), strings.Contains(msg, "hotlink"):
		return "hotlink_denied"
	case strings.Contains(msg, "no results"):
		return "provider_empty_result"
	default:
		return "provider_invalid_content"
	}
}

func (h *Handler) handleProxyPingJavbus(w http.ResponseWriter, r *http.Request) {
	h.handleProxyPingURL(w, r, "https://www.javbus.com/")
}

func (h *Handler) handleProxyPingGoogle(w http.ResponseWriter, r *http.Request) {
	h.handleProxyPingURL(w, r, "https://www.google.com/")
}

// handleProxyPingURL GETs targetURL using optional body.proxy or persisted proxy (same contract as ping-javbus).
func (h *Handler) handleProxyPingURL(w http.ResponseWriter, r *http.Request, targetURL string) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "Method not allowed")
		return
	}

	var req contracts.ProxyJavBusPingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		h.logger.Warn("invalid proxy outbound ping body", zap.Error(err))
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "Invalid request body")
		return
	}

	var cfg config.ProxyConfig
	if req.Proxy != nil {
		cfg = config.ProxyConfig{
			Mode:     req.Proxy.Mode,
			Enabled:  req.Proxy.Enabled,
			URL:      strings.TrimSpace(req.Proxy.URL),
			Username: strings.TrimSpace(req.Proxy.Username),
			Password: req.Proxy.Password,
		}
	} else {
		if h.proxyCtl == nil {
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "proxy settings not available")
			return
		}
		cfg = h.proxyCtl.Proxy()
	}

	normalized, err := config.NormalizeProxy(cfg)
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, err.Error())
		return
	}

	// 与设置页「测试 JavBus / Google 连通」一致：超过 5s 即视为超时失败
	const proxyOutboundPingTimeout = 5 * time.Second
	client, err := proxyenv.NewHTTPClientForProxy(normalized, proxyOutboundPingTimeout)
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
			OK:      false,
			Message: err.Error(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), proxyOutboundPingTimeout)
	defer cancel()

	start := time.Now()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{OK: false, Message: err.Error()})
		return
	}
	httpReq.Header.Set("User-Agent", browserheaders.UserAgentChrome120)
	httpReq.Header.Set("Accept", browserheaders.AcceptLikeChrome)

	resp, err := client.Do(httpReq)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
			OK:        false,
			LatencyMs: latencyMs,
			Message:   err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 64*1024)

	ok := resp.StatusCode < 500
	msg := ""
	if !ok {
		msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	writeJSON(w, http.StatusOK, contracts.ProxyJavBusPingResponse{
		OK:         ok,
		LatencyMs:  latencyMs,
		HTTPStatus: resp.StatusCode,
		Message:    msg,
	})
}
