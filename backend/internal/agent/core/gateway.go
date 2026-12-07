package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrToolNotFound     = errors.New("tool not found")
	ErrInvalidArgs      = errors.New("invalid tool arguments")
	ErrPermissionDenied = errors.New("tool permission denied")
	ErrRateLimited      = errors.New("tool rate limited")
	ErrConfirmRequired  = errors.New("confirm token required")
	ErrConfirmExpired   = errors.New("confirm token expired")
)

// Gateway runs the seven-step tool pipeline. Every channel must enter here.
type Gateway struct {
	registry   *Registry
	confirm    *ConfirmStore
	audit      AuditSink
	settings   func() Settings
	budget     *budgetTracker
	movieRefs  *MovieRefStore
	bookRefs   *BookRefStore
	actorRefs  *ActorRefStore
	sourceURLs *SourceURLStore
	now        func() time.Time
}

func NewGateway(registry *Registry, confirm *ConfirmStore, audit AuditSink, settings func() Settings) *Gateway {
	if settings == nil {
		settings = func() Settings { return Settings{} }
	}
	if confirm == nil {
		confirm = NewConfirmStore()
	}
	return &Gateway{
		registry:   registry,
		confirm:    confirm,
		audit:      audit,
		settings:   settings,
		budget:     newBudgetTracker(),
		movieRefs:  NewMovieRefStore(),
		bookRefs:   NewBookRefStore(),
		actorRefs:  NewActorRefStore(),
		sourceURLs: NewSourceURLStore(),
		now:        time.Now,
	}
}

// WithRegistry keeps task-only tools private while sharing the process write budget and audit sink.
func (g *Gateway) WithRegistry(registry *Registry) *Gateway {
	child := NewGateway(registry, nil, g.audit, g.settings)
	child.budget = g.budget
	return child
}

func (g *Gateway) Invoke(ctx context.Context, call Call) Result {
	started := g.now()
	if call.Channel == "" {
		call.Channel = ChannelChat
	}
	if call.Sanitize == "" {
		call.Sanitize = SanitizeFull
	}

	result, perm, resultKind, errCode := g.invoke(ctx, call)
	if g.audit != nil {
		_ = g.audit.RecordInvocation(ctx, AuditRecord{
			Channel:     call.Channel,
			SessionID:   call.SessionID,
			ToolName:    call.Name,
			Permission:  perm,
			ArgsSummary: ArgsSummary(call.Args),
			Result:      resultKind,
			ErrorCode:   errCode,
			DurationMs:  g.now().Sub(started).Milliseconds(),
		})
	}
	return result
}

