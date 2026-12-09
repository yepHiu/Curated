package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/storage"
)

// Each field has an independent durable checkpoint; retries retain successful fields.
func (a *App) runOrganizationTranslations(ctx context.Context, id string) bool {
	if err := a.store.UpdateTagOrganization(ctx, id, "running", "translating_metadata", ""); err != nil {
		return false
	}
	lanes, release := a.organizationLanes(ctx)
	defer release()
	for ctx.Err() == nil {
		job, err := a.store.GetTagOrganization(ctx, id)
		if err != nil || job.Status != "running" {
			return false
		}
		inputs, err := a.store.PendingOrganizationTranslations(ctx, id, len(lanes))
		if err != nil {
			return false
		}
		if len(inputs) == 0 {
			return true
		}
		unchanged := a.organizationSettingsUnchanged()
		results := make([]translationResult, len(inputs))
		lanes.run(len(inputs), func(ctx context.Context, i int) {
			results[i] = a.translateOrganizationField(ctx, inputs[i], job.Locale)
		})
		for i, input := range inputs {
			if ctx.Err() != nil {
				return false
			}
			r := results[i]
			if r.err != nil {
				_ = a.store.UpdateTagOrganization(ctx, id, "blocked", "translating_metadata", topicOrganizationErrorCode(r.err))
				return false
			}
			if !unchanged() {
				_ = a.store.UpdateTagOrganization(ctx, id, "blocked", "translating_metadata", "AI_SETTINGS_CHANGED")
				return false
			}
			if r.reason != "" {
				if a.store.CompleteOrganizationTranslation(ctx, id, input, "", "failed", r.reason) != nil {
					return false
				}
				continue
			}
			if !a.applyOrganizationTranslation(ctx, id, input, r.text) {
				return false
			}
		}
	}
	return false
}

type translationResult struct {
	text, reason string
	err          error
}

func (a *App) translateOrganizationField(ctx context.Context, input storage.OrganizationTranslationInput, locale string) translationResult {
	if !input.Available || strings.TrimSpace(input.Source) == "" || len(input.Source) > 24000 {
		reason := "TRANSLATION_SOURCE_EMPTY"
		if !input.Available {
			reason = "MOVIE_UNAVAILABLE"
		}
		if len(input.Source) > 24000 {
			reason = "SOURCE_TOO_LONG"
		}
		return translationResult{reason: reason}
	}
	prompt := prompts.TranslateTitlePrompt(locale)
	if input.Kind == "summary" {
		prompt = prompts.TranslateSummaryPrompt(locale)
	}
	raw, err := a.topicCompleteAttempt(ctx, prompts.Definition{Text: prompt, Version: "organization-translation-v1"}, map[string]string{"text": input.Source})
	if err != nil {
		return translationResult{err: err}
	}
	proposed := sanitizeActionText(raw)
	if proposed == "" {
		return translationResult{reason: "TRANSLATION_EMPTY"}
	}
	if input.Kind == "summary" {
		proposed = clipUTF8Bytes(proposed, core.MaxMovieSummaryBytes)
	}
	return translationResult{text: proposed}
}

func (a *App) applyOrganizationTranslation(ctx context.Context, id string, input storage.OrganizationTranslationInput, proposed string) bool {
	reg := core.NewRegistry()
	_ = reg.Register(core.ToolDefinition{Name: core.OrganizationTranslationApplyName, Permission: core.PermissionUserTagTask, Domain: core.DomainUserWrite,
		ParamsSchema: core.Schema{Type: "object", Required: []string{"movieId"}, Properties: map[string]core.Schema{"movieId": {Type: "string"}}},
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			err := a.store.CompleteOrganizationTranslation(ctx, id, input, proposed, "succeeded", "")
			return core.Result{OK: err == nil}, err
		}})
	gw := a.ensureAgentGateway().WithRegistry(reg)
	args, _ := json.Marshal(map[string]string{"movieId": input.MovieID})
	for {
		a.agentRT.applyMu.Lock()
		result := gw.Invoke(core.WithUserTagTaskGrant(ctx, id), core.Call{Name: core.OrganizationTranslationApplyName, SessionID: id, Channel: core.ChannelAction, Args: args})
		a.agentRT.applyMu.Unlock()
		if result.Error == nil {
			break
		}
		if result.Error.Code != "AI_RATE_LIMITED" {
			_ = a.store.UpdateTagOrganization(ctx, id, "blocked", "translating_metadata", result.Error.Code)
			return false
		}
		_ = a.store.UpdateTagOrganization(ctx, id, "running", "waiting_quota", "")
		a.publishTagOrganization(id)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	if a.store.UpdateTagOrganization(ctx, id, "running", "translating_metadata", "") != nil {
		return false
	}
	a.publishTagOrganization(id)
	return true
}
