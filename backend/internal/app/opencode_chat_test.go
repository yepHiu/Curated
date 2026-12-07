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
		if len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "running in OpenCode") || !strings.Contains(req.Messages[0].Content, "Curated media-library") || strings.Contains(req.Messages[0].Content, "curated-opencode-") || req.Messages[1].Content != "Save my note." {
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
	started := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Consume the request and wait for the transport to close after user cancellation.
		var v json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&v)
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	a.cfg.AIProvider = config.AIProviderConfig{BaseURL: server.URL, Model: "fixture"}
	done := make(chan error, 1)
	status := ""
	go func() {
		// Exercise the same entry point used by the HTTP chat handler.
		done <- a.StreamAIChat(ctx, contracts.AIChatRequest{Messages: []contracts.AIChatMessage{{Role: "user", Content: "hello"}}}, func(e contracts.AIChatSSEEvent) {
			// Store the terminal status before notifying the test goroutine.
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
