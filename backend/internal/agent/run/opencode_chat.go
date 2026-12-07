package run

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/mcp"
	"curated-backend/internal/opencode"
)

// chatTurn is the host's tool authority and UI state for one independent OpenCode process.
type chatTurn struct {
	ctx                              context.Context
	stop                             context.CancelFunc
	gateway                          *core.Gateway
	streamer                         llm.Streamer
	refs                             *core.AnswerRefStore
	emit                             Emitter
	session, locale, sanitize, query string
	history                          []llm.ChatMessage
	budget                           ContextBudget
	tools                            map[string]llm.ToolSpec
	progress                         retrievalProgress
	steps                            int
	needsInput, done                 bool
	evidence                         *contracts.AIAnswerEvidenceDTO
	failure                          error
}

// OpenCodeChat delegates model/tool sequencing to the upstream engine. The host alone
// publishes verified output, issues previews and retains the user's real credentials.
func OpenCodeChat(ctx context.Context, gw *core.Gateway, streamer llm.Streamer, session string, history []llm.ChatMessage, page *contracts.AIChatContext, sanitize, locale string, window int, emit Emitter) error {
	refs := core.NewAnswerRefStore()
	child, stop := context.WithCancel(core.WithAnswerRefs(ctx, refs))
	defer stop()
	scope := refs.Scope()
	defer gw.ResetSessionSteps(scope)
	defer gw.ResetMovieRefs(scope)
	defer gw.ResetBookRefs(scope)
	defer gw.ResetActorRefs(scope)
	defer gw.ResetSourceURLs(scope)
	page = core.MoviePageContext(page)
	seedTurnEntities(gw, scope, page)
	t := &chatTurn{ctx: child, stop: stop, gateway: gw, streamer: streamer, refs: refs, emit: emit, session: session, locale: locale, sanitize: sanitize, budget: BudgetForContext(window), progress: newRetrievalProgress(), tools: map[string]llm.ToolSpec{}}
	t.history = buildMessagesWithBudget(history, page, locale, t.budget)
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			t.query = history[i].Content
			break
		}
	}
	refs.SetQuery(t.query)
	defs := gw.Registry().ListByPermission(map[string]bool{core.PermissionRead: true, core.PermissionWritePreview: true})
	for _, d := range defs {
		t.tools[d.Name] = llm.ToolSpec{Name: d.Name, Description: d.Description, Parameters: d.ParamsSchema.JSONSchemaMap()}
	}
	mux := http.NewServeMux()
	mux.Handle("/tools", mcp.ChatTools(defs, t.invoke))
	mux.HandleFunc("POST /v1/chat/completions", t.model)
	// Serialize parallel MCP calls and UI events, including terminal cleanup after cancellation.
	var lock sync.Mutex
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		if child.Err() != nil {
			http.Error(w, "turn closed", 410)
			return
		}
		mux.ServeHTTP(w, r)
	})
	emit(contracts.AIChatSSEEvent{Type: "answer_progress"})
	answer, err := opencode.Run(child, t.query, handler)
	lock.Lock()
	defer lock.Unlock()
	if t.done {
		return t.failure
	}
	if ctx.Err() != nil {
		t.finish("cancelled", "", "", false)
		return nil
	}
	if err != nil {
		t.finish("failed", "opencode_unavailable", err.Error(), true)
		return err
	}
	if proseNeedsReferences(answer, refs) || hasTextToolEnvelope(answer) {
		t.rejectAnswer()
		return nil
	}
	if strings.TrimSpace(answer) == "" {
		t.finish("failed", "provider_empty", "The model returned no answer.", true)
		return nil
	}
	t.text(answer)
	t.complete()
	return nil
}

// finish closes this turn before a model can request additional work after a preview or submission.
func (t *chatTurn) finish(status, code, reason string, retry bool) {
	t.done = true
	t.emit(contracts.AIChatSSEEvent{Type: "message_done", Outcome: &contracts.AIChatOutcomeDTO{Status: status, Reason: reason, ReasonCode: code, Retryable: retry}, AnswerEvidence: t.evidence})
	t.stop()
}

// rejectAnswer withholds the unverified draft from the UI and its persisted history.
func (t *chatTurn) rejectAnswer() {
	t.text(answerCopy(t.locale, "I could not verify the proposed movie answer.", "未能核实拟回答的作品信息。", "回答に含まれる作品情報を確認できませんでした。"))
	t.finish("partial", "answer_rejected", "Unverified answer withheld.", false)
}

// complete preserves partial retrieval and ambiguity outcomes for history and follow-ups.
func (t *chatTurn) complete() {
	status := "completed"
	if len(t.progress.failures)+len(t.progress.pages) > 0 {
		status = "partial"
	}
	if t.needsInput {
		status = "needs_input"
	}
	t.finish(status, "", "", false)
}

// text emits only host-approved text through the existing persistence path.
func (t *chatTurn) text(s string) {
	if s != "" {
		t.emit(contracts.AIChatSSEEvent{Type: "text_delta", Delta: s})
	}
}

