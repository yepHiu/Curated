package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/storage"
)

func TestCancelledAIChatPersistsPartialReplyAndEvidence(t *testing.T) {
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	session, err := store.CreateAIChatSession(ctx, "cancel")
	if err != nil {
		t.Fatal(err)
	}
	requestCtx, cancel := context.WithCancel(ctx)
	cancel()
	ok := false
	a := &App{store: store}
	if err := a.persistAIChatTurn(requestCtx, session.ID, "partial reply", []contracts.AIChatSSEEvent{
		{Type: "tool_call_result", Name: "search_movies", OK: &ok, Summary: "provider failed"},
	}); err != nil {
		t.Fatal(err)
	}
	detail, err := a.GetAIChatSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Messages) != 1 {
		t.Fatalf("messages: %+v", detail.Messages)
	}
	msg := detail.Messages[0]
	if msg.Content != "partial reply" || len(msg.Events) != 2 || *msg.Events[0].OK || msg.Events[1].Outcome.Status != "cancelled" {
		t.Fatalf("lost turn state: %+v", msg)
	}
	modelHistory, err := a.prepareAIHistory(ctx, session.ID, nil, nil)
	if err != nil || len(modelHistory) != 1 || !strings.HasPrefix(modelHistory[0].Content, "partial reply") || !strings.Contains(modelHistory[0].Content, `"status":"cancelled"`) {
		t.Fatalf("model history: %+v, %v", modelHistory, err)
	}
}

func TestChatFollowUpReadsSecondDisplayedBook(t *testing.T) {
	a := governanceTestApp(t)
	registerImageTestPaths(t, a.store)
	ctx := context.Background()
	session, err := a.store.CreateAIChatSession(ctx, "books")
	if err != nil {
		t.Fatal(err)
	}
	book, err := a.store.UpsertComicBook(ctx, storage.ComicBookUpsert{Location: filepath.Join(t.TempDir(), "second.cbz"), Title: "Second", PageCount: 2})
	if err != nil {
		t.Fatal(err)
	}
	cards := []contracts.AIAgentBookCardDTO{
		{ComicID: "old-first-book", Kind: "comic"},
		{ComicID: book.ID, Kind: "comic", Title: "private historical title"},
	}
	if _, err := a.store.AppendAIChatMessage(ctx, session.ID, "user", "Show two comics", "", ""); err != nil {
		t.Fatal(err)
	}
	err = a.persistAIChatTurn(ctx, session.ID, "", []contracts.AIChatSSEEvent{
		{Type: "tool_call_result", Books: cards[:1]},
		{Type: "tool_call_result", Books: cards, Summary: "private tool summary"},
		{Type: "message_done", Outcome: &contracts.AIChatOutcomeDTO{Status: "completed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 {
			t.Error("missing model messages", err)
			http.Error(w, "bad request", 400)
			return
		}
		last := req.Messages[len(req.Messages)-1]
		delta := map[string]any{"content": "Two pages."}
		if last.Role == "user" {
			history := req.Messages[len(req.Messages)-2]
			var state struct {
				Books []contracts.AIAgentBookCardDTO
			}
			data := strings.TrimSuffix(strings.TrimPrefix(history.Content, "<historical_turn>"), "</historical_turn>")
			if history.Role != "assistant" || strings.Contains(data, "private") || json.Unmarshal([]byte(data), &state) != nil || len(state.Books) != 2 || state.Books[1].ComicID != cards[1].ComicID {
				t.Error("card-only history missing, out of order, or includes private fields")
				http.Error(w, "bad history", 400)
				return
			}
			args, _ := json.Marshal(map[string]string{"comicId": state.Books[1].ComicID})
			delta = map[string]any{"tool_calls": []llm.ToolCall{{ID: "read", Type: "function", Function: llm.ToolCallFunction{Name: "get_comic_detail", Arguments: string(args)}}}}
		} else if last.Role != "tool" || !strings.Contains(last.Content, cards[1].ComicID) || !strings.Contains(last.Content, `"pageCount":2`) {
			t.Error("follow-up did not read the selected book")
		}
		payload, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	var outcome *contracts.AIChatOutcomeDTO
	err = a.StreamAIChat(ctx, contracts.AIChatRequest{SessionID: session.ID, Messages: []contracts.AIChatMessage{{Role: "user", Content: "刚才第二本有几页？"}}}, func(ev contracts.AIChatSSEEvent) {
		if ev.Type == "message_done" {
			outcome = ev.Outcome
		}
	})
	if err != nil || outcome == nil || outcome.Status != "completed" {
		t.Fatalf("follow-up outcome: %+v, %v", outcome, err)
	}
}
