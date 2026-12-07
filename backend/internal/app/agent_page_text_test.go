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

// Exercise the page ID, detail read, field-bound output and stored history through real chat.
func TestChatTranslateCurrentMoviePage(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	row, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "translate", Path: "/synthetic/SYN-300.mp4", FileName: "SYN-300.mp4", Number: "SYN-300"})
	if err != nil {
		t.Fatal(err)
	}
	const title = "The Night Train"
	const synopsis = "A musician returns home by train."
	err = a.store.PatchMovieUserPrefs(ctx, row.MovieID, contracts.PatchMovieInput{UserTitleSet: true, UserTitle: title, UserSummarySet: true, UserSummary: synopsis})
	if err != nil {
		t.Fatal(err)
	}
	refPattern := regexp.MustCompile(`ref_[A-Za-z0-9]+_[0-9]+`)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var hasPage bool
		var ref string
		for _, m := range request.Messages {
			if m.Role == "system" && strings.Contains(m.Content, "movieId="+row.MovieID) {
				hasPage = true
			}
			if m.Role == "tool" && strings.Contains(m.Content, synopsis) {
				ref = refPattern.FindString(m.Content)
			}
		}
		if !hasPage {
			t.Error("current page not sent to model")
			http.Error(w, "missing page", 400)
			return
		}
		name := "get_movie_detail"
		args := map[string]any{"movieId": row.MovieID}
		if ref != "" {
			name = "submit_answer"
			args = map[string]any{"items": []any{map[string]any{"refId": ref, "fields": []string{"code"}, "renditions": []any{map[string]string{"field": "title", "kind": "translation", "text": "夜班列车"}, map[string]string{"field": "summary", "kind": "translation", "text": "一位音乐家乘火车回家。"}}}}}
		}
		payload, _ := json.Marshal(args)
		call := llm.ToolCall{ID: name, Type: "function", Function: llm.ToolCallFunction{Name: name, Arguments: string(payload)}}
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []llm.ToolCall{call}}}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	var session string
	err = a.StreamAIChat(ctx, contracts.AIChatRequest{Locale: "zh-CN", Context: &contracts.AIChatContext{Route: "movie-detail", MovieID: row.MovieID}, Messages: []contracts.AIChatMessage{{Role: "user", Content: "翻译所在页面的影片信息"}}}, func(e contracts.AIChatSSEEvent) { session = e.SessionID })
	if err != nil {
		t.Fatal(err)
	}
	history, err := a.GetAIChatSession(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	msg := history.Messages[len(history.Messages)-1]
	done := msg.Events[len(msg.Events)-1]
	if done.Outcome == nil || done.Outcome.Status != "completed" || done.AnswerEvidence == nil || len(done.AnswerEvidence.Items) != 1 {
		t.Fatalf("outcome=%+v text=%q", done.Outcome, msg.Content)
	}
	evidence := done.AnswerEvidence.Items[0]
	if evidence.MovieID != row.MovieID || evidence.Fields["summary"] != synopsis || !strings.Contains(msg.Content, "标题 · AI 译文：夜班列车") || !strings.Contains(msg.Content, "简介 · AI 译文：一位音乐家乘火车回家。") {
		t.Fatalf("source=%+v text=%q", evidence, msg.Content)
	}
	movie, err := a.GetMovieDetail(ctx, row.MovieID)
	if err != nil || movie.Title != title || movie.Summary != synopsis {
		t.Fatal("translation changed original", err)
	}
}
