// Frozen comparison harness for the retired engine; never linked into Server.
package run

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

type Loop struct {
	contextWindow int
	gateway       *core.Gateway
	streamer      llm.Streamer
	sanitize      string
	locale        string
}

// WithContextWindow sets the configured total token capacity for this run.
func (l *Loop) WithContextWindow(tokens int) *Loop { l.contextWindow = tokens; return l }

// NewLoop 构造使用当前网关和隐私策略的单轮执行器。
func NewLoop(gateway *core.Gateway, streamer llm.Streamer, sanitize, locale string) *Loop {
	if sanitize == "" {
		sanitize = core.SanitizeFull
	}
	return &Loop{gateway: gateway, streamer: streamer, sanitize: sanitize, locale: locale}
}

// Run 执行请求隔离的查询与发布流程，所有模型正文必须先经过展示校验。
func (l *Loop) Run(ctx context.Context, sessionID, messageID string, history []llm.ChatMessage, page *contracts.AIChatContext, emit Emitter) error {
	if l == nil || l.gateway == nil || l.streamer == nil {
		return fmt.Errorf("agent loop is not configured")
	}
	if emit == nil {
		emit = func(contracts.AIChatSSEEvent) {}
	}
	refs := core.NewAnswerRefStore()
	ctx = core.WithAnswerRefs(ctx, refs)
	scope := refs.Scope()
	// 清理本次请求的临时锚点与预算，不清理同会话的其他请求。
	defer func() {
		l.gateway.ResetSessionSteps(scope)
		l.gateway.ResetMovieRefs(scope)
		l.gateway.ResetBookRefs(scope)
		l.gateway.ResetActorRefs(scope)
		l.gateway.ResetSourceURLs(scope)
	}()
	page = core.MoviePageContext(page)
	seedTurnEntities(l.gateway, scope, page)
	seq := 0
	// 为本次流式响应分配单调事件序号。
	nextSeq := func() int {
		seq++
		return seq
	}
	emit(contracts.AIChatSSEEvent{Type: "message_start", SessionID: sessionID, MessageID: messageID, Seq: nextSeq()})

	budget := BudgetForContext(l.contextWindow)
	messages := buildMessagesWithBudget(history, page, l.locale, budget)
	tools := l.toolSpecs()
	steps := 0
	stepLimit := l.gateway.StepLimit()
	progress := newRetrievalProgress()
	var repeated repeatedReads
	stalled := false
	needsInput := false
	repairs := 0
	overflowRetries := 0
	lastStepAnnounced := false
	protocolRetried := false
	awaitingToolCall := false
	var answerEvidence *contracts.AIAnswerEvidenceDTO
	userText := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			userText = history[i].Content
			break
		}
	}
	refs.SetQuery(userText)
	// 仅发布已经校验的正文或服务端生成的固定提示。
	emitText := func(text string) {
		if text != "" {
			emit(contracts.AIChatSSEEvent{Type: "text_delta", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(), Delta: text})
		}
	}
	// 将最终状态及实际展示的来源快照一同持久化。
	emitDone := func(status, reason string, retryable bool, reasonCode string) {
		if stalled && (status == "completed" || (status == "partial" && reasonCode == "")) {
			status, reason, retryable, reasonCode = "partial", "Repeated lookups returned the same results. Narrow the request or select a record to continue.", false, "repeated_reads"
		}
		emit(contracts.AIChatSSEEvent{
			Type: "message_done", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
			Outcome:        &contracts.AIChatOutcomeDTO{Status: status, Reason: reason, Retryable: retryable, ReasonCode: reasonCode},
			AnswerEvidence: answerEvidence,
		})
	}
	// 最多允许一次修正，之后以固定说明结束且不发布被拒绝草稿。
	reject := func() bool {
		if repairs > 0 || (stepLimit > 0 && steps >= stepLimit) {
			emitText(answerCopy(l.locale, "I could not verify the proposed movie answer. Retrieved source records remain available; please narrow the request or select a movie.", "未能核实拟回答的作品信息。已查到的来源记录仍可查看，请缩小范围或选择具体作品。", "回答に含まれる作品情報を確認できませんでした。取得済みの記録を確認し、条件を絞るか作品を選択してください。"))
			emitDone("partial", "Unverified draft was not published.", false, "answer_rejected")
			return false
		}
		repairs++
		messages = append(messages, llm.ChatMessage{Role: "system", Content: prompts.AnswerCorrectionPrompt()})
		return true
	}

	for {
		if ctx.Err() != nil {
			emitDone("cancelled", "The user cancelled this request before it finished.", false, "")
			return nil
		}
		if stepLimit > 0 && steps >= stepLimit {
			// End before another model call: the last batch may contain unexecuted
			// calls, which must not be sent back as an incomplete tool conversation.
			emitDone("partial", fmt.Sprintf("The configured limit of %d tool calls was reached. Completed results are preserved; the task is not finished.", stepLimit), true, "tool_step_limit")
			return nil
		}
		availableTools := tools
		choice := ""
		if stalled || repairs > 0 {
			availableTools = nil
			for _, spec := range tools {
				if spec.Name == core.SubmitAnswerName {
					availableTools = append(availableTools, spec)
				}
			}
			if len(availableTools) == 0 {
				choice = "none"
			}
		} else if !lastStepAnnounced && stepLimit > 0 && steps == stepLimit-1 {
			messages = append(messages, llm.ChatMessage{Role: "system", Content: prompts.LastToolStepPrompt()})
			lastStepAnnounced = true
		}
		if estimatedRequestBytes(messages, availableTools) > budget.Trigger {
			emit(contracts.AIChatSSEEvent{Type: "context_status", Seq: nextSeq(), Context: &contracts.AIContextStatusDTO{Phase: "compacting"}})
			compacted, changed, degraded := l.compactWorkingContext(ctx, messages, availableTools)
			if changed {
				messages = compacted
			}
			phase := "ready"
			if degraded || !changed {
				phase = "limited"
			}
			emit(contracts.AIChatSSEEvent{Type: "context_status", Seq: nextSeq(), Context: &contracts.AIContextStatusDTO{Phase: phase}})
		}
		if ctx.Err() != nil {
			continue
		}
		if estimatedRequestBytes(messages, availableTools) > budget.Input {
			status := "needs_input"
			if steps > 0 {
				status = "partial"
			}
			emitDone(status, "The current input and required context remain too large after compaction. Shorten this request and continue in the same conversation; saved history is preserved.", false, "context_input_too_large")
			return nil
		}
		// Never publish raw thinking or partial prose, including on cancellation.
		emit(contracts.AIChatSSEEvent{Type: "answer_progress", SessionID: sessionID, MessageID: messageID, Seq: nextSeq()})
		modelCtx, cancelModel := context.WithTimeout(ctx, 2*time.Minute)
		turn, err := l.streamer.StreamTurn(modelCtx, llm.TurnRequest{Messages: messages, Tools: availableTools, ToolChoice: choice, MaxTokens: budget.Output, MaxOutputBytes: 256 * 1024}, nil)
		cancelModel()
		if ctx.Err() != nil {
			emitDone("cancelled", "The user cancelled this request before it finished.", false, "")
			return nil
		}
		if err != nil {
			if llm.IsContextOverflow(err) && overflowRetries < 1 {
				overflowRetries++
				emit(contracts.AIChatSSEEvent{Type: "context_status", Seq: nextSeq(), Context: &contracts.AIContextStatusDTO{Phase: "compacting"}})
				compacted, changed, degraded := l.compactWorkingContext(ctx, messages, availableTools)
				phase := "ready"
				if degraded || !changed {
					phase = "limited"
				}
				emit(contracts.AIChatSSEEvent{Type: "context_status", Seq: nextSeq(), Context: &contracts.AIContextStatusDTO{Phase: phase}})
				if changed {
					messages = compacted
					continue
				}
			}
			if ctx.Err() != nil {
				emitDone("cancelled", "The user cancelled this request before it finished.", false, "")
				return nil
			}
			if llm.IsContextOverflow(err) {
				status := "needs_input"
				if steps > 0 {
					status = "partial"
				}
				emitDone(status, "The provider's context limit was reached after recovery. Shorten the current request and continue in this conversation.", false, "context_input_too_large")
				return nil
			}
			reason, code := providerFailureReason(err)
			emitDone("failed", reason, true, code)
			return fmt.Errorf("model response could not be completed")
		}
		if len(turn.ToolCalls) == 0 {
			if awaitingToolCall || core.HasTextToolEnvelope(turn.Content) {
				if !protocolRetried && repairs == 0 && !stalled && len(availableTools) > 0 {
					protocolRetried, awaitingToolCall = true, true
					messages = append(messages, llm.ChatMessage{Role: "system", Content: prompts.ToolProtocolRecoveryPrompt()})
					continue
				}
				status := "failed"
				if steps > 0 {
					status = "partial"
				}
				emitDone(status, "The model did not send a structured tool call. The requested action did not run.", true, "provider_tool_protocol")
				return nil
			}
			if core.ProseNeedsReferences(turn.Content, refs) {
				if reject() {
					continue
				}
				return nil
			}
			emitText(turn.Content)
			if strings.TrimSpace(turn.Content) == "" {
				emitDone("failed", "The model returned no answer.", true, "provider_empty")
			} else if needsInput {
				emitDone("needs_input", "A local entity needs the user's selection or a more specific name.", false, "")
			} else if len(progress.failures)+len(progress.pages) > 0 {
				reason := "Some requested evidence could not be fully retrieved."
				if len(progress.failures) > 0 {
					reason = "One or more retrievals failed; the answer contains only confirmed results."
				}
				emitDone("partial", reason, len(progress.failures) > 0, "")
			} else {
				emitDone("completed", "", false, "")
			}
			return nil
		}

		awaitingToolCall = false
		invalidBatch := false
		for _, call := range turn.ToolCalls {
			if stalled && (call.Name() != core.SubmitAnswerName || len(turn.ToolCalls) != 1) {
				emitDone("partial", "", false, "")
				return nil
			}
			if (call.Name() == core.SubmitAnswerName && len(turn.ToolCalls) != 1) || (repairs > 0 && call.Name() != core.SubmitAnswerName) {
				invalidBatch = true
			}
		}
		if invalidBatch {
			if reject() {
				continue
			}
			return nil
		}
		for i := range turn.ToolCalls {
			if turn.ToolCalls[i].ID == "" {
				turn.ToolCalls[i].ID = fmt.Sprintf("call_%d_%d", steps, i)
			}
		}
		assistant := llm.ChatMessage{Role: "assistant", ToolCalls: turn.ToolCalls}
		messages = append(messages, assistant)
		requestHash, observationHash := sha256.New(), sha256.New()
		readsOnly := true
		for _, call := range turn.ToolCalls {
			if ctx.Err() != nil {
				emitDone("cancelled", "The user cancelled this request before it finished.", false, "")
				return nil
			}
			steps++
			toolCallID := call.ID
			if toolCallID == "" {
				toolCallID = fmt.Sprintf("call_%d", steps)
			}
			emit(contracts.AIChatSSEEvent{
				Type: "tool_call_started", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
				ToolCallID: toolCallID, Name: call.Name(),
			})
			token, args := extractConfirmToken(nonzeroJSON(call.Args()))
			result := core.Result{}
			def, registered := l.gateway.Registry().Get(call.Name())
			if def.Permission == core.PermissionWritePreview && writeHasUnsupportedCodes(args, refs, userText) {
				result = rejectedAnswerResult()
			} else {
				result = l.gateway.Invoke(ctx, core.Call{
					Name:       call.Name(),
					Args:       args,
					SessionID:  sessionID,
					Channel:    core.ChannelChat,
					ConfirmTok: token,
					Sanitize:   l.sanitize,
				})
			}
			if result.OK {
				if isBookLibraryTool(call.Name()) {
					l.gateway.RememberBookRefs(scope, core.ExtractBookRefs(result))
				} else {
					l.gateway.RememberMovieRefs(scope, core.ExtractMovieRefs(result))
					l.gateway.RememberActorNames(scope, core.ExtractActorNames(result))
					l.gateway.RememberSourceURLs(scope, core.ExtractSourceURLs(result))
				}
			}
			if call.Name() != core.SubmitAnswerName {
				progress.observe(call.Name(), args, def, result)
			}
			if !registered || (def.Permission == core.PermissionRead && def.Domain == core.DomainQuery && call.Name() != "get_task_status") {
				fingerprintRead(requestHash, observationHash, call.Name(), args, result)
			} else {
				readsOnly = false
			}
			resolution := entityResolutionFromResult(call.Name(), result)
			if resolution != nil {
				if resolution.Status == "matched" {
					for _, candidate := range resolution.Candidates {
						if candidate.MovieID != "" {
							l.gateway.RememberMovieRefs(scope, []core.MovieRef{{ID: candidate.MovieID, Title: candidate.Title, Code: candidate.Code}})
						}
						if candidate.ActorName != "" {
							l.gateway.RememberActorNames(scope, []string{candidate.ActorName})
						}
					}
				} else {
					needsInput = true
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
			movies := presentMovieCards(call.Name(), result)
			books := presentBookCards(call.Name(), result)
			if len(movies) > 0 {
				publication := &core.AnswerSubmission{}
				for _, movie := range movies {
					if ref, ok := refs.LocalMovie(movie.MovieID); ok {
						publication.Items = append(publication.Items, core.AnswerItem{Ref: ref})
					}
				}
				_, movies, answerEvidence = renderAnswer(publication, l.locale)
			}
			providerRows := providerTitleRows(call.Name(), result)
			toolEvidence := evidenceForTool(call.Name(), result)
			if call.Name() == core.SubmitAnswerName {
				toolEvidence = nil
			} // May contain multiple sources; use the final per-record snapshot.
			emit(contracts.AIChatSSEEvent{
				Type: "tool_call_result", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
				ToolCallID: toolCallID, Name: call.Name(), OK: &ok, Summary: summary, Truncated: result.Truncated,
				Movies: movies, Books: books, ProviderRows: providerRows, Resolution: resolution, Evidence: toolEvidence,
			})
			if len(movies) > 0 {
				emit(contracts.AIChatSSEEvent{
					Type: "movie_cards", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
					ToolCallID: toolCallID, Name: call.Name(), Movies: movies,
				})
			}
			if len(books) > 0 {
				emit(contracts.AIChatSSEEvent{
					Type: "book_cards", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
					ToolCallID: toolCallID, Name: call.Name(), Books: books,
				})
			}
			if result.Answer != nil && result.OK && call.Name() == core.SubmitAnswerName {
				text, cards, snapshot := renderAnswer(result.Answer, l.locale)
				answerEvidence = snapshot
				emitText(text)
				if len(cards) > 0 {
					emit(contracts.AIChatSSEEvent{Type: "movie_cards", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(), Name: call.Name(), ToolCallID: toolCallID, Movies: cards})
				}
				status := "completed"
				if result.Answer.Query != "" {
					status = "needs_input"
				}
				if len(progress.failures)+len(progress.pages) > 0 {
					status = "partial"
				}
				if needsInput {
					status = "needs_input"
				}
				emitDone(status, "", false, "")
				return nil
			}
			if result.ConfirmToken != "" {
				confirmArgs := result.ConfirmArgs
				if len(confirmArgs) == 0 {
					confirmArgs = args
				}
				emit(contracts.AIChatSSEEvent{
					Type: "confirm_required", SessionID: sessionID, MessageID: messageID, Seq: nextSeq(),
					ToolCallID: toolCallID, Name: call.Name(),
					ConfirmToken: result.ConfirmToken, ExpiresAt: result.ExpiresAt,
					Changes:   confirmChanges(result.Changes),
					Arguments: confirmArgs,
					Summary:   summary,
					OK:        &ok,
				})
				emitDone("needs_confirmation", "A write preview is ready. Confirm it to save the changes.", false, "confirmation_required")
				return nil
			}
			payload, _ := json.Marshal(result)
			messages = append(messages, llm.ChatMessage{
				Role:       "tool",
				ToolCallID: toolCallID,
				Content:    wrapToolContent(payload),
			})
			if call.Name() == core.SubmitAnswerName || (result.Error != nil && result.Error.Code == "AI_ANSWER_REJECTED") {
				if len(turn.ToolCalls) > 1 {
					emitDone("partial", "A proposed answer could not be verified.", false, "answer_rejected")
					return nil
				}
				if !reject() {
					return nil
				}
				break
			}
			if stepLimit > 0 && steps >= stepLimit {
				break
			}
		}
		if !readsOnly {
			repeated = repeatedReads{}
			continue
		}
		if ctx.Err() != nil || (stepLimit > 0 && steps >= stepLimit) {
			continue
		}
		switch repeated.observe(readBatch{[32]byte(requestHash.Sum(nil)), [32]byte(observationHash.Sum(nil))}) {
		case 1:
			messages = append(messages, llm.ChatMessage{Role: "system", Content: prompts.RepeatedReadsPrompt()})
		case 2:
			stalled = true
			messages = append(messages, llm.ChatMessage{Role: "system", Content: prompts.StalledAnswerPrompt()})
		}
	}
}

func (l *Loop) toolSpecs() []llm.ToolSpec {
	defs := l.gateway.Registry().ListByPermission(map[string]bool{
		core.PermissionRead:         true,
		core.PermissionWritePreview: true,
	})
	out := make([]llm.ToolSpec, 0, len(defs))
	for _, def := range defs {
		out = append(out, llm.ToolSpec{
			Name:        def.Name,
			Description: def.Description,
			Parameters:  def.ParamsSchema.JSONSchemaMap(),
		})
	}
	return out
}

// compactWorkingContext replaces settled history atomically, retaining all
// system constraints and the latest user request verbatim. A small final tool
// batch stays intact; an oversized batch is summarized as data in its entirety.
func (l *Loop) compactWorkingContext(ctx context.Context, messages []llm.ChatMessage, tools []llm.ToolSpec) ([]llm.ChatMessage, bool, bool) {
	latest := -1
	for i, m := range messages {
		if m.Role == "user" {
			latest = i
		}
	}
	if latest < 0 {
		return messages, false, false
	}
	keepFrom := len(messages)
	for i := len(messages) - 1; i > latest; i-- {
		if messages[i].Role == "assistant" && len(messages[i].ToolCalls) > 0 {
			if estimatedRequestBytes(messages[i:], nil) < 12*1024 {
				keepFrom = i
			}
			break
		}
	}
	var source, fixed []llm.ChatMessage
	for i, m := range messages {
		if m.Role == "system" {
			fixed = append(fixed, m)
			continue
		}
		if i == latest || i >= keepFrom {
			continue
		}
		source = append(source, m)
	}
	if len(source) == 0 {
		return messages, false, false
	}
	// Bound the summary request independently of the overflowing task request.
	// Serialize each complete message into text; tool JSON is never half replayed.
	var excerpts []llm.ChatMessage
	perMessage := min(2048, 12*1024/len(source))
	if perMessage < 80 {
		perMessage = 80
	}
	for _, m := range source {
		raw, _ := json.Marshal(m)
		excerpts = append(excerpts, llm.ChatMessage{Role: "user", Content: MemoryExcerpt(string(raw), perMessage)})
	}
	summary, err := SummarizeMemory(ctx, l.streamer, "", excerpts, l.contextWindow)
	degraded := err != nil
	if ctx.Err() != nil {
		return messages, false, false
	}
	if degraded {
		// No repeated summary retries: retain bounded excerpts, disclose loss.
		raw, _ := json.Marshal(excerpts)
		summary = "Summary generation failed. Partial historical excerpts follow; missing details must be retrieved again.\n" + MemoryExcerpt(string(raw), MemoryBytes-200)
	}
	out := append(fixed, MemoryMessage(summary), messages[latest])
	for _, m := range messages[keepFrom:] {
		if m.Role != "system" {
			out = append(out, m)
		}
	}
	if estimatedRequestBytes(out, tools) >= estimatedRequestBytes(messages, tools) {
		return messages, false, degraded
	}
	return out, true, degraded
}