func (g *Gateway) invoke(ctx context.Context, call Call) (Result, string, string, string) {
	def, ok := g.registry.Get(call.Name)
	if !ok {
		return fail(ErrToolNotFound, "AI_TOOL_NOT_FOUND", "unknown tool"), "", ResultRejected, "AI_TOOL_NOT_FOUND"
	}
	settings := g.settings()
	writeBudgetKey := call.SessionID
	if settings.GlobalWriteLimit {
		writeBudgetKey = "_global"
	}

	if def.NormalizeArgs != nil {
		normalized, err := def.NormalizeArgs(call.Args)
		if err != nil {
			return fail(ErrInvalidArgs, "AI_TOOL_INVALID_ARGS", err.Error()), def.Permission, ResultRejected, "AI_TOOL_INVALID_ARGS"
		}
		call.Args = normalized
	}

	if _, err := ValidateArgs(def.ParamsSchema, call.Args); err != nil {
		return fail(ErrInvalidArgs, "AI_TOOL_INVALID_ARGS", err.Error()), def.Permission, ResultRejected, "AI_TOOL_INVALID_ARGS"
	}

	taskApply := def.Permission == PermissionUserTagTask && hasUserTagTaskGrant(ctx, call)
	if def.Permission == PermissionUserTagTask && (!taskApply || settings.Disabled || settings.ReadOnly) {
		return fail(ErrPermissionDenied, "AI_TOOL_PERMISSION_DENIED", "user tag task grant required"), def.Permission, ResultRejected, "AI_TOOL_PERMISSION_DENIED"
	}
	apply := taskApply || strings.TrimSpace(call.ConfirmTok) != "" && (def.Permission == PermissionWriteApply || def.Apply != nil)

	if err := allowCall(def, call, settings); err != nil && !taskApply {
		code := "AI_TOOL_PERMISSION_DENIED"
		if errors.Is(err, ErrConfirmRequired) || (call.ConfirmTok == "" && def.Permission == PermissionWriteApply) {
			code = "AI_CONFIRM_REQUIRED"
		}
		return fail(ErrPermissionDenied, code, err.Error()), def.Permission, ResultRejected, code
	}

	// Human confirmation and external read-only MCP sessions are outside the
	// internal chat per-turn step budget (MCP enforces its own read rate limit).
	if !apply && call.Channel != ChannelMCP {
		stepKey := call.SessionID
		if refs := AnswerRefsFromContext(ctx); refs != nil {
			stepKey = refs.Scope()
		}
		step := g.budget.addStep(stepKey)
		if limit := settings.stepLimit(); limit > 0 && step > limit {
			return fail(ErrRateLimited, "AI_RATE_LIMITED", "tool step limit reached"), def.Permission, ResultRejected, "AI_RATE_LIMITED"
		}
	}
	if apply {
		if g.budget.writeCount(writeBudgetKey, g.now()) >= settings.writePerMinute() {
			return fail(ErrRateLimited, "AI_RATE_LIMITED", "write rate limit reached"), def.Permission, ResultRejected, "AI_RATE_LIMITED"
		}
	}

	if apply && !taskApply {
		preconditions, err := g.confirm.ConsumePreview(call.ConfirmTok, call.SessionID, call.Name, call.Args)
		if err != nil {
			return fail(ErrConfirmExpired, "AI_CONFIRM_EXPIRED", err.Error()), def.Permission, ResultRejected, "AI_CONFIRM_EXPIRED"
		}
		call.Preconditions = preconditions
	}

	timeout := ReadTimeout
	if def.Permission != PermissionRead || apply {
		timeout = WriteTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	handler := def.Handler
	if apply && def.Apply != nil {
		handler = def.Apply
	}
	handlerCall := call
	if refs := AnswerRefsFromContext(ctx); refs != nil && def.Permission == PermissionRead {
		// Read anchors use a request scope; audit and confirmation keep the real session.
		handlerCall.SessionID = refs.Scope()
	}
	raw, err := handler(callCtx, handlerCall)
	if err != nil {
		return fail(err, "AI_CHAT_FAILED", err.Error()), def.Permission, ResultError, "AI_CHAT_FAILED"
	}
	if raw.Error != nil {
		kind := ResultError
		if raw.Error.Code == "AI_CONFIRM_REQUIRED" {
			kind = ResultPreviewed
		}
		return raw, def.Permission, kind, raw.Error.Code
	}

	if !apply && def.Permission == PermissionWritePreview && raw.ConfirmToken == "" && len(raw.Changes) > 0 {
		rec, issueErr := g.confirm.Issue(call.SessionID, call.Name, call.Args, raw.Preconditions...)
		if issueErr == nil {
			raw.ConfirmToken = rec.Token
			raw.ExpiresAt = rec.ExpiresAt.UTC().Format(time.RFC3339)
			raw.ConfirmArgs = append(json.RawMessage(nil), call.Args...)
		}
	}
	if apply {
		g.budget.addWrite(writeBudgetKey, g.now())
	}

	if !raw.OK && raw.Error == nil {
		raw.OK = true
	}
	if refs := AnswerRefsFromContext(ctx); refs != nil && def.Permission == PermissionRead {
		raw.AnswerRefs = refs.capture(call.Name, raw, call.Sanitize != SanitizeMinimal)
	}
	raw.Data = Project(raw.Data, call.Sanitize)
	kind := ResultOK
	if apply || def.Permission == PermissionSnapshotWrite {
		kind = ResultConfirmed
	} else if def.Permission == PermissionWritePreview {
		kind = ResultPreviewed
	} else if def.Permission == PermissionWriteApply {
		kind = ResultConfirmed
	}
	return raw, def.Permission, kind, ""
}

func fail(err error, code, message string) Result {
	if message == "" && err != nil {
		message = err.Error()
	}
	return Result{
		OK: false,
		Error: &ToolError{
			Code:    code,
			Message: message,
		},
	}
}

func (g *Gateway) Registry() *Registry { return g.registry }

func (g *Gateway) StepLimit() int {
	if g == nil {
		return DefaultStepLimit
	}
	return g.settings().stepLimit()
}

// ResetSessionSteps clears the per-turn tool-step counter. P-10 bounds one
// user turn, not the lifetime of a persisted session.
func (g *Gateway) ResetSessionSteps(sessionID string) {
	if g == nil || g.budget == nil {
		return
	}
	g.budget.resetSteps(sessionID)
}

func (g *Gateway) MovieRefs() *MovieRefStore {
	if g == nil {
		return nil
	}
	return g.movieRefs
}

func (g *Gateway) RememberMovieRefs(sessionID string, refs []MovieRef) {
	if g == nil || g.movieRefs == nil {
		return
	}
	g.movieRefs.Remember(sessionID, refs)
}

func (g *Gateway) ResetMovieRefs(sessionID string) {
	if g == nil || g.movieRefs == nil {
		return
	}
	g.movieRefs.Reset(sessionID)
}

// BookRefs 返回本轮漫画/写真引用库，供 present 工具校验。
func (g *Gateway) BookRefs() *BookRefStore {
	if g == nil {
		return nil
	}
	return g.bookRefs
}

// RememberBookRefs 把本轮搜索/详情读到的书记录进独立引用库。
func (g *Gateway) RememberBookRefs(sessionID string, refs []BookRef) {
	if g == nil || g.bookRefs == nil {
		return
	}
	g.bookRefs.Remember(sessionID, refs)
}

// ResetBookRefs 清空本轮书引用，避免跨轮授信。
func (g *Gateway) ResetBookRefs(sessionID string) {
	if g == nil || g.bookRefs == nil {
		return
	}
	g.bookRefs.Reset(sessionID)
}

func (g *Gateway) ActorRefs() *ActorRefStore {
	if g == nil {
		return nil
	}
	return g.actorRefs
}

func (g *Gateway) RememberActorNames(sessionID string, names []string) {
	if g == nil || g.actorRefs == nil {
		return
	}
	g.actorRefs.Remember(sessionID, names)
}

func (g *Gateway) ResetActorRefs(sessionID string) {
	if g == nil || g.actorRefs == nil {
		return
	}
	g.actorRefs.Reset(sessionID)
}

func (g *Gateway) SourceURLs() *SourceURLStore {
	if g == nil {
		return nil
	}
	return g.sourceURLs
}

func (g *Gateway) RememberSourceURLs(sessionID string, urls []string) {
	if g == nil || g.sourceURLs == nil {
		return
	}
	g.sourceURLs.Remember(sessionID, urls)
}

func (g *Gateway) ResetSourceURLs(sessionID string) {
	if g == nil || g.sourceURLs == nil {
		return
	}
	g.sourceURLs.Reset(sessionID)
}

func ResultJSON(result Result) json.RawMessage {
	encoded, err := json.Marshal(result)
	if err != nil {
		return json.RawMessage(`{"ok":false,"error":{"code":"AI_CHAT_FAILED","message":"encode failed"}}`)
	}
	return encoded
}

func (g *Gateway) IssuePreview(sessionID, toolName string, args json.RawMessage) (ConfirmRecord, error) {
	if g == nil || g.confirm == nil {
		return ConfirmRecord{}, fmt.Errorf("confirm store unavailable")
	}
	return g.confirm.Issue(sessionID, toolName, args)
}
