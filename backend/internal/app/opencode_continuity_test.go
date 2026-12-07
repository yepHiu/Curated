package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

// TestOpenCodePublishedOrderAndConfirmedWrite 通过正式聊天入口验证卡片顺序、二次指代、预览和重开后的写入回执。
func TestOpenCodePublishedOrderAndConfirmedWrite(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, code := range []string{"SYN-001", "SYN-002", "SYN-003"} {
		_, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "cards", Path: filepath.Join(t.TempDir(), code+".mp4"), FileName: code + ".mp4", Number: code})
		if err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	var selected string
	idPattern := regexp.MustCompile(`ref_[A-Za-z0-9]+_[0-9]+`)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模型先按查询结果的逆序出卡，再从服务端投影的显示顺序中取第二项。
		var request struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		last := request.Messages[len(request.Messages)-1]
		step := calls.Add(1)
		name := "search_movies"
		var args any = map[string]int{"limit": 3}
		switch step {
		case 1:
		case 2:
			var refs []string
			seen := map[string]bool{}
			for _, ref := range idPattern.FindAllString(last.Content, -1) {
				if !seen[ref] {
					refs = append(refs, ref)
					seen[ref] = true
				}
			}
			if len(refs) != 3 {
				t.Errorf("retrieved %d distinct refs", len(refs))
				http.Error(w, "invalid fixture", 400)
				return
			}
			name = "submit_answer"
			args = map[string]any{"items": []map[string]string{{"refId": refs[2]}, {"refId": refs[0]}, {"refId": refs[1]}}}
		case 3:
			for _, m := range request.Messages {
				_, tail, ok := strings.Cut(m.Content, "<historical_turn>")
				if m.Role == "assistant" && ok {
					var state struct {
						MovieIDs []string `json:"movieIds"`
					}
					if json.Unmarshal([]byte(strings.TrimSuffix(tail, "</historical_turn>")), &state) == nil && len(state.MovieIDs) == 3 {
						selected = state.MovieIDs[1]
					}
				}
			}
			if selected == "" {
				t.Error("missing ordered card history")
				http.Error(w, "invalid fixture", 400)
				return
			}
			name = "get_movie_detail"
			args = map[string]string{"movieId": selected}
		case 4:
			if last.Role != "tool" || !strings.Contains(last.Content, selected) {
				t.Error("second card not re-read")
			}
			name = "save_movie_comment"
			args = map[string]string{"movieId": selected, "body": "Reviewed"}
		default:
			t.Errorf("unexpected model call %d", step)
			http.Error(w, "unexpected", 400)
			return
		}
		encoded, _ := json.Marshal(args)
		delta := map[string]any{"tool_calls": []llm.ToolCall{{ID: fmt.Sprintf("step%d", step), Type: "function", Function: llm.ToolCallFunction{Name: name, Arguments: string(encoded)}}}}
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	var session string
	var shown []contracts.AIAgentMovieCardDTO
	var ticket contracts.AIChatSSEEvent
	for _, question := range []string{"Show me three movies", "Add my note to the second one"} {
		err := a.StreamAIChat(ctx, contracts.AIChatRequest{SessionID: session, Messages: []contracts.AIChatMessage{{Role: "user", Content: question}}}, func(e contracts.AIChatSSEEvent) {
			// 收集真实界面顺序与确认票据，供后续人工确认入口使用。
			session = e.SessionID
			if e.Type == "movie_cards" {
				shown = e.Movies
			}
			if e.Type == "confirm_required" {
				ticket = e
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(shown) != 3 || selected != shown[1].MovieID || ticket.ConfirmToken == "" {
		t.Fatal("displayed order and preview target differ")
	}
	note, err := a.GetMovieComment(ctx, selected)
	if err != nil || note.Body != "" {
		t.Fatal("preview wrote before confirmation", err)
	}
	apply := contracts.AIToolApplyRequest{SessionID: session, Name: ticket.Name, Arguments: ticket.Arguments, ConfirmToken: ticket.ConfirmToken}
	if _, err = a.ApplyAITool(ctx, apply); err != nil {
		t.Fatal(err)
	}
	reopened := &App{store: a.store, cfg: a.cfg}
	if _, err = reopened.ApplyAITool(ctx, apply); err != nil {
		t.Fatal("could not recover original confirmation receipt", err)
	}
	detail, err := reopened.GetAIChatSession(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(detail)
	if !strings.Contains(string(raw), "write_applied") || strings.Contains(string(raw), ticket.ConfirmToken) {
		t.Fatal("reopened history missing safe receipt")
	}
	for i, card := range shown {
		note, err := reopened.GetMovieComment(ctx, card.MovieID)
		if err != nil || (note.Body == "Reviewed") != (i == 1) {
			t.Fatal("note attached to an incorrect card", err)
		}
	}
}
