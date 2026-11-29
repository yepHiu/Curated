package tools

import (
	"context"
	"encoding/json"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
)

type stubExtendedQuery struct {
	views    []contracts.SavedViewDTO
	wishlist contracts.WishlistPageDTO
	topics   []contracts.LibraryTopicDTO
	tasks    []contracts.TaskDTO
}

func (s *stubExtendedQuery) AgentListSavedViews(context.Context) ([]contracts.SavedViewDTO, error) {
	return s.views, nil
}
func (s *stubExtendedQuery) AgentSearchWishlist(_ context.Context, status, q, cursor string, limit int) (contracts.WishlistPageDTO, error) {
	return s.wishlist, nil
}
func (s *stubExtendedQuery) AgentListTopics(_ context.Context, limit, offset int) ([]contracts.LibraryTopicDTO, error) {
	if offset >= len(s.topics) {
		return nil, nil
	}
	end := offset + limit
	if end > len(s.topics) {
		end = len(s.topics)
	}
	return s.topics[offset:end], nil
}
func (s *stubExtendedQuery) AgentListRecentTasks(_ context.Context, limit int) []contracts.TaskDTO {
	if limit < len(s.tasks) {
		return s.tasks[:limit]
	}
	return s.tasks
}

func TestExtendedQueryToolsReadOnlyAndBounded(t *testing.T) {
	t.Parallel()
	reg := core.NewRegistry()
	stub := &stubExtendedQuery{
		views: []contracts.SavedViewDTO{{ID: "view_1", Name: "Unwatched", SortOrder: 1}},
		wishlist: contracts.WishlistPageDTO{
			Total:        1,
			PendingCount: 1,
			Items: []contracts.WishlistItemDTO{{
				ID:     "w1",
				Code:   "ABC-123",
				Status: "pending",
				Metadata: contracts.WishlistMetadata{
					Title:  "Sample Title",
					Actors: []string{"Actor A"},
				},
			}},
		},
		topics: []contracts.LibraryTopicDTO{
			{ID: "t1", Name: "Topic 1", MovieCount: 5},
			{ID: "t2", Name: "Topic 2", MovieCount: 3},
		},
		tasks: []contracts.TaskDTO{
			{TaskID: "task_1", Type: "scan.library", Status: contracts.TaskCompleted, FinishedAt: "2026-11-29T00:00:00Z"},
			{TaskID: "task_2", Type: contracts.TaskTypeScanComics, Status: contracts.TaskCompleted, FinishedAt: "2026-11-29T00:00:01Z"},
		},
	}
	if err := RegisterExtendedQueryTools(reg, stub); err != nil {
		t.Fatal(err)
	}
	gw := core.NewGateway(reg, nil, nil, func() core.Settings { return core.Settings{MCPEnabled: true} })

	// Saved views
	res := gw.Invoke(context.Background(), core.Call{Name: "list_saved_views", Args: json.RawMessage(`{}`), Channel: core.ChannelMCP, Sanitize: core.SanitizeSanitized})
	if !res.OK {
		t.Fatalf("list_saved_views failed: %+v", res.Error)
	}

	// Wishlist minimal projection hides titles
	wres := gw.Invoke(context.Background(), core.Call{Name: "search_wishlist", Args: json.RawMessage(`{"status":"pending"}`), Channel: core.ChannelMCP, Sanitize: core.SanitizeMinimal})
	if !wres.OK {
		t.Fatalf("search_wishlist failed: %+v", wres.Error)
	}
	encoded, _ := json.Marshal(wres.Data)
	if string(encoded) == "" || jsonContainsKey(wres.Data, "title") {
		t.Fatalf("minimal projection should strip wishlist title: %s", encoded)
	}

	// Topics pagination sets truncated when more rows exist
	tres := gw.Invoke(context.Background(), core.Call{Name: "list_topics", Args: json.RawMessage(`{"limit":1,"offset":0}`), Channel: core.ChannelMCP, Sanitize: core.SanitizeSanitized})
	if !tres.OK || !tres.Truncated || tres.NextCursor != "1" {
		t.Fatalf("list_topics pagination = %+v", tres)
	}

	// Recent tasks filters comic task when LibraryQuery/BookLibraryQuery isn't enabled
	taskRes := gw.Invoke(context.Background(), core.Call{Name: "list_recent_tasks", Args: json.RawMessage(`{"limit":10}`), Channel: core.ChannelMCP, Sanitize: core.SanitizeSanitized})
	if !taskRes.OK {
		t.Fatalf("list_recent_tasks failed: %+v", taskRes.Error)
	}
	src := taskRes.Data.(map[string]any)["source"].(map[string]any)
	items := src["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 visible movie task, got %d: %+v", len(items), items)
	}
}

func jsonContainsKey(v any, target string) bool {
	switch typed := v.(type) {
	case map[string]any:
		for k, child := range typed {
			if k == target || jsonContainsKey(child, target) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if jsonContainsKey(child, target) {
				return true
			}
		}
	}
	return false
}
