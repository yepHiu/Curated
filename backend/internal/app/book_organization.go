package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (a *App) StartBookOrganization(ctx context.Context, req contracts.BookOrganizationRequest) (contracts.BookOrganizationJob, error) {
	if err := a.aiPermission(true); err != nil {
		return contracts.BookOrganizationJob{}, err
	}
	if _, err := normalizeAIProviderConfig(a.currentAIProviderConfig()); err != nil {
		return contracts.BookOrganizationJob{}, err
	}
	if strings.TrimSpace(a.currentAIProviderConfig().Model) == "" {
		return contracts.BookOrganizationJob{}, ErrAIProviderNotConfigured
	}
	if req.Locale == "" || req.Locale == "zh" {
		req.Locale = "zh-CN"
	}
	if (req.Kind != "comic" && req.Kind != "photo") || (req.Locale != "zh-CN" && req.Locale != "en" && req.Locale != "ja") {
		return contracts.BookOrganizationJob{}, &core.ToolError{Code: "BAD_REQUEST", Message: "invalid book selection or locale"}
	}
	scope := req.Scope
	if scope == "" {
		scope = "selected"
	}
	switch scope {
	case "selected":
		if len(req.BookIDs) < 1 || len(req.BookIDs) > 600 {
			return contracts.BookOrganizationJob{}, &core.ToolError{Code: "BAD_REQUEST", Message: "invalid book selection or locale"}
		}
		// Check the enabled library and scope before creating a durable task.
		for _, id := range req.BookIDs {
			if _, err := a.GetBookMetadataState(ctx, req.Kind, id); err != nil {
				return contracts.BookOrganizationJob{}, err
			}
		}
	case "unorganized", "issues", "all":
		if len(req.BookIDs) != 0 {
			return contracts.BookOrganizationJob{}, &core.ToolError{Code: "BAD_REQUEST", Message: "bookIds must be empty for scoped organization"}
		}
		if req.Kind == "comic" && !a.ComicLibraryEnabled() {
			return contracts.BookOrganizationJob{}, tools.ErrComicLibraryDisabled
		}
		if req.Kind == "photo" && !a.PhotoLibraryEnabled() {
			return contracts.BookOrganizationJob{}, tools.ErrPhotoLibraryDisabled
		}
	default:
		return contracts.BookOrganizationJob{}, &core.ToolError{Code: "BAD_REQUEST", Message: "invalid organization scope"}
	}
	req.Scope = scope
	id, err := a.store.CreateBookOrganization(ctx, newAgentID("book-org-"), req)
	if err != nil {
		if errors.Is(err, storage.ErrBookOrganizationNoBooks) {
			return contracts.BookOrganizationJob{}, &core.ToolError{Code: "BOOK_ORGANIZATION_NO_BOOKS", Message: "no books to organize in this scope"}
		}
		if errors.Is(err, storage.ErrBookOrganizationActive) {
			return contracts.BookOrganizationJob{}, &core.ToolError{Code: "AI_ORGANIZATION_ACTIVE", Message: "an active book organization task already exists"}
		}
		return contracts.BookOrganizationJob{}, err
	}
	a.wakeTagOrganization()
	return a.store.GetBookOrganization(ctx, id)
}

func (a *App) ControlBookOrganization(ctx context.Context, id, operation string) error {
	if operation == "retry" {
		if err := a.aiPermission(true); err != nil {
			return err
		}
	}
	if err := a.store.ControlBookOrganization(ctx, id, operation); err != nil {
		return err
	}
	if operation == "cancel" {
		a.tagRT.mu.Lock()
		if a.tagRT.runningID == id && a.tagRT.cancelJob != nil {
			a.tagRT.cancelJob()
		}
		a.tagRT.mu.Unlock()
	} else {
		a.wakeTagOrganization()
	}
	return nil
}

type bookRecognitionKey struct{}

// runBookOrganization 通过现有 Action 执行单本识别，共用任务级的只读统计。
func (a *App) runBookOrganization(ctx context.Context, id string) {
	// 每个条目仍独立检查权限、记录用量并生成确认票据。
	a.processBookOrganization(ctx, id, func(ctx context.Context, req contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error) {
		return a.RunAIAction(ctx, prompts.ActionRecognizeBookMetadata, req)
	})
}

