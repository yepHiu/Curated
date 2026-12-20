package server

import (
	"context"
	"curated-backend/internal/contracts"
	"net/http/httptest"
	"strings"
	"testing"
)

type captureStub struct {
	stubPersonalInsightsProvider
	enabled bool
}

func (s *captureStub) GetCaptureInsights(context.Context, string, string) (contracts.CaptureInsights, error) {
	return contracts.CaptureInsights{Enabled: s.enabled}, nil
}
func (s *captureStub) SetCaptureRecommendations(_ context.Context, v bool) error {
	s.enabled = v
	return nil
}
func TestCapturePermission(t *testing.T) {
	p := &captureStub{}
	handler := NewHandler(Deps{PersonalInsightsProvider: p}).Routes()
	for _, tc := range []struct {
		body   string
		local  bool
		status int
	}{{"{}", true, 400}, {`{"enabled":true}`, false, 403}, {`{"enabled":true}`, true, 200}} {
		req := httptest.NewRequest("PUT", "http://localhost/api/insights/captures/recommendations", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		if tc.local {
			req.RemoteAddr = "127.0.0.1:8000"
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.status || p.enabled != (tc.status == 200) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	req := httptest.NewRequest("GET", "http://localhost/api/insights/captures?range=all", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"canEdit":false`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
