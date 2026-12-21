package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/storage"
)

func (a *App) GetBookMetadataState(ctx context.Context, kind, id string) (contracts.BookMetadataState, error) {
	switch kind {
	case "comic":
		d, err := a.GetComicBookDetail(ctx, id)
		return contracts.BookMetadataState{Title: d.Title, OriginalTitle: d.OriginalTitle, SourceFileName: d.SourceFileName, Metadata: d.Metadata}, err
	case "photo":
		d, err := a.GetPhotoBookDetail(ctx, id)
		return contracts.BookMetadataState{Title: d.Title, OriginalTitle: d.OriginalTitle, SourceFileName: d.SourceFileName, Metadata: d.Metadata}, err
	}
	return contracts.BookMetadataState{}, fmt.Errorf("invalid book kind")
}

func (a *App) ApplyBookMetadata(ctx context.Context, kind, id string, metadata contracts.BookMetadata, expected string) (contracts.BookMetadataState, error) {
	if _, err := a.GetBookMetadataState(ctx, kind, id); err != nil {
		return contracts.BookMetadataState{}, err
	}
	return a.store.ApplyBookMetadata(ctx, kind, id, metadata, expected)
}

// runBookMetadataAction 只发送本书原文及相关统计，仍对原始快照校验模型返回的每条署名。
func (a *App) runBookMetadataAction(ctx context.Context, completer commentCompleter, req contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error) {
	comicID, photoID := strings.TrimSpace(req.ComicID), strings.TrimSpace(req.PhotoID)
	if (comicID == "") == (photoID == "") || strings.TrimSpace(req.MovieID) != "" {
		return contracts.AIActionPreviewDTO{}, fmt.Errorf("exactly one comicId or photoId is required")
	}
	kind, id := "comic", comicID
	if photoID != "" {
		kind, id = "photo", photoID
	}
	state, err := a.GetBookMetadataState(ctx, kind, id)
	if err != nil {
		return contracts.AIActionPreviewDTO{}, err
	}
	data := map[string]any{"originalTitle": state.OriginalTitle, "sourceFileName": state.SourceFileName}
	source, _ := json.Marshal(data)
	if len(source) > 16000 {
		return contracts.AIActionPreviewDTO{}, fmt.Errorf("book source title too long")
	}
	locale := strings.TrimSpace(req.TargetLocale)
	if locale == "" {
		locale = strings.TrimSpace(req.Locale)
	}
	index, shared := ctx.Value(bookRecognitionKey{}).(*storage.BookRecognitionIndex)
	if !shared {
		// 独立 Action 没有后台任务上下文，统计失败时仍可只用原文识别。
		index, _ = a.store.NewBookRecognitionIndex(ctx, kind)
	}
	hints := index.HintsFor(state.OriginalTitle, state.SourceFileName)
	if hints.Prefix != "" || len(hints.Names) > 0 {
		data["libraryHints"] = hints
	}
	if parts := strings.FieldsFunc(state.OriginalTitle, func(r rune) bool {
		// 同时支持全角和半角的并列题名分隔符。
		return r == '｜' || r == '|'
	}); len(parts) == 2 {
		data["parallelTitleParts"] = []string{strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])}
	}
	messages := []llm.ChatMessage{{Role: "system", Content: prompts.BookMetadataPrompt(kind, locale)}, {Role: "user", Content: string(source)}}
	inputBytes, _ := organizationBudget(a.currentAIProviderConfig().ContextWindow)
	// 辅助信息不应挤掉本来能放进上下文的原始标题。
	if len(data) > 2 {
		enriched, _ := json.Marshal(data)
		messages[1].Content = string(enriched)
		if encoded, _ := json.Marshal(messages); len(encoded) > inputBytes || len(enriched) > 16000 {
			messages[1].Content = string(source)
		}
	}
	var metadata contracts.BookMetadata
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return contracts.AIActionPreviewDTO{}, err
		}
		// Reasoning-capable models may spend the output budget before emitting JSON.
		// Match other translation actions: leave the token ceiling to the provider.
		if encoded, _ := json.Marshal(messages); len(encoded) > inputBytes {
			return contracts.AIActionPreviewDTO{}, &core.ToolError{Code: "AI_CONTEXT_TOO_LARGE", Message: "Book input exceeds model context budget"}
		}
		raw, err := completer.Complete(ctx, messages, 0)
		if err != nil {
			if ctx.Err() != nil {
				return contracts.AIActionPreviewDTO{}, ctx.Err()
			}
			code := "BOOK_METADATA_PROVIDER_FAILED"
			var toolErr *core.ToolError
			if errors.As(err, &toolErr) {
				return contracts.AIActionPreviewDTO{}, toolErr
			}
			if errors.Is(err, llm.ErrOutputTruncated) {
				code = "BOOK_METADATA_TRUNCATED"
			}
			return contracts.AIActionPreviewDTO{}, &core.ToolError{Code: code, Message: "book metadata model request failed"}
		}
		metadata, err = decodeBookMetadata(raw, kind, state)
		if err == nil {
			break
		}
		if attempt == 1 || len(raw) > 32000 {
			return contracts.AIActionPreviewDTO{}, &core.ToolError{Code: "BOOK_METADATA_INVALID_RESULT", Message: "book metadata result failed validation"}
		}
		// One bounded correction shares the original deadline and usage observation.
		messages = append(messages, llm.ChatMessage{Role: "assistant", Content: raw}, llm.ChatMessage{Role: "user", Content: prompts.BookMetadataCorrectionPrompt(err.Error())})
	}
	snapshot, _ := json.Marshal(state)
	args, _ := json.Marshal(tools.BookMetadataArgs{Kind: kind, ID: id, Metadata: metadata, Snapshot: string(snapshot)})
	sessionID := newAgentID("act_")
	result := a.ensureToolGateway().Invoke(ctx, core.Call{Name: tools.UpdateBookMetadataName, Args: args, SessionID: sessionID, Channel: core.ChannelAction, Sanitize: core.SanitizeFull})
	if result.Error != nil {
		return contracts.AIActionPreviewDTO{}, result.Error
	}
	return contracts.AIActionPreviewDTO{Action: prompts.ActionRecognizeBookMetadata, Name: tools.UpdateBookMetadataName, SessionID: sessionID, OriginalText: state.Title, ProposedText: metadata.TranslatedTitle, Changes: confirmChangeDTOs(result.Changes), ConfirmToken: result.ConfirmToken, ExpiresAt: result.ExpiresAt, Arguments: args, Noop: result.ConfirmToken == ""}, nil
}

func decodeBookMetadata(raw, kind string, state contracts.BookMetadataState) (contracts.BookMetadata, error) {
	var metadata contracts.BookMetadata
	if len(raw) > 32000 {
		return metadata, fmt.Errorf("book metadata result too long")
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&metadata); err != nil {
		return metadata, fmt.Errorf("invalid book metadata JSON: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return metadata, fmt.Errorf("invalid trailing book metadata")
	}
	return metadata, contracts.ValidateBookMetadata(kind, metadata, state)
}
