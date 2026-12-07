package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

// TestOpenCodeChatPreview verifies the shipped entry point stops at human confirmation,
// without enabling the public MCP endpoint or exposing an apply tool to the model.
func TestOpenCodeChatPreview(t *testing.T) {
	a := governanceTestApp(t)
	ctx := context.Background()
	movie, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "preview", Path: filepath.Join(t.TempDir(), "SYN-002.mp4"), FileName: "SYN-002.mp4", Number: "SYN-002"})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate one model-requested preview through the configured provider.
		calls.Add(1)
		var req struct {
			Messages []llm.ChatMessage
			Tools    []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		// 确认固定版的执行指令与领域契约共存，且没有将宿主目录传给模型。
		if len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "running in OpenCode") || !strings.Contains(req.Messages[0].Content, "You are Curated, a conversational companion") || strings.Contains(req.Messages[0].Content, "curated-opencode-") || req.Messages[1].Content != "Save my note." {
			t.Error("incorrect native agent instructions, environment or user input")
		}
		preview := false
		for _, tool := range req.Tools {
			if tool.Function.Name == "save_movie_comment" {
				preview = true
			}
			if strings.HasPrefix(tool.Function.Name, "mcp_") || tool.Function.Name == "bash" {
				t.Error("unexpected tool", tool.Function.Name)
			}
		}
		if !preview {
			t.Error("preview tool missing")
		}
		args, _ := json.Marshal(map[string]string{"movieId": movie.MovieID, "body": "fixture note"})
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []llm.ToolCall{{ID: "preview", Type: "function", Function: llm.ToolCallFunction{Name: "save_movie_comment", Arguments: string(args)}}}}}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	var ticket contracts.AIChatSSEEvent
	var status string
	err = a.StreamAIChat(ctx, contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "Save my note."}}}, func(e contracts.AIChatSSEEvent) {
		// Capture only the UI confirmation receipt and final outcome.
		if e.Type == "confirm_required" {
			ticket = e
		}
		if e.Outcome != nil {
			status = e.Outcome.Status
		}
	})
	if err != nil || calls.Load() != 1 || status != "needs_confirmation" || ticket.ConfirmToken == "" {
		t.Fatalf("preview failed: %s, calls=%d, err=%v", status, calls.Load(), err)
	}
	note, _ := a.GetMovieComment(ctx, movie.MovieID)
	if note.Body != "" {
		t.Fatal("model applied its own preview")
	}
	_, err = a.ApplyAITool(ctx, contracts.AIToolApplyRequest{SessionID: ticket.SessionID, Name: ticket.Name, Arguments: ticket.Arguments, ConfirmToken: ticket.ConfirmToken})
	if err != nil {
		t.Fatal(err)
	}
	note, _ = a.GetMovieComment(ctx, movie.MovieID)
	if note.Body != "fixture note" {
		t.Fatal("confirmed note missing")
	}
}

// TestOpenCodeChatCancellation waits for a live child request before cancelling it.
func TestOpenCodeChatCancellation(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	started := make(chan struct{})
	var calls atomic.Int32
	var session string
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Consume the request and wait for the transport to close after user cancellation.
		var v json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&v)
		if calls.Add(1) == 1 {
			close(started)
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Next answer.\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	done := make(chan error, 1)
	status := ""
	go func() {
		// Exercise the same entry point used by the HTTP chat handler.
		done <- a.StreamAIChat(ctx, contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "hello"}}}, func(e contracts.AIChatSSEEvent) {
			// Store the terminal status before notifying the test goroutine.
			session = e.SessionID
			if e.Outcome != nil {
				status = e.Outcome.Status
			}
		})
	}()
	select {
	case <-started:
		cancel()
	case err := <-done:
		t.Fatalf("chat ended before requesting the model: %v", err)
	case <-ctx.Done():
		t.Fatal("model never started")
	}
	select {
	case err := <-done:
		if err != nil || status != "cancelled" {
			t.Fatalf("status=%s err=%v", status, err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("chat did not release cancelled subprocess")
	}

	var text strings.Builder
	err := a.StreamAIChat(context.Background(), contracts.AIChatRequest{SessionID: session, Messages: []contracts.AIChatMessage{{Role: "user", Content: "Next question"}}}, func(e contracts.AIChatSSEEvent) {
		// 紧接取消请求续问，检查旧回合不会贡献正文或结果。
		if e.Type == "text_delta" {
			text.WriteString(e.Delta)
		}
		if e.Outcome != nil {
			status = e.Outcome.Status
		}
	})
	if err != nil || status != "completed" || calls.Load() != 2 || text.String() != "Next answer." {
		t.Fatalf("follow-up status=%s calls=%d text=%q err=%v", status, calls.Load(), text.String(), err)
	}
}

// TestMissingOpenCodeFailsOnlyChat checks that a damaged installation neither calls
// a second engine nor records an apparently successful assistant reply.
func TestMissingOpenCodeFailsOnlyChat(t *testing.T) {
	t.Setenv("CURATED_OPENCODE_BIN", filepath.Join(t.TempDir(), "missing-engine"))
	a := governanceTestApp(t)
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: "http://127.0.0.1:1", Model: "fixture"}
	ctx := context.Background()
	var done contracts.AIChatSSEEvent
	err := a.StreamAIChat(ctx, contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "hello"}}}, func(e contracts.AIChatSSEEvent) {
		// Keep the terminal outcome as the browser would see it.
		if e.Type == "message_done" {
			done = e
		}
	})
	if err == nil || done.Outcome == nil || done.Outcome.ReasonCode != "opencode_unavailable" {
		t.Fatalf("missing engine outcome: %+v / %v", done, err)
	}
	history, err := a.GetAIChatSession(ctx, done.SessionID)
	if err != nil || len(history.Messages) != 2 || history.Messages[1].Content != "" {
		t.Fatal("missing failed turn history", err)
	}
}

