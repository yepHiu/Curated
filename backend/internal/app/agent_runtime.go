package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/run"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/mcp"
	"curated-backend/internal/opencode"
	"curated-backend/internal/storage"
	"curated-backend/internal/version"
)

type agentRuntime struct {
	engines    opencode.Sessions
	runsMu     sync.Mutex
	activeRuns map[string]context.CancelFunc
	chatGates  map[string]*aiChatGate
	applyMu    sync.Mutex
	once       sync.Once
	gateway    *core.Gateway
	mcpOnce    sync.Once
	mcpServer  *mcp.Server
}

type agentAuditSink struct {
	store *storage.SQLiteStore
}

func (s agentAuditSink) RecordInvocation(ctx context.Context, rec core.AuditRecord) error {
	if run, ok := ctx.Value(aiRunContextKey{}).(*aiRunObservation); ok {
		run.row.ToolCalls++
		run.row.SessionID = rec.SessionID
		if rec.ErrorCode != "" && run.row.ErrorCode == "" {
			run.row.ErrorCode = rec.ErrorCode
		}
	}
	if s.store == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.store.InsertAIToolInvocation(
		ctx,
		rec.Channel,
		rec.SessionID,
		rec.ToolName,
		rec.Permission,
		"", // New audit records contain metadata only, never user text or arguments.
		rec.Result,
		rec.ErrorCode,
		rec.DurationMs,
	)
}

func (a *App) ensureAgentGateway() *core.Gateway {
	a.agentRT.once.Do(func() {
		reg := core.NewRegistry()
		if err := tools.RegisterQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent query tools failed")
		}
		if err := tools.RegisterExtendedQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent extended query tools failed")
		}
		if err := tools.RegisterCurationTools(reg, a.store); err != nil && a.logger != nil {
			a.logger.Warn("register library curation tools failed")
		}
		if err := tools.RegisterBookQueryTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent book query tools failed")
		}
		gw := core.NewGateway(reg, core.NewConfirmStore(), agentAuditSink{store: a.store}, func() core.Settings {
			cfg := a.AIGovernanceSettings()
			mcpCfg := a.MCPConfig()
			return core.Settings{
				Disabled:         !cfg.Enabled,
				ReadOnly:         cfg.ReadOnly,
				GlobalWriteLimit: true,
				MCPEnabled:       mcpCfg.Enabled,
				MCPWriteExposed:  mcpCfg.Enabled && mcpCfg.WriteEnabled,
				StepLimit:        cfg.StepLimit,
				WritePerMinute:   cfg.WritePerMinute,
			}
		})
		if err := tools.RegisterPresentTools(reg, gw.MovieRefs()); err != nil && a.logger != nil {
			a.logger.Warn("register agent present tools failed")
		}
		if err := tools.RegisterBookPresentTools(reg, gw.BookRefs()); err != nil && a.logger != nil {
			a.logger.Warn("register agent book present tools failed")
		}
		if err := tools.RegisterProviderTools(reg, a, a, a, gw.MovieRefs(), gw.ActorRefs(), gw.SourceURLs()); err != nil && a.logger != nil {
			a.logger.Warn("register agent provider tools failed")
		}
		if err := tools.RegisterWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent write tools failed")
		}
		if err := tools.RegisterBookWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register agent book write tools failed")
		}
		if err := tools.RegisterBookMetadataTool(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register book metadata tool failed")
		}
		if err := tools.RegisterMCPWriteTools(reg, a); err != nil && a.logger != nil {
			a.logger.Warn("register mcp snapshot write tools failed")
		}
		a.agentRT.gateway = gw
	})
	return a.agentRT.gateway
}