// model maps OpenCode's current conversation into the configured provider, using Curated's
// normal proxy, token accounting, bounded role-aware history and stable domain tool names.
func (t *chatTurn) model(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Messages []llm.ChatMessage
		Tools    []struct{ Function struct{ Name string } }
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&request) != nil {
		http.Error(w, "invalid model request", 400)
		return
	}
	if len(request.Tools) != len(t.tools) {
		t.failure = fmt.Errorf("OpenCode did not connect to all Curated chat tools")
		t.finish("failed", "opencode_tools_unavailable", t.failure.Error(), true)
		http.Error(w, "tools unavailable", 503)
		return
	}
	var specs []llm.ToolSpec
	for _, tool := range request.Tools {
		s, ok := t.tools[strings.TrimPrefix(tool.Function.Name, "curated_")]
		if !ok || tool.Function.Name != "curated_"+s.Name {
			http.Error(w, "unexpected tool", 403)
			return
		}
		specs = append(specs, s)
	}
	if limit := t.gateway.StepLimit(); limit > 0 && t.steps >= limit {
		t.finish("partial", "tool_step_limit", "The configured tool limit was reached.", true)
		http.Error(w, "turn closed", 410)
		return
	}
	start := -1
	for i, m := range request.Messages {
		if m.Role == "user" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		http.Error(w, "missing turn", 400)
		return
	}
	messages := append([]llm.ChatMessage(nil), t.history...)
	for _, m := range request.Messages[start:] {
		for i := range m.ToolCalls {
			m.ToolCalls[i].Function.Name = strings.TrimPrefix(m.ToolCalls[i].Name(), "curated_")
		}
		if m.Role == "tool" {
			m.Content = wrapToolContent([]byte(m.Content))
		}
		messages = append(messages, m)
	}
	if estimatedRequestBytes(messages, specs) > t.budget.Input {
		t.finish("partial", "context_input_too_large", "The model context limit was reached.", false)
		http.Error(w, "turn too large", 413)
		return
	}
	ctx, cancel := context.WithTimeout(t.ctx, 2*time.Minute)
	stopOnDisconnect := context.AfterFunc(r.Context(), cancel)
	defer stopOnDisconnect()
	defer cancel()
	input := llm.TurnRequest{Messages: messages, Tools: specs, MaxTokens: t.budget.Output, MaxOutputBytes: 256 << 10}
	if limit := t.gateway.StepLimit(); limit > 0 && t.steps == limit-1 {
		input.Messages = append(input.Messages, llm.ChatMessage{Role: "system", Content: prompts.LastToolStepPrompt()})
	}
	turn, err := t.streamer.StreamTurn(ctx, input, nil)
	// Keep provider-specific output repair at the boundary. Only OpenCode dispatches tools.
	if err == nil && len(turn.ToolCalls) == 0 && ctx.Err() == nil {
		if hasTextToolEnvelope(turn.Content) {
			input.Messages = append(input.Messages, llm.ChatMessage{Role: "system", Content: prompts.ToolProtocolRecoveryPrompt()})
			turn, err = t.streamer.StreamTurn(ctx, input, nil)
			if err == nil && len(turn.ToolCalls) == 0 {
				t.finish("partial", "provider_tool_protocol", "The model did not send a structured tool call.", true)
				http.Error(w, "turn closed", 410)
				return
			}
		} else if proseNeedsReferences(turn.Content, t.refs) {
			if submit, ok := t.tools[core.SubmitAnswerName]; ok {
				input.Tools = []llm.ToolSpec{submit}
				input.Messages = append(input.Messages, llm.ChatMessage{Role: "system", Content: prompts.AnswerCorrectionPrompt()})
				turn, err = t.streamer.StreamTurn(ctx, input, nil)
				if len(turn.ToolCalls) > 0 && (len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name() != core.SubmitAnswerName) {
					t.rejectAnswer()
					http.Error(w, "turn closed", 410)
					return
				}
			}
		}
	}
	if err != nil {
		if t.ctx.Err() == nil {
			reason, code := providerFailureReason(err)
			t.failure = fmt.Errorf("%s", reason)
			t.finish("failed", code, reason, true)
		}
		http.Error(w, "provider unavailable", 502)
		return
	}
	// A terminal evidence submission must stand alone before any sibling tool executes.
	for _, call := range turn.ToolCalls {
		if call.Name() == core.SubmitAnswerName && len(turn.ToolCalls) > 1 {
			t.finish("partial", "answer_rejected", "Mixed answer submission withheld.", false)
			http.Error(w, "turn closed", 410)
			return
		}
	}
	delta := map[string]any{"role": "assistant", "content": turn.Content}
	reason := "stop"
	if len(turn.ToolCalls) > 0 {
		calls := make([]any, 0, len(turn.ToolCalls))
		for i, c := range turn.ToolCalls {
			c.Function.Name = "curated_" + c.Name()
			if c.ID == "" {
				c.ID = fmt.Sprintf("call_%d_%d", t.steps, i)
			}
			calls = append(calls, map[string]any{"index": i, "id": c.ID, "type": "function", "function": c.Function})
		}
		delta["tool_calls"] = calls
		reason = "tool_calls"
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, choice := range []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}, map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": reason}} {
		b, _ := json.Marshal(map[string]any{"id": "curated", "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": "chat", "choices": []any{choice}})
		fmt.Fprintf(w, "data: %s\n\n", b)
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// invoke executes only the private chat registry's read and preview tools. Only the UI
// receives a confirmation ticket; neither the child process nor its model can apply it.
func (t *chatTurn) invoke(name string, args json.RawMessage) core.Result {
	t.steps++
	toolCallID := fmt.Sprintf("tool_%d", t.steps)
	t.emit(contracts.AIChatSSEEvent{Type: "tool_call_started", Name: name, ToolCallID: toolCallID})
	_, args = extractConfirmToken(string(args))
	def, _ := t.gateway.Registry().Get(name)
	var result core.Result
	if def.Permission == core.PermissionWritePreview && writeHasUnsupportedCodes(args, t.refs, t.query) {
		result = rejectedAnswerResult()
	} else {
		result = t.gateway.Invoke(t.ctx, core.Call{Name: name, Args: args, SessionID: t.session, Channel: core.ChannelChat, Sanitize: t.sanitize})
	}
	scope := t.refs.Scope()
	if result.OK {
		if isBookLibraryTool(name) {
			t.gateway.RememberBookRefs(scope, core.ExtractBookRefs(result))
		} else {
			t.gateway.RememberMovieRefs(scope, core.ExtractMovieRefs(result))
			t.gateway.RememberActorNames(scope, core.ExtractActorNames(result))
			t.gateway.RememberSourceURLs(scope, core.ExtractSourceURLs(result))
		}
	}
	if name != core.SubmitAnswerName {
		t.progress.observe(name, args, def, result)
	}
	resolution := entityResolutionFromResult(name, result)
	if resolution != nil {
		if resolution.Status == "matched" {
			for _, candidate := range resolution.Candidates {
				if candidate.MovieID != "" {
					t.gateway.RememberMovieRefs(scope, []core.MovieRef{{ID: candidate.MovieID, Title: candidate.Title, Code: candidate.Code}})
				}
				if candidate.ActorName != "" {
					t.gateway.RememberActorNames(scope, []string{candidate.ActorName})
				}
			}
		} else {
			t.needsInput = true
		}
	}
	summary := "Retrieved records are available."
	if !result.OK {
		summary = "The tool could not complete this request."
	}
	if result.ConfirmToken != "" {
		summary = "A draft is waiting for confirmation."
	}
	ok := result.OK
	movies := presentMovieCards(name, result)
	books := presentBookCards(name, result)
	if len(movies) > 0 {
		publication := &core.AnswerSubmission{}
		for _, movie := range movies {
			if ref, ok := t.refs.LocalMovie(movie.MovieID); ok {
				publication.Items = append(publication.Items, core.AnswerItem{Ref: ref})
			}
		}
		_, movies, t.evidence = renderAnswer(publication, t.locale)
	}
	providerRows := providerTitleRows(name, result)
	toolEvidence := evidenceForTool(name, result)
	if name == core.SubmitAnswerName {
		toolEvidence = nil
	} // May contain multiple sources; use the final per-record snapshot.
	t.emit(contracts.AIChatSSEEvent{
		Type:       "tool_call_result",
		ToolCallID: toolCallID, Name: name, OK: &ok, Summary: summary, Truncated: result.Truncated,
		Movies: movies, Books: books, ProviderRows: providerRows, Resolution: resolution, Evidence: toolEvidence,
	})
	if len(movies) > 0 {
		t.emit(contracts.AIChatSSEEvent{
			Type:       "movie_cards",
			ToolCallID: toolCallID, Name: name, Movies: movies,
		})
	}
	if len(books) > 0 {
		t.emit(contracts.AIChatSSEEvent{
			Type:       "book_cards",
			ToolCallID: toolCallID, Name: name, Books: books,
		})
	}
	if result.Answer != nil && result.OK && name == core.SubmitAnswerName {
		text, cards, snapshot := renderAnswer(result.Answer, t.locale)
		t.evidence = snapshot
		t.text(text)
		if len(cards) > 0 {
			t.emit(contracts.AIChatSSEEvent{Type: "movie_cards", Name: name, ToolCallID: toolCallID, Movies: cards})
		}
		if result.Answer.Query != "" {
			t.needsInput = true
		}
		t.complete()
		return result
	}
	if result.ConfirmToken != "" {
		confirmArgs := result.ConfirmArgs
		if len(confirmArgs) == 0 {
			confirmArgs = args
		}
		t.emit(contracts.AIChatSSEEvent{
			Type:       "confirm_required",
			ToolCallID: toolCallID, Name: name,
			ConfirmToken: result.ConfirmToken, ExpiresAt: result.ExpiresAt,
			Changes:   confirmChanges(result.Changes),
			Arguments: confirmArgs,
			Summary:   summary,
			OK:        &ok,
		})
		t.finish("needs_confirmation", "confirmation_required", "A write preview is ready.", false)
		result.ConfirmToken = ""
		result.ConfirmArgs = nil
	}
	return result
}