// TestOpenCodeOwnsRecovery 检查工具失败按原调用 ID 回到引擎，且 Go 不发起额外的模型纠正请求。
func TestOpenCodeOwnsRecovery(t *testing.T) {
	a := governanceTestApp(t)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 首轮引用不存在的记录，第二轮验证工具错误并返回一段应被发布层拒绝的草稿。
		var request struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		delta := map[string]any{"content": "FAKE-999"}
		switch calls.Add(1) {
		case 1:
			delta = map[string]any{"tool_calls": []llm.ToolCall{{ID: "invalid-ref", Type: "function", Function: llm.ToolCallFunction{Name: "submit_answer", Arguments: `{"items":[{"refId":"missing"}]}`}}}}
		case 2:
			last := request.Messages[len(request.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "invalid-ref" || !strings.Contains(last.Content, "error") {
				t.Errorf("missing correlated tool failure: %+v", last)
			}
		default:
			t.Error("unexpected model request after terminal draft")
		}
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	var outcome *contracts.AIChatOutcomeDTO
	err := a.StreamAIChat(context.Background(), contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "Which title?"}}}, func(e contracts.AIChatSSEEvent) {
		// 只检查完成状态与用户可见文本，拒绝草稿泄漏到增量事件。
		if strings.Contains(e.Delta, "FAKE-999") {
			t.Error("draft published")
		}
		if e.Outcome != nil {
			outcome = e.Outcome
		}
	})
	if err != nil || calls.Load() != 2 || outcome == nil || outcome.ReasonCode != "answer_rejected" {
		t.Fatalf("calls=%d outcome=%+v err=%v", calls.Load(), outcome, err)
	}
}

// TestOpenCodeResumesNativeToolHistory 使用真实引擎连续追问，先前工具回执仅存在于原生会话中。
func TestOpenCodeResumesNativeToolHistory(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 第三次请求跨越用户轮次，须含一次先前查询、一次原生工具结果和当前问题。
		var request struct{ Messages []llm.ChatMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		delta := map[string]any{"content": "Found the count."}
		switch calls.Add(1) {
		case 1:
			delta = map[string]any{"tool_calls": []llm.ToolCall{{ID: "native-count", Type: "function", Function: llm.ToolCallFunction{Name: "get_library_overview", Arguments: "{}"}}}}
		case 3:
			var prior, current, tools int
			for _, m := range request.Messages {
				if m.Role == "user" && m.Content == "Check the count" {
					prior++
				}
				if m.Role == "user" && m.Content == "Continue that check" {
					current++
				}
				if m.Role == "tool" && m.ToolCallID == "native-count" {
					tools++
				}
			}
			if prior != 1 || current != 1 || tools != 1 {
				t.Errorf("previous=%d current=%d native tools=%d", prior, current, tools)
			}
			delta["content"] = "Continued."
		case 4:
			// 切换模型后从已发布历史恢复，不得把上一个提供方的原始工具回执重播出去。
			var previous bool
			for _, m := range request.Messages {
				if m.Role == "tool" {
					t.Error("stale provider tool history")
				}
				if m.Role == "assistant" && m.Content == "Continued." {
					previous = true
				}
			}
			if !previous {
				t.Error("published conversation was lost on model change")
			}
			delta["content"] = "Restored."
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	id := ""
	for _, question := range []string{"Check the count", "Continue that check", "After model change"} {
		if question == "After model change" {
			a.cfg.AIProvider.Model = "new-fixture"
		}
		var status string
		err := a.StreamAIChat(context.Background(), contracts.AIChatRequest{SessionID: id, Messages: []contracts.AIChatMessage{{Role: "user", Content: question}}}, func(e contracts.AIChatSSEEvent) {
			// 每轮用正常聊天入口及已发布的 Curated 会话 ID 续问。
			id = e.SessionID
			if e.Outcome != nil {
				status = e.Outcome.Status
			}
		})
		if err != nil || status != "completed" {
			t.Fatalf("turn %s calls=%d outcome=%s err=%v", question, calls.Load(), status, err)
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("model calls=%d", calls.Load())
	}
}

// TestOpenCodeProgressBeforePublishedAnswer 用延迟结束的模型验证原生进度先于发布，且分块正文只出现一次。
func TestOpenCodeProgressBeforePublishedAnswer(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	progress := make(chan struct{})
	var seen bool
	var text strings.Builder
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模型在产生第一个分块后等待界面收到真实引擎进度，避免依赖速度或固定 sleep。
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-progress:
		case <-time.After(5 * time.Second):
			t.Error("first token never reached native progress subscribers")
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"there\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	err := a.StreamAIChat(context.Background(), contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "hello"}}}, func(e contracts.AIChatSSEEvent) {
		// 进度不含模型文本；只有最终校验通过才应发布正文。
		if e.Type == "answer_progress" && e.Name == "generating" && !seen {
			seen = true
			if e.Delta != "" || text.Len() != 0 {
				t.Error("draft visible before completion")
			}
			close(progress)
		}
		if e.Type == "text_delta" {
			text.WriteString(e.Delta)
		}
	})
	if err != nil || !seen || text.String() != "Hello there" {
		t.Fatalf("progress=%t text=%q err=%v", seen, text.String(), err)
	}
}

// TestOpenCodeProviderRetry 验证临时失败由原生引擎重试，界面能收到实际发生的重试事件。
func TestOpenCodeProviderRetry(t *testing.T) {
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟短暂的 503，下一次模型调用成功。
		if calls.Add(1) == 1 {
			http.Error(w, "temporarily busy", 503)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Recovered.\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	retried := false
	status := ""
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := a.StreamAIChat(ctx, contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "Hi"}}}, func(e contracts.AIChatSSEEvent) {
		// 服务端不得伪造重试进度或将暂时失败作为最终结果落库。
		if e.Type == "answer_progress" && e.Name == "retrying" {
			retried = true
		}
		if e.Outcome != nil {
			status = e.Outcome.Status
		}
	})
	if err != nil || !retried || status != "completed" || calls.Load() != 2 {
		t.Fatalf("retry=%t status=%s calls=%d err=%v", retried, status, calls.Load(), err)
	}
}

