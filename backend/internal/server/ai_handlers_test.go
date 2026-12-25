package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
)

type stubAIActionProvider struct{}

func (*stubAIActionProvider) ListAIModels(_ context.Context, draft contracts.AIModelsRequest) contracts.AIModelsResponse {
	if draft.BaseURL == "https://example.org/v1" && draft.APIKey == "draft" {
		return contracts.AIModelsResponse{Models: []string{"demo"}}
	}
	return contracts.AIModelsResponse{ErrorCode: "configuration"}
}

func TestAIProviderModelsEndpoint(t *testing.T) {
	server := newAIHandler(t, &stubAIActionProvider{}, nil)
	resp, err := http.Post(server.URL+"/api/ai/provider/models", "application/json", strings.NewReader(`{"baseUrl":"https://example.org/v1","apiKey":"draft"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got contracts.AIModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || len(got.Models) != 1 || got.Models[0] != "demo" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("missing models", err)
	}
}

func (s *stubAIActionProvider) TestAIProvider(_ context.Context, override *contracts.AIProviderSettingsDTO) contracts.AIProviderTestResponse {
	if override != nil && override.BaseURL == "" {
		return contracts.AIProviderTestResponse{OK: false, Message: "missing baseUrl"}
	}
	return contracts.AIProviderTestResponse{OK: true, LatencyMs: 12}
}

func (s *stubAIActionProvider) RunAIAction(_ context.Context, name string, req contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error) {
	switch name {
	case "polish_comment", "translate_summary", "translate_title", "insights_narrative":
	default:
		return contracts.AIActionPreviewDTO{}, fmt.Errorf("unknown action")
	}
	return contracts.AIActionPreviewDTO{
		Action:       name,
		Name:         "save_movie_comment",
		SessionID:    "act_stub",
		OriginalText: req.Body,
		ProposedText: "polished",
		ConfirmToken: "cfm_stub",
		Arguments:    json.RawMessage(`{"movieId":"m1","body":"polished"}`),
		Changes:      []contracts.AIConfirmChangeDTO{{Path: "comment.body", Before: req.Body, After: "polished"}},
	}, nil
}

func (s *stubAIActionProvider) ApplyAITool(_ context.Context, req contracts.AIToolApplyRequest) (contracts.AIToolApplyDTO, error) {
	if req.ConfirmToken == "" {
		return contracts.AIToolApplyDTO{}, fmt.Errorf("confirm token is required")
	}
	return contracts.AIToolApplyDTO{OK: true, Name: req.Name, Data: map[string]any{"body": "saved"}}, nil
}

type stubAISettingsController struct {
	current contracts.AIProviderSettingsDTO
	patches []contracts.PatchAIProviderSettings
}

func (s *stubAISettingsController) AIProviderSettings() contracts.AIProviderSettingsDTO {
	return s.current
}

func (s *stubAISettingsController) SetAIProviderSettingsPatch(p contracts.PatchAIProviderSettings) error {
	s.patches = append(s.patches, p)
	if p.BaseURL != nil {
		s.current.BaseURL = *p.BaseURL
	}
	if p.Model != nil {
		s.current.Model = *p.Model
	}
	if p.APIKey != nil {
		s.current.APIKey = *p.APIKey
	}
	return nil
}

func newAIHandler(t *testing.T, actions *stubAIActionProvider, settings *stubAISettingsController) *httptest.Server {
	t.Helper()
	deps := Deps{Logger: zap.NewNop()}
	if actions != nil {
		deps.AIActionProvider = actions
	}
	if settings != nil {
		deps.AISettingsCtl = settings
	}
	server := httptest.NewServer(NewHandler(deps).Routes())
	t.Cleanup(server.Close)
	return server
}

func TestRetiredChatRoutesUnavailable(t *testing.T) {
	h := NewHandler(Deps{Logger: zap.NewNop(), AIActionProvider: &stubAIActionProvider{}}).Routes()
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/ai/chat"}, {"POST", "/api/ai/sessions"}, {"GET", "/api/ai/sessions"},
		{"GET", "/api/ai/sessions/old"}, {"DELETE", "/api/ai/sessions/old"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s still handled: %d", tc.method, tc.path, w.Code)
		}
	}
}

func TestAIProviderTestEndpoint(t *testing.T) {
	t.Parallel()
	server := newAIHandler(t, &stubAIActionProvider{}, nil)

	resp, err := http.Post(server.URL+"/api/ai/provider/test", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got contracts.AIProviderTestResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !got.OK {
		t.Fatalf("persisted-config test = %+v, want ok", got)
	}

	resp2, err := http.Post(server.URL+"/api/ai/provider/test", "application/json",
		strings.NewReader(`{"provider":{"baseUrl":"","model":"m"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var got2 contracts.AIProviderTestResponse
	if err := json.NewDecoder(resp2.Body).Decode(&got2); err != nil {
		t.Fatal(err)
	}
	if got2.OK || got2.Message == "" {
		t.Fatalf("draft test = %+v, want ok=false with message", got2)
	}
}

func TestSettingsExposeAndPatchAIProvider(t *testing.T) {
	t.Parallel()
	settings := &stubAISettingsController{current: contracts.AIProviderSettingsDTO{Kind: "openai-compatible"}}
	server := newSettingsCuratedExportFormatTestServer(t, Deps{
		OrganizeLibraryCtl:  stubOrganizeCtl{},
		AutoLibraryWatchCtl: stubAutoWatchCtl{},
		MetadataScrapeCtl:   stubMetadataCtl{},
		AISettingsCtl:       settings,
	})

	resp, err := http.Get(server.URL + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var dto contracts.SettingsDTO
	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		t.Fatal(err)
	}
	if dto.AIProvider.Kind != "openai-compatible" {
		t.Fatalf("default AIProvider.Kind = %q", dto.AIProvider.Kind)
	}

	patch, err := http.NewRequest(http.MethodPatch, server.URL+"/api/settings",
		strings.NewReader(`{"aiProvider":{"baseUrl":"http://127.0.0.1:11434/v1","model":"qwen3"}}`))
	if err != nil {
		t.Fatal(err)
	}
	patchResp, err := server.Client().Do(patch)
	if err != nil {
		t.Fatal(err)
	}
	defer patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d", patchResp.StatusCode)
	}
	if len(settings.patches) != 1 || settings.patches[0].BaseURL == nil || *settings.patches[0].BaseURL != "http://127.0.0.1:11434/v1" {
		t.Fatalf("patches = %+v", settings.patches)
	}
	if settings.current.Model != "qwen3" {
		t.Fatalf("updated model = %q", settings.current.Model)
	}
}

func TestAIActionAndConfirm(t *testing.T) {
	t.Parallel()
	server := newAIHandler(t, &stubAIActionProvider{}, nil)
	defer server.Close()

	resp, err := server.Client().Post(server.URL+"/api/ai/actions/polish_comment", "application/json",
		strings.NewReader(`{"movieId":"m1","body":"slow"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("action status = %d", resp.StatusCode)
	}
	var preview contracts.AIActionPreviewDTO
	if err := json.NewDecoder(resp.Body).Decode(&preview); err != nil {
		t.Fatal(err)
	}
	if preview.ConfirmToken != "cfm_stub" || preview.Name != "save_movie_comment" {
		t.Fatalf("preview = %+v", preview)
	}

	apply, err := server.Client().Post(server.URL+"/api/ai/confirm", "application/json",
		strings.NewReader(`{"sessionId":"act_stub","name":"save_movie_comment","confirmToken":"cfm_stub","arguments":{"movieId":"m1","body":"polished"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer apply.Body.Close()
	if apply.StatusCode != http.StatusOK {
		t.Fatalf("confirm status = %d", apply.StatusCode)
	}
}
