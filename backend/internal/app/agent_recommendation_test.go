package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

// Replay a rejected submission followed by a valid, overfull one, with more
// candidates still on the server. Exercise the actual chat and history paths.
func TestChatRecommendationWithUnreadPage(t *testing.T) {
	const perspective = "你今晚想放松，我会先替你定一部，省得来回挑。"
	for _, tc := range []struct {
		query, status string
		count         int
		structured    bool
	}{
		{"找一部影片推荐给我", "completed", 1, false},
		{"今晚想看点轻松的，你帮我选一部吧", "completed", 1, true},
		{"列出所有影片", "partial", 4, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			a := governanceTestApp(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			for i := 1; i <= 5; i++ {
				code := fmt.Sprintf("SYN-%03d", i)
				_, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "pick", Path: "/synthetic/" + code + ".mp4", FileName: code + ".mp4", Number: code})
				if err != nil {
					t.Fatal(err)
				}
			}
			refPattern := regexp.MustCompile(`ref_[A-Za-z0-9]+_[0-9]+`)
			calls := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Messages []llm.ChatMessage }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				calls++
				name, args := "search_movies", `{"limit":4}`
				switch calls {
				case 1:
				case 2:
					name, args = "submit_answer", `{"items":[{"refId":"expired"}]}`
				case 3:
					var refs []string
					for _, m := range req.Messages {
						if m.Role == "tool" {
							refs = append(refs, refPattern.FindAllString(m.Content, -1)...)
						}
					}
					items := []map[string]string{}
					seen := map[string]bool{}
					for _, id := range refs {
						if !seen[id] {
							items = append(items, map[string]string{"refId": id})
							seen[id] = true
						}
					}
					if len(items) != 4 {
						t.Errorf("retrieved %d references, want four", len(items))
						http.Error(w, "missing refs", 400)
						return
					}
					submission := map[string]any{"items": items}
					if tc.structured {
						submission["singleRecommendation"] = true
						submission["perspective"] = perspective
					}
					payload, _ := json.Marshal(submission)
					name, args = "submit_answer", string(payload)
				default:
					t.Errorf("unexpected provider call %d", calls)
					http.Error(w, "unexpected call", 400)
					return
				}
				chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []llm.ToolCall{{ID: fmt.Sprintf("call_%d", calls), Type: "function", Function: llm.ToolCallFunction{Name: name, Arguments: args}}}}}}})
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
			}))
			defer provider.Close()
			a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
			var session string
			cards := 0
			err := a.StreamAIChat(ctx, contracts.AIChatRequest{Locale: "zh-CN", Messages: []contracts.AIChatMessage{{Role: "user", Content: tc.query}}}, func(e contracts.AIChatSSEEvent) {
				session = e.SessionID
				if e.Type == "movie_cards" {
					cards += len(e.Movies)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			detail, err := a.GetAIChatSession(ctx, session)
			if err != nil {
				t.Fatal(err)
			}
			msg := detail.Messages[len(detail.Messages)-1]
			done := msg.Events[len(msg.Events)-1]
			if tc.structured && !strings.HasPrefix(msg.Content, perspective+"\n\n") {
				t.Fatalf("stored recommendation lost conversational opening: %q", msg.Content)
			}
			if done.Outcome == nil || done.Outcome.Status != tc.status || cards != tc.count || done.AnswerEvidence == nil || len(done.AnswerEvidence.Items) != tc.count || !done.AnswerEvidence.Items[0].Truncated || strings.Count(msg.Content, "本地记录") != tc.count {
				t.Fatalf("status=%+v, cards=%d, text=%q", done.Outcome, cards, msg.Content)
			}
			report, err := a.GetAIReport(ctx, contracts.AIReportQuery{Days: 1, Limit: 1})
			if err != nil || len(report.Items) != 1 || report.Items[0].Status != tc.status || (tc.status == "completed" && report.Items[0].ErrorCode != "") {
				t.Fatalf("report=%+v err=%v", report.Items, err)
			}
		})
	}
}