// StreamAIChat runs a server-managed OpenCode turn and persists only published chat events.
func (a *App) StreamAIChat(ctx context.Context, req contracts.AIChatRequest, emit func(contracts.AIChatSSEEvent)) (retErr error) {
	ctx, observation, finish := a.beginAIRun(ctx, "chat", "")
	var firstPublishedMs *int64
	// 聊天首字延迟按用户实际收到的已校验正文计算，而非上游草稿。
	defer func() { observation.row.FirstTextMs = firstPublishedMs; finish(retErr) }()
	cfg, err := normalizeAIProviderConfig(a.currentAIProviderConfig())
	if err != nil {
		return fmt.Errorf("%w: %v", llm.ErrInvalidConfig, err)
	}
	if strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.Model) == "" {
		return ErrAIProviderNotConfigured
	}
	observation.row.Model = cfg.Model
	if err := a.aiPermission(false); err != nil {
		return err
	}
	client, err := newAIHTTPClient(a.currentProxyConfig(), 0)
	if err != nil {
		return err
	}
	streamer := llm.NewClient(llm.ClientConfig{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
	}, client)
	streamer.Observe = observation.observe

	session, err := a.resolveAIChatSession(ctx, req)
	if err != nil {
		return err
	}
	observation.row.SessionID = session.ID
	release, err := a.acquireAIChat(ctx, session.ID)
	if err != nil {
		return err
	}
	defer release()
	lastUser := lastAIChatUser(req.Messages)
	if lastUser == nil {
		return fmt.Errorf("messages must include at least one user message")
	}
	if a.store != nil {
		if strings.TrimSpace(session.Title) == "" {
			_ = a.store.UpdateAIChatSessionTitle(ctx, session.ID, sessionTitleFrom(lastUser.Content))
		}
		if _, err := a.store.AppendAIChatMessage(ctx, session.ID, "user", lastUser.Content, "", ""); err != nil {
			return err
		}
	}

	messageID := newAgentID("msg_")
	var assistant strings.Builder
	var events []contracts.AIChatSSEEvent
	streamSeq := 0
	wrapped := func(ev contracts.AIChatSSEEvent) {
		// Preparation may compact before the execution loop starts. Keep one
		// message_start and one monotonic sequence across both lifecycle stages.
		if streamSeq == 0 {
			streamSeq++
			if emit != nil {
				emit(contracts.AIChatSSEEvent{Type: "message_start", SessionID: session.ID, MessageID: messageID, Seq: streamSeq})
			}
		}
		if ev.Type == "message_start" {
			return
		}
		streamSeq++
		ev.Seq = streamSeq
		if ev.Outcome != nil {
			observation.row.Status = ev.Outcome.Status
			if ev.Outcome.Status == "completed" {
				// Recovered tool errors remain in the audit, not on the completed run.
				observation.row.ErrorCode = ""
			} else if ev.Outcome.ReasonCode == "answer_rejected" {
				observation.row.ErrorCode = "answer_rejected"
			}
		}
		if ev.SessionID == "" {
			ev.SessionID = session.ID
		}
		if ev.MessageID == "" {
			ev.MessageID = messageID
		}
		switch ev.Type {
		case "text_delta":
			if firstPublishedMs == nil && ev.Delta != "" {
				elapsed := time.Since(observation.started).Milliseconds()
				firstPublishedMs = &elapsed
			}
			assistant.WriteString(ev.Delta)
			// Only published text reaches storage; upstream drafts never enter this emitter.
		case "tool_call_result", "movie_cards", "book_cards", "message_done", "confirm_required", "context_status":
			stored := ev
			if stored.ConfirmToken != "" {
				stored.ReceiptID = storage.NewAIApplyReceiptKey(stored.ConfirmToken, session.ID, stored.Name, "").TokenHash
			}
			// History is evidence, never a source of write authority.
			stored.ConfirmToken = ""
			stored.Arguments = nil
			events = append(events, stored)
		}
		if emit != nil {
			emit(ev)
		}
	}
	history := requestHistoryWithoutSystem(req.Messages)
	if a.store != nil {
		prepared, err := a.prepareAIHistory(ctx, session.ID, streamer, wrapped, cfg.ContextWindow)
		if err != nil {
			return errors.Join(err, a.persistAIChatTurn(ctx, session.ID, "", events))
		}
		if len(prepared) > 0 {
			history = prepared
		}
	}
	conversationOnly := version.Channel == "dev" && os.Getenv("CURATED_CHAT_CONVERSATION_ONLY") == "1"
	var page *contracts.AIChatContext
	if !conversationOnly {
		page = a.projectAIChatContext(ctx, req.Context)
	}
	// 历史摘要、显示回执、模型、隐私或媒体权限变化都使旧引擎状态失效。
	policy := a.AIGovernanceSettings()
	comics, photos := a.ComicLibraryEnabled(), a.PhotoLibraryEnabled()
	stamp := func(messages []llm.ChatMessage) [32]byte {
		// 只保存摘要，凭据不写入子进程目录或日志。
		data, _ := json.Marshal([]any{session.ID, cfg, req.Locale, policy, comics, photos, conversationOnly, messages})
		return sha256.Sum256(data)
	}
	prior := history
	if len(prior) > 0 {
		prior = prior[:len(prior)-1]
	}
	engine := a.agentRT.engines.Take(session.ID, stamp(prior))
	runErr := run.OpenCodeChat(ctx, engine, a.ensureAgentGateway(), streamer, session.ID, history, page, a.aiProjection(cfg.BaseURL), req.Locale, cfg.ContextWindow, conversationOnly, wrapped)
	if err := a.persistAIChatTurn(ctx, session.ID, assistant.String(), events); err != nil {
		engine.Discard()
		return errors.Join(runErr, err)
	}
	if runErr == nil && engine.ResumeOK && a.store != nil {
		projection := projectTurnHistory(contracts.AIChatStoredMessageDTO{Role: "assistant", Content: assistant.String(), Events: events})
		a.agentRT.engines.Keep(session.ID, engine, stamp(append(history, llm.ChatMessage{Role: "assistant", Content: projection})))
	} else {
		engine.Discard()
	}
	return runErr
}

