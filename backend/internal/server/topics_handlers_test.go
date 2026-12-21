package server

import (
	"context"
	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// topicHandlerFixture counts mutations to detect method and schema bypasses.
type topicHandlerFixture struct {
	TopicOrganizationProvider
	starts, cancels, deletes int
	deleteErr, getErr        error
}

func (f *topicHandlerFixture) StartTagOrganization(_ context.Context, _ contracts.TagOrganizationRequest) (contracts.TagOrganizationJobDTO, error) {
	f.starts++
	return contracts.TagOrganizationJobDTO{ID: "fixture", Status: "queued"}, nil
}
func (f *topicHandlerFixture) GetTagOrganization(_ context.Context, id string) (contracts.TagOrganizationJobDTO, error) {
	return contracts.TagOrganizationJobDTO{ID: id, Status: "running"}, f.getErr
}
func (f *topicHandlerFixture) CancelTagOrganization(_ context.Context, _ string) error {
	f.cancels++
	return nil
}

func (f *topicHandlerFixture) TagOrganizationStats(_ context.Context) (contracts.TagOrganizationStatsDTO, error) {
	return contracts.TagOrganizationStatsDTO{Total: 6, Organized: 3, Unorganized: 2, Outdated: 1, Unresolved: 1}, nil
}

func (f *topicHandlerFixture) TagOrganizationIssues(_ context.Context, _, _ int) ([]contracts.TagOrganizationItemDTO, error) {
	return []contracts.TagOrganizationItemDTO{{MovieID: "problem", Title: "Problem", Status: "failed", Reason: "SOURCE_TOO_LONG", Evidence: []contracts.TopicEvidenceDTO{}}}, nil
}

func TestTopicIssuesHandlerOnlyReads(t *testing.T) {
	f := &topicHandlerFixture{}
	h := &Handler{topicOrganization: f}
	response := httptest.NewRecorder()
	h.handleTagOrganizationIssues(response, httptest.NewRequest(http.MethodGet, "/api/ai/tag-organizations/issues?limit=25&offset=0", nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || f.starts != 0 || !strings.Contains(response.Body.String(), `"movieId":"problem"`) {
		t.Fatalf("response=%s", response.Body)
	}
}

func TestTopicCoverageHandlerIsReadOnlyAndNotCached(t *testing.T) {
	f := &topicHandlerFixture{}
	h := &Handler{topicOrganization: f}
	response := httptest.NewRecorder()
	h.handleTagOrganizationStats(response, httptest.NewRequest(http.MethodGet, "/api/ai/tag-organizations/stats", nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || f.starts != 0 || !strings.Contains(response.Body.String(), `"unorganized":2`) {
		t.Fatalf("stats=%s headers=%v", response.Body, response.Header())
	}
}

// TestTopicHandlersRejectMetadataWrites verifies HTTP callers cannot smuggle NFO fields or use GET mutations.
func TestTopicHandlersRejectMetadataWrites(t *testing.T) {
	f := &topicHandlerFixture{}
	h := &Handler{topicOrganization: f}
	for _, body := range []string{`{"scope":"all","requestId":"x","metadataTags":["bad"]}`, `{"scope":"all","requestId":"x","tagType":"nfo"}`, `{"scope":"all","requestId":"x"}{}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/ai/tag-organizations", strings.NewReader(body))
		response := httptest.NewRecorder()
		h.handleTagOrganizations(response, req)
		if response.Code != 400 || f.starts != 0 {
			t.Fatalf("schema bypass: %d %s", response.Code, response.Body)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/ai/tag-organizations/fixture/cancel", nil)
	req.SetPathValue("jobId", "fixture")
	req.SetPathValue("operation", "cancel")
	response := httptest.NewRecorder()
	h.handleTagOrganization(response, req)
	if response.Code != 405 || f.cancels != 0 {
		t.Fatal("GET mutated task")
	}
	req = httptest.NewRequest(http.MethodPost, "/api/ai/tag-organizations", strings.NewReader(`{"scope":"all","requestId":"x"}`))
	response = httptest.NewRecorder()
	h.handleTagOrganizations(response, req)
	if response.Code != 202 || f.starts != 1 {
		t.Fatalf("explicit start failed: %s", response.Body)
	}
}

// TestTopicRenameSchema rejects metadata fields and ambiguous edits before touching storage.
func TestTopicRenameSchema(t *testing.T) {
	h := &Handler{}
	for _, body := range []string{`{"name":"Travel"}`, `{"name":"Travel","expectedName":"Trips","hidden":false}`, `{"hidden":true,"expectedName":"Trips"}`, `{"name":"Travel","expectedName":"Trips","metadataTags":[]}`} {
		req := httptest.NewRequest(http.MethodPatch, "/api/library/topics/topic", strings.NewReader(body))
		req.SetPathValue("topicId", "topic")
		response := httptest.NewRecorder()
		h.handleGetTopic(response, req)
		if response.Code != 400 {
			t.Fatalf("invalid rename schema: %d", response.Code)
		}
	}
}

func (f *topicHandlerFixture) DeleteTagOrganization(_ context.Context, _ string) error {
	f.deletes++
	return f.deleteErr
}

func TestDeleteTagOrganizationHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, method      string
		getErr, deleteErr error
		status, calls     int
	}{
		{name: "deleted", method: http.MethodDelete, status: 204, calls: 1},
		{name: "active", method: http.MethodDelete, deleteErr: &core.ToolError{Code: "AI_ORGANIZATION_ACTIVE", Message: "Cancel first"}, status: 400, calls: 1},
		{name: "missing", method: http.MethodDelete, getErr: sql.ErrNoRows, status: 404},
		{name: "wrong method", method: http.MethodPost, status: 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &topicHandlerFixture{getErr: tc.getErr, deleteErr: tc.deleteErr}
			h := &Handler{topicOrganization: fixture}
			req := httptest.NewRequest(tc.method, "/api/ai/tag-organizations/fixture", nil)
			req.SetPathValue("jobId", "fixture")
			response := httptest.NewRecorder()
			h.handleTagOrganization(response, req)
			if response.Code != tc.status || fixture.deletes != tc.calls {
				t.Fatalf("status=%d deletes=%d body=%s", response.Code, fixture.deletes, response.Body.String())
			}
		})
	}
}

func (f *topicHandlerFixture) PreviewTagOrganization(context.Context, contracts.TagOrganizationRequest) (contracts.OrganizationPreviewDTO, error) {
	return contracts.OrganizationPreviewDTO{Tags: 1}, nil
}

func TestTopicPreviewIsReadOnly(t *testing.T) {
	f := &topicHandlerFixture{}
	h := &Handler{topicOrganization: f}
	res := httptest.NewRecorder()
	h.handleTagOrganizationPreview(res, httptest.NewRequest(http.MethodPost, "/api/ai/tag-organizations/preview", strings.NewReader(`{"scope":"selected","movieIds":["a"]}`)))
	if res.Code != 200 || res.Header().Get("Cache-Control") != "no-store" || f.starts != 0 || !strings.Contains(res.Body.String(), `"tags":1`) {
		t.Fatal(res.Body)
	}
}