// processBookOrganization 按页并发识别待处理作品，重启或重试时重新生成统计。
func (a *App) processBookOrganization(ctx context.Context, id string, recognize func(context.Context, contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error)) {
	job, err := a.store.GetBookOrganization(ctx, id)
	if err != nil {
		return
	}
	if err = a.store.SetBookOrganizationRunning(ctx, id); err != nil {
		return
	}
	// 统计不可用时沿用单本原文，避免一次查询失败触发每本重复扫描。
	index, _ := a.store.NewBookRecognitionIndex(ctx, job.Kind)
	ctx = context.WithValue(ctx, bookRecognitionKey{}, index)
	for offset := 0; offset < job.Total; offset += 25 {
		items, err := a.store.BookOrganizationItems(ctx, id, 25, offset)
		if err != nil {
			return
		}
		// 已经识别过的条目不再调用模型。
		pending := slices.DeleteFunc(items, func(item contracts.BookOrganizationItem) bool { return item.Status != "pending" })
		for window := range slices.Chunk(pending, organizationConcurrency) {
			if ctx.Err() != nil {
				return
			}
			previews := make([]contracts.AIActionPreviewDTO, len(window))
			errs := make([]error, len(window))
			// 每个并发请求只写自己的结果槽位。
			runOrganizationWindow(ctx, len(window), func(ctx context.Context, i int) {
				item := window[i]
				req := contracts.AIActionRequest{TargetLocale: job.Locale}
				if job.Kind == "comic" {
					req.ComicID = item.BookID
				} else {
					req.PhotoID = item.BookID
				}
				previews[i], errs[i] = recognize(ctx, req)
			})
			for i, item := range window {
				preview, err := previews[i], errs[i]
				if ctx.Err() != nil {
					return
				}
				var args tools.BookMetadataArgs
				status, reason := "ready", ""
				if err == nil {
					err = json.Unmarshal(preview.Arguments, &args)
				}
				if err != nil {
					status, reason = "failed", "BOOK_RECOGNITION_FAILED"
					var toolErr *core.ToolError
					if errors.As(err, &toolErr) {
						switch toolErr.Code {
						case "AI_ORGANIZATION_ENGINE_UNAVAILABLE", "AI_CONTEXT_TOO_LARGE", "BOOK_METADATA_INVALID_RESULT", "BOOK_METADATA_PROVIDER_FAILED", "BOOK_METADATA_TRUNCATED":
							reason = toolErr.Code
						}
					}
				} else if preview.Noop {
					status = "unchanged"
				}
				rev, err := a.store.SaveBookOrganizationProposal(ctx, id, item.BookID, status, args.Snapshot, args.Metadata, reason)
				if err != nil {
					return
				}
				if status == "ready" {
					a.applyBookOrganizationItem(ctx, id, job.Kind, item.BookID, rev, preview.Arguments, args, preview.SessionID, preview.ConfirmToken)
				}
			}
		}
	}
}

// applyBookOrganizationItem commits a recognized result immediately using the
// persisted revision and snapshot so books do not wait for manual review.
func (a *App) applyBookOrganizationItem(ctx context.Context, id, kind, bookID string, revision int, rawArgs json.RawMessage, args tools.BookMetadataArgs, session, confirmToken string) {
	if len(rawArgs) == 0 {
		rawArgs, _ = json.Marshal(args)
	}
	if session == "" || confirmToken == "" {
		session = newAgentID("auto_apply_")
		result := a.ensureToolGateway().Invoke(ctx, core.Call{Name: tools.UpdateBookMetadataName, Args: rawArgs, SessionID: session, Channel: core.ChannelAction, Sanitize: core.SanitizeFull})
		if result.Error != nil {
			a.recordBookApplyError(ctx, id, bookID, revision, result.Error)
			return
		}
		if result.ConfirmToken == "" {
			_ = a.store.FinishBookReview(ctx, id, bookID, revision, "unchanged", "")
			return
		}
		confirmToken = result.ConfirmToken
	}
	_, err := a.ApplyAITool(storage.WithBookOrganizationReview(ctx, id, bookID, revision), contracts.AIToolApplyRequest{
		Name:         tools.UpdateBookMetadataName,
		Arguments:    rawArgs,
		SessionID:    session,
		ConfirmToken: confirmToken,
	})
	if err != nil {
		a.recordBookApplyError(ctx, id, bookID, revision, err)
	}
}

