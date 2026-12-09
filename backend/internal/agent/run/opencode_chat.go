package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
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

// chatTurn is the host's tool authority and UI state for one native OpenCode session.
type chatTurn struct {
	ctx                              context.Context
	stop                             context.CancelFunc
	gateway                          *core.Gateway
	streamer                         llm.Streamer
	refs                             *core.AnswerRefStore
	emit                             Emitter
	session, locale, sanitize, query string
	history                          []llm.ChatMessage
	nativeTurns                      int
	pageContext                      string
	publishedStates                  []string
	providerRetry                    error
	conversationOnly                 bool
	intermediateText                 bool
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
func OpenCodeChat(ctx context.Context, engine *opencode.Session, gw *core.Gateway, streamer llm.Streamer, session string, history []llm.ChatMessage, page *contracts.AIChatContext, sanitize, locale string, window int, conversationOnly bool, emit Emitter) error {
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
	// 原生事件流和工具网关并发回调，保证 UI 事件有序且终态之后不会再发布。
	var eventMu sync.Mutex
	closed := false
	publish := func(event contracts.AIChatSSEEvent) {
		// 锁只覆盖单个事件，不占用模型请求和工具调用的网关锁。
		eventMu.Lock()
		defer eventMu.Unlock()
		if closed {
			return
		}
		closed = event.Type == "message_done"
		emit(event)
	}
	t := &chatTurn{conversationOnly: conversationOnly, ctx: child, stop: stop, gateway: gw, streamer: streamer, refs: refs, emit: publish, session: session, locale: locale, sanitize: sanitize, budget: BudgetForContext(window), progress: newRetrievalProgress(), tools: map[string]llm.ToolSpec{}}

	lastUser := len(history) - 1
	for lastUser >= 0 && history[lastUser].Role != "user" {
		lastUser--
	}
	if lastUser >= 0 {
		t.query = history[lastUser].Content
	}
	var defs []core.ToolDefinition
	if !conversationOnly {
		defs = gw.Registry().ListByPermission(map[string]bool{core.PermissionRead: true, core.PermissionWritePreview: true})
	}
	if core.IsSingleMovieRequest(t.query) {
		// Publish a standalone pick once, through the verified terminal submission.
		defs = slices.DeleteFunc(defs, func(d core.ToolDefinition) bool { return d.Name == core.PresentMoviesName })
	}

	var names []string
	for _, d := range defs {
		names = append(names, d.Name)
	}
	catalog := strings.Join(names, ",")

	engine.SelectToolset(catalog)
	if lastUser >= 0 {
		t.history = publishedHistoryWithBudget(history[:lastUser+1], nil, t.budget)
		t.history = t.history[:len(t.history)-1]
		t.pageContext = prompts.PageContextPrompt(page)
		if engine.Completed > 0 && len(t.history) != engine.Bootstrap+2*engine.Completed {
			engine.Discard()
			engine.SelectToolset(catalog)
		}
		if engine.Completed == 0 {
			engine.Bootstrap = len(t.history)
		}
		t.nativeTurns = engine.Completed
		for n := 0; n < t.nativeTurns; n++ {
			text := t.history[engine.Bootstrap+n*2+1].Content
			state := ""
			if at := strings.LastIndex(text, "<historical_turn>"); at >= 0 && strings.HasSuffix(text, "</historical_turn>") {
				state = text[at:]
			}
			t.publishedStates = append(t.publishedStates, state)
		}
		t.history = t.history[:engine.Bootstrap]
	}
	refs.SetQuery(t.query)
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
	publish(contracts.AIChatSSEEvent{Type: "answer_progress"})
	answer, err := engine.Run(child, t.query, prompts.OpenCodeLibraryPrompt(locale, conversationOnly), catalog, mcp.ChatTools(defs, nil), handler, func(phase string) {
		// 仅发布引擎报告的进度，不把思考文本或草稿发给界面。
		if child.Err() == nil {
			publish(contracts.AIChatSSEEvent{Type: "answer_progress", Name: phase})
		}
	})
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
		if t.providerRetry != nil {
			reason, code := providerFailureReason(t.providerRetry)
			t.finish("failed", code, reason, true)
			return fmt.Errorf("%s", reason)
		}
		t.finish("failed", "opencode_unavailable", err.Error(), true)
		return err
	}
	if core.HasTextToolEnvelope(answer) {
		t.finish("partial", "provider_tool_protocol", "The model did not send a structured tool call.", true)
		return nil
	}
	if core.ProseNeedsReferences(answer, refs) {
		t.rejectAnswer()
		return nil
	}
	if strings.TrimSpace(answer) == "" {
		t.finish("failed", "provider_empty", "The model returned no answer.", true)
		return nil
	}
	engine.Completed++
	engine.ResumeOK = !t.intermediateText && ctx.Err() == nil
	t.text(answer)
	t.complete(false)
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
func (t *chatTurn) complete(singleRecommendation bool) {
	status := "completed"
	if t.progress.incomplete(singleRecommendation) {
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
	var specs []llm.ToolSpec
	seen := make(map[string]bool, len(request.Tools))
	for _, tool := range request.Tools {
		s, ok := t.tools[strings.TrimPrefix(tool.Function.Name, "curated_")]
		if !ok || seen[s.Name] || tool.Function.Name != "curated_"+s.Name {
			http.Error(w, "unexpected tool", 403)
			return
		}
		seen[s.Name] = true
		specs = append(specs, s)
	}
	if !t.conversationOnly && !seen[core.SubmitAnswerName] {
		t.failure = fmt.Errorf("OpenCode did not connect to Curated chat tools")
		t.finish("failed", "opencode_tools_unavailable", t.failure.Error(), true)
		http.Error(w, "tools unavailable", 503)
		return
	}
	if limit := t.gateway.StepLimit(); limit > 0 && t.steps >= limit {
		t.finish("partial", "tool_step_limit", "The configured tool limit was reached.", true)
		http.Error(w, "turn closed", 410)
		return
	}
	// 保留引擎生成的系统指令、当前输入和工具记录，补充用户实际可见的上下文。
	messages := make([]llm.ChatMessage, 0, len(request.Messages)+len(t.history)+1)
	seeded := false
	userIndex := 0
	for _, m := range request.Messages {
		if !seeded && m.Role == "system" {
			m.Content = cleanEngineInstructions(m.Content)
		}
		if !seeded && m.Role == "user" {
			messages = append(messages, t.history...)
			seeded = true
		}
		if m.Role == "user" {
			if userIndex > 0 && userIndex <= len(t.publishedStates) && t.publishedStates[userIndex-1] != "" {
				messages = append(messages, llm.ChatMessage{Role: "assistant", Content: t.publishedStates[userIndex-1]})
			}
			if userIndex == t.nativeTurns && t.pageContext != "" {
				messages = append(messages, llm.ChatMessage{Role: "system", Content: t.pageContext})
			}
			userIndex++
		}
		for i := range m.ToolCalls {
			m.ToolCalls[i].Function.Name = strings.TrimPrefix(m.ToolCalls[i].Name(), "curated_")
		}
		if m.Role == "tool" {
			m.Content = wrapToolContent([]byte(m.Content))
		}
		messages = append(messages, m)
	}
	if !seeded {
		http.Error(w, "missing turn", 400)
		return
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
	if limit := t.gateway.StepLimit(); !t.conversationOnly && limit > 0 && t.steps == limit-1 {
		input.Messages = append(input.Messages, llm.ChatMessage{Role: "system", Content: prompts.LastToolStepPrompt()})
	}
	w.Header().Set("Content-Type", "text/event-stream")
	streamed := false
	turn, err := t.streamer.StreamTurn(ctx, input, func(text string) {
		// 草稿分块只流向本机引擎，最终正文走原有发布校验。
		if text == "" || ctx.Err() != nil {
			return
		}
		streamed = true
		if err := writeModelChunk(w, map[string]any{"role": "assistant", "content": text}, nil); err != nil {
			cancel()
		}
	})
	if err != nil {
		// 首次临时 HTTP 失败保留为引擎可观察的失败步骤，重试由 OpenCode 调度。
		var status *llm.HTTPError
		if t.providerRetry == nil && !streamed && ctx.Err() == nil && errors.As(err, &status) && (status.Status == 429 || status.Status >= 500 && status.Status <= 599) {
			t.providerRetry = err
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status.Status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": "Model provider temporarily unavailable"}})
			return
		}
		if t.ctx.Err() == nil {
			reason, code := providerFailureReason(err)
			t.failure = fmt.Errorf("%s", reason)
			t.finish("failed", code, reason, true)
		}
		if !streamed {
			http.Error(w, "provider unavailable", 502)
		}
		return
	}
	t.providerRetry = nil
	if t.conversationOnly && len(turn.ToolCalls) > 0 {
		t.finish("failed", "provider_tool_protocol", "Unexpected tool call in a conversation-only trial.", false)
		return
	}
	if len(turn.ToolCalls) > 0 && strings.TrimSpace(turn.Content) != "" {
		t.intermediateText = true
	}
	// A terminal evidence submission must stand alone before any sibling tool executes.
	for _, call := range turn.ToolCalls {
		if call.Name() == core.SubmitAnswerName && len(turn.ToolCalls) > 1 {
			t.finish("partial", "answer_rejected", "Mixed answer submission withheld.", false)
			http.Error(w, "turn closed", 410)
			return
		}
	}
	delta := map[string]any{"role": "assistant"}
	if !streamed {
		delta["content"] = turn.Content
	}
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
	if !streamed || len(turn.ToolCalls) > 0 {
		if err := writeModelChunk(w, delta, nil); err != nil {
			return
		}
	}
	if err := writeModelChunk(w, map[string]any{}, reason); err == nil {
		fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

func cleanEngineInstructions(content string) string {
	// 固定版把主机平台与临时绝对路径放在此块；保留其余执行指令。
	before, rest, found := strings.Cut(content, "<env>")
	if found {
		_, after, _ := strings.Cut(rest, "</env>")
		content = strings.TrimSpace(before + after)
	}
	// 固定版为工作区说明添加绝对文件名；仅隐藏来源路径，保留说明正文。
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "Instructions from: ") {
			lines[i] = "Instructions from: Curated"
		}
	}
	return strings.Join(lines, "\n")
}

// writeModelChunk 将一个 OpenAI 兼容分块即时交给私有引擎。
func writeModelChunk(w http.ResponseWriter, delta map[string]any, finish any) error {
	choice := map[string]any{"index": 0, "delta": delta, "finish_reason": finish}
	b, err := json.Marshal(map[string]any{"id": "curated", "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": "chat", "choices": []any{choice}})
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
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
		t.complete(result.Answer.SingleRecommendation)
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
