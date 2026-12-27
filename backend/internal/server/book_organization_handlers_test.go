package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

type bookOrganizationStub struct {
	started   int
	reviewErr error
}

func (s *bookOrganizationStub) StartBookOrganization(_ context.Context, req contracts.BookOrganizationRequest) (contracts.BookOrganizationJob, error) {
	s.started++
	return contracts.BookOrganizationJob{ID: "job", Kind: req.Kind, Total: len(req.BookIDs), Status: "queued"}, nil
}
func (*bookOrganizationStub) ControlBookOrganization(context.Context, string, string) error {
	return nil
}
func (s *bookOrganizationStub) ReviewBookOrganization(context.Context, string, contracts.BookOrganizationReview) error {
	return s.reviewErr
}

func TestBookOrganizationSubmissionLocalAndStrict(t *testing.T) {
	stub := &bookOrganizationStub{}
	h := &Handler{bookOrganization: stub}
	handler := localServerManagement(h.handleBookOrganizations)
	for _, tc := range []struct {
		host, remote, body string
		want               int
	}{
		{"localhost", "127.0.0.1:1234", `{"kind":"comic","bookIds":["a"],"locale":"zh-CN","requestId":"r"}`, 202},
		{"localhost", "127.0.0.1:1234", `{"kind":"comic","unknown":true}`, 400},
		{"localhost", "127.0.0.1:1234", `{} {}`, 400},
		{"192.168.1.2", "192.168.1.3:1234", `{"kind":"comic"}`, 403},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/api/ai/book-organizations", strings.NewReader(tc.body))
		req.RemoteAddr = tc.remote
		response := httptest.NewRecorder()
		handler(response, req)
		if response.Code != tc.want {
			t.Fatalf("%s: %d %s", tc.body, response.Code, response.Body.String())
		}
	}
	if stub.started != 1 {
		t.Fatalf("unauthorized or malformed request reached app: %d", stub.started)
	}
}

func TestBookReviewRateLimitIsRetryableHTTP(t *testing.T) {
	h := &Handler{bookOrganization: &bookOrganizationStub{reviewErr: &core.ToolError{Code: "AI_RATE_LIMITED", Message: "write rate limit reached"}}}
	req := httptest.NewRequest(http.MethodPost, "/api/ai/book-organizations/job/review", strings.NewReader(`{"bookId":"book","revision":1,"decision":"apply"}`))
	req.SetPathValue("jobId", "job")
	req.SetPathValue("operation", "review")
	response := httptest.NewRecorder()
	h.handleBookOrganizations(response, req)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "60" || !strings.Contains(response.Body.String(), "AI_RATE_LIMITED") || !strings.Contains(response.Body.String(), `"retryable":true`) {
		t.Fatalf("response: %d %v %s", response.Code, response.Header(), response.Body.String())
	}
}

func TestBookOrganizationReadEndpointsAndErrors(t *testing.T) {
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "http-book.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err = store.UpsertComicBook(context.Background(), storage.ComicBookUpsert{Title: "A", SourceFileName: "a.zip", Location: "a.zip", PageCount: 1}); err != nil {
		t.Fatal(err)
	}
	h := &Handler{store: store}
	for _, tc := range []struct {
		name string
		fn   http.HandlerFunc
		url  string
		want int
	}{
		{"bad kind stats", h.handleBookOrganizationStats, "/api/ai/book-organizations/stats?kind=movie", 400},
		{"stats ok", h.handleBookOrganizationStats, "/api/ai/book-organizations/stats?kind=comic", 200},
		{"list ok", h.handleBookOrganizationList, "/api/ai/book-organizations?kind=comic", 200},
		{"issues ok", h.handleBookOrganizationIssues, "/api/ai/book-organizations/issues?kind=comic", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			rec := httptest.NewRecorder()
			tc.fn(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s: got %d %s", tc.url, rec.Code, rec.Body.String())
			}
			if tc.want == 200 && rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("missing no-store header: %v", rec.Header())
			}
		})
	}
	rec := httptest.NewRecorder()
	topicHTTPError(rec, &core.ToolError{Code: "AI_ORGANIZATION_ACTIVE", Message: "active"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("AI_ORGANIZATION_ACTIVE status: got %d", rec.Code)
	}
}