func (a *App) recordBookApplyError(ctx context.Context, id, bookID string, revision int, err error) {
	var toolErr *core.ToolError
	if errors.Is(err, storage.ErrAIWriteConflict) || (errors.As(err, &toolErr) && toolErr.Code == "AI_WRITE_CONFLICT") {
		latest, e := a.store.BookOrganizationItem(ctx, id, bookID)
		if e == nil && latest.Status == "applied" && latest.Revision == revision {
			return
		}
		_ = a.store.FinishBookReview(ctx, id, bookID, revision, "conflict", "AI_WRITE_CONFLICT")
		return
	}
	reason := "BOOK_APPLY_FAILED"
	if errors.As(err, &toolErr) && toolErr.Code != "" {
		reason = toolErr.Code
	}
	_ = a.store.FinishBookReview(ctx, id, bookID, revision, "failed", reason)
}

// Confirmation uses the persisted revision and source snapshot, never a model call or an expired ticket.
func (a *App) ReviewBookOrganization(ctx context.Context, id string, req contracts.BookOrganizationReview) error {
	if err := a.aiPermission(true); err != nil {
		return err
	}
	if req.Decision != "apply" && req.Decision != "discard" {
		return &core.ToolError{Code: "BAD_REQUEST", Message: "invalid review decision"}
	}
	job, err := a.store.GetBookOrganization(ctx, id)
	if err != nil {
		return err
	}
	item, err := a.store.BookOrganizationItem(ctx, id, req.BookID)
	if err != nil {
		return err
	}
	if item.Revision != req.Revision {
		return storage.ErrAIWriteConflict
	}
	if (item.Status == "applied" && req.Decision == "apply") || (item.Status == "discarded" && req.Decision == "discard") {
		return nil
	}
	if item.Status != "ready" {
		return storage.ErrAIWriteConflict
	}
	if req.Decision == "discard" {
		return a.store.FinishBookReview(ctx, id, item.BookID, item.Revision, "discarded", "")
	}
	snapshot, _ := json.Marshal(item.Before)
	args, _ := json.Marshal(tools.BookMetadataArgs{Kind: job.Kind, ID: item.BookID, Metadata: item.Metadata, Snapshot: string(snapshot)})
	session := newAgentID("review_")
	result := a.ensureToolGateway().Invoke(ctx, core.Call{Name: tools.UpdateBookMetadataName, Args: args, SessionID: session, Channel: core.ChannelAction, Sanitize: core.SanitizeFull})
	err = result.Error
	if result.Error == nil {
		if result.ConfirmToken == "" {
			return a.store.FinishBookReview(ctx, id, item.BookID, item.Revision, "unchanged", "")
		}
		_, err = a.ApplyAITool(storage.WithBookOrganizationReview(ctx, id, item.BookID, item.Revision), contracts.AIToolApplyRequest{Name: tools.UpdateBookMetadataName, Arguments: args, SessionID: session, ConfirmToken: result.ConfirmToken})
	}
	if err != nil {
		var toolErr *core.ToolError
		if errors.Is(err, storage.ErrAIWriteConflict) || (errors.As(err, &toolErr) && toolErr.Code == "AI_WRITE_CONFLICT") {
			// A concurrent successful review is a replay, not a source conflict.
			latest, e := a.store.BookOrganizationItem(ctx, id, item.BookID)
			if e == nil && latest.Status == "applied" && latest.Revision == item.Revision {
				return nil
			}
			_ = a.store.FinishBookReview(ctx, id, item.BookID, item.Revision, "conflict", "AI_WRITE_CONFLICT")
		}
	}
	return err
}