// A page can stay open while the user and assistant talk without library reads.
func TestOpenCodeConversationOnMoviePage(t *testing.T) {
	t.Setenv("CURATED_CHAT_CONVERSATION_ONLY", "1")
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	movie, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "trial", Path: filepath.Join(t.TempDir(), "SYN-164.mp4"), FileName: "SYN-164.mp4", Number: "SYN-164"})
	if err != nil {
		t.Fatal(err)
	}
	const opening = "今天选片选累了。"
	const reply = "光是挑就挺累的。你现在还想看点什么，还是想先聊聊？"
	const followUp = "先聊聊吧，其实是看到一半总惦记着还有更好的。"
	const followUpReply = "原来是选完还在心里接着选。你上次看得忘了还有别的选择，是什么时候？"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []llm.ChatMessage
			Tools    json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
			http.Error(w, "missing messages", 400)
			return
		}
		if len(req.Tools) != 0 {
			t.Error("provider received tools in conversation-only trial")
		}
		for _, message := range req.Messages {
			if strings.Contains(message.Content, movie.MovieID) || strings.Contains(message.Content, "submit_answer") {
				t.Error("page or tool instructions reached trial model")
			}
		}
		text := reply
		if req.Messages[len(req.Messages)-1].Content == followUp {
			var hasOpening, hasReply bool
			for _, m := range req.Messages {
				hasOpening = hasOpening || m.Role == "user" && m.Content == opening
				hasReply = hasReply || m.Role == "assistant" && m.Content == reply
			}
			if !hasOpening || !hasReply {
				t.Error("follow-up lost the conversation")
			}
			text = followUpReply
		}
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", text)
	}))
	defer provider.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "fixture"}
	var session string
	for _, turn := range []struct{ question, reply string }{{opening, reply}, {followUp, followUpReply}} {
		req := contracts.AIChatRequest{Locale: "zh-CN", SessionID: session, Context: &contracts.AIChatContext{Route: "movie-detail", MovieID: movie.MovieID}, Messages: []contracts.AIChatMessage{{Role: "user", Content: turn.question}}}
		var text strings.Builder
		var status string
		err := a.StreamAIChat(ctx, req, func(e contracts.AIChatSSEEvent) {
			session = e.SessionID
			switch e.Type {
			case "tool_call_started", "movie_cards", "confirm_required":
				t.Errorf("unexpected conversation event %s", e.Type)
			case "text_delta":
				text.WriteString(e.Delta)
			case "message_done":
				status = e.Outcome.Status
			}
		})
		if err != nil || status != "completed" || text.String() != turn.reply {
			t.Fatalf("status=%s reply=%q err=%v", status, text.String(), err)
		}
	}
}
