package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"curated-backend/internal/contracts"
)

// ListAIModels queries an OpenAI-compatible catalog without running a completion.
func (a *App) ListAIModels(ctx context.Context, draft contracts.AIModelsRequest) contracts.AIModelsResponse {
	fail := func(code string) contracts.AIModelsResponse { return contracts.AIModelsResponse{ErrorCode: code} }
	base := strings.TrimRight(strings.TrimSpace(draft.BaseURL), "/")
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fail("configuration")
	}
	client, err := newAIHTTPClient(a.currentProxyConfig(), 15*time.Second)
	if err != nil {
		return fail("configuration")
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return fail("configuration")
	}
	if key := strings.TrimSpace(draft.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fail("network")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case 401, 403:
		return fail("authentication")
	case 429:
		return fail("rate_limit")
	default:
		return fail("provider_http")
	}
	// Return only IDs. Neither upstream error bodies nor credentials belong in the response.
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &catalog) != nil || catalog.Data == nil {
		return fail("invalid_response")
	}
	seen := make(map[string]bool)
	var ids []string
	for _, entry := range catalog.Data {
		if id := strings.TrimSpace(entry.ID); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return contracts.AIModelsResponse{Models: ids}
}
