package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAIGovernanceRoutesRequirePIN(t *testing.T) {
	srv, store := newAuthTestServer(t)
	if err := store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct{ method, path string }{{"GET", "/api/ai/settings"}, {"PATCH", "/api/ai/settings"}, {"GET", "/api/ai/usage"}, {"GET", "/api/ai/audit"}, {"POST", "/api/ai/cleanup"}} {
		req, _ := http.NewRequest(route.method, srv.URL+route.path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusLocked && resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s bypassed PIN: %d", route.method, route.path, resp.StatusCode)
		}
	}
}

func TestAIReportFiltersRejectInvalidQueries(t *testing.T) {
	for _, q := range []string{"days=0", "days=366", "offset=-1", "limit=101", "channel=secret", "status=anything", "days=x"} {
		if _, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?"+q, nil), false); err == nil {
			t.Errorf("accepted %s", q)
		}
	}
	q, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?days=7&channel=chat&status=failed&offset=25", nil), false)
	if err != nil || q.Days != 7 || q.Offset != 25 || q.Limit != 25 {
		t.Fatalf("query %+v %v", q, err)
	}
}

func TestAIReportAcceptsAwaitingConfirmation(t *testing.T) {
	q, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?status=needs_confirmation", nil), false)
	if err != nil || q.Status != "needs_confirmation" {
		t.Fatalf("query = %+v, %v", q, err)
	}
}

func TestAIReportSince(t *testing.T) {
	q, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?since=2026-10-16T00:00:00%2B08:00", nil), false)
	if err != nil || q.Since != "2026-10-15T16:00:00Z" {
		t.Fatalf("query %+v %v", q, err)
	}
	if _, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?since=invalid", nil), false); err == nil {
		t.Fatal("accepted invalid since")
	}
}

// TestAIUsageBreakdownQuery 校验粒度和时区，旧客户端不请求额外聚合。
func TestAIUsageBreakdownQuery(t *testing.T) {
	for _, raw := range []string{"breakdown=month", "breakdown=day&timezone=Invalid/Zone"} {
		if _, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?"+raw, nil), false); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	q, err := parseAIReportQuery(httptest.NewRequest("GET", "/api/ai/usage?breakdown=hour&timezone=Asia%2FShanghai", nil), false)
	if err != nil || q.Breakdown != "hour" || q.Location.String() != "Asia/Shanghai" {
		t.Fatalf("query %+v %v", q, err)
	}
}