// Finish persistence even after browser cancellation, but never wait indefinitely.
func (a *App) persistAIChatTurn(ctx context.Context, sessionID, text string, events []contracts.AIChatSSEEvent) error {
	if a.store == nil {
		return nil
	}
	if len(events) == 0 || events[len(events)-1].Type != "message_done" {
		status := "failed"
		if ctx.Err() != nil {
			status = "cancelled"
		}
		events = append(events, contracts.AIChatSSEEvent{Type: "message_done", Outcome: &contracts.AIChatOutcomeDTO{Status: status}})
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := a.store.AppendAIChatMessage(finishCtx, sessionID, "assistant", text, "", "", events...)
	if err != nil {
		return fmt.Errorf("save AI turn: %w", err)
	}
	return nil
}

// projectAIChatContext resolves the v1 explicit selections against the local
// library before the loop can seed its per-turn reference stores. Browser
// values are suggestions only: unknown movie ids and actor names are removed
// rather than becoming trusted present/provider anchors.
func (a *App) projectAIChatContext(ctx context.Context, input *contracts.AIChatContext) *contracts.AIChatContext {
	if input == nil {
		return nil
	}
	page := *input
	page.Mentions = append([]contracts.AIChatMention(nil), input.Mentions...)
	page.SelectedMovieIDs = nil
	page.SelectedActors = nil
	page.SelectedComicIDs = nil
	page.SelectedPhotoIDs = nil
	if input.ActiveFilters != nil {
		filters := *input.ActiveFilters
		page.ActiveFilters = &filters
	}
	if input.ContextVersion != 1 || a == nil || a.store == nil {
		return &page
	}
	for _, id := range input.SelectedMovieIDs {
		exists, err := a.store.MovieExists(ctx, id)
		if err == nil && exists {
			page.SelectedMovieIDs = append(page.SelectedMovieIDs, id)
		}
	}
	for _, name := range input.SelectedActors {
		profile, err := a.store.GetActorProfile(ctx, name)
		if err != nil || strings.TrimSpace(profile.Name) == "" {
			continue
		}
		page.SelectedActors = append(page.SelectedActors, profile.Name)
	}
	if a.ComicLibraryEnabled() {
		for _, id := range input.SelectedComicIDs {
			if _, err := a.store.GetComicBookDetail(ctx, id); err == nil {
				page.SelectedComicIDs = append(page.SelectedComicIDs, id)
			}
		}
	}
	if a.PhotoLibraryEnabled() {
		for _, id := range input.SelectedPhotoIDs {
			if _, err := a.store.GetPhotoBookDetail(ctx, id); err == nil {
				page.SelectedPhotoIDs = append(page.SelectedPhotoIDs, id)
			}
		}
	}
	return &page
}

func (a *App) ListAIChatSessions(ctx context.Context) (contracts.AIChatSessionListDTO, error) {
	if a.store == nil {
		return contracts.AIChatSessionListDTO{Items: []contracts.AIChatSessionDTO{}}, nil
	}
	items, err := a.store.ListAIChatSessions(ctx, 20)
	if err != nil {
		return contracts.AIChatSessionListDTO{}, err
	}
	if items == nil {
		items = []contracts.AIChatSessionDTO{}
	}
	return contracts.AIChatSessionListDTO{Items: items}, nil
}

func (a *App) CreateAIChatSession(ctx context.Context, title string) (contracts.AIChatSessionDTO, error) {
	if a.store == nil {
		return contracts.AIChatSessionDTO{}, fmt.Errorf("store unavailable")
	}
	return a.store.CreateAIChatSession(ctx, title)
}

func (a *App) GetAIChatSession(ctx context.Context, id string, cursor ...string) (contracts.AIChatSessionDetailDTO, error) {
	if a.store == nil {
		return contracts.AIChatSessionDetailDTO{}, sql.ErrNoRows
	}
	session, err := a.store.GetAIChatSession(ctx, id)
	if err != nil {
		return contracts.AIChatSessionDetailDTO{}, err
	}
	before := ""
	if len(cursor) > 0 {
		before = cursor[0]
	}
	messages, nextCursor, err := a.store.ListAIChatMessagePage(ctx, id, before)
	if err != nil {
		return contracts.AIChatSessionDetailDTO{}, err
	}
	if messages == nil {
		messages = []contracts.AIChatStoredMessageDTO{}
	}
	if err := a.store.RestoreAIReceiptStates(ctx, id, messages); err != nil {
		return contracts.AIChatSessionDetailDTO{}, err
	}
	projectAIConfirmationOutcomes(messages)
	return contracts.AIChatSessionDetailDTO{AIChatSessionDTO: session, Messages: messages, NextCursor: nextCursor}, nil
}

func (a *App) DeleteAIChatSession(ctx context.Context, id string) error {
	if a.store == nil {
		return sql.ErrNoRows
	}
	release, err := a.acquireAIChat(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	a.agentRT.engines.Forget(id)
	return a.store.DeleteAIChatSession(ctx, id)
}

func (a *App) resolveAIChatSession(ctx context.Context, req contracts.AIChatRequest) (contracts.AIChatSessionDTO, error) {
	if a.store == nil {
		return contracts.AIChatSessionDTO{ID: newAgentID("ses_")}, nil
	}
	id := strings.TrimSpace(req.SessionID)
	if id == "" {
		return a.store.CreateAIChatSession(ctx, sessionTitleFrom(lastAIChatUserContent(req.Messages)))
	}
	session, err := a.store.GetAIChatSession(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return contracts.AIChatSessionDTO{}, err
		}
		return contracts.AIChatSessionDTO{}, err
	}
	return session, nil
}

func lastAIChatUser(messages []contracts.AIChatMessage) *contracts.AIChatMessage {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && strings.TrimSpace(messages[i].Content) != "" {
			msg := messages[i]
			return &msg
		}
	}
	return nil
}

func lastAIChatUserContent(messages []contracts.AIChatMessage) string {
	if msg := lastAIChatUser(messages); msg != nil {
		return msg.Content
	}
	return ""
}

func requestHistoryWithoutSystem(messages []contracts.AIChatMessage) []llm.ChatMessage {
	out := make([]llm.ChatMessage, 0, len(messages))
	for _, m := range messages {
		if m.Role == "system" {
			continue
		}
		out = append(out, llm.ChatMessage{Role: m.Role, Content: m.Content})
	}
	return out
}

func sessionTitleFrom(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	if utf8.RuneCountInString(content) <= 40 {
		return content
	}
	return string([]rune(content)[:40])
}

func sanitizeModeForProvider(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Hostname() == "" {
		return core.SanitizeSanitized
	}
	host := u.Hostname()
	if host == "localhost" || host == "::1" {
		return core.SanitizeFull
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return core.SanitizeFull
	}
	return core.SanitizeSanitized
}

func newAgentID(prefix string) string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return prefix + "fallback"
	}
	return prefix + hex.EncodeToString(buf[:])
}
