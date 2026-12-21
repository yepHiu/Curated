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
	for ctx.Err() == nil {
		job, err := a.store.GetTagOrganization(ctx, id)
		if err != nil || job.Status != "running" {
			return false
		}
		inputs, err := a.store.PendingOrganizationTranslations(ctx, id, translationBatchLimit*organizationConcurrency)
		if err != nil {
			return false
		}
		if len(inputs) == 0 {
			return true
		}
		unchanged := a.organizationSettingsUnchanged()
		results, err := a.organizationTranslationResults(ctx, inputs, job.Locale, job.ForceRefresh)
		if err != nil {
			return false
		}
		for i, input := range inputs[:len(results)] {
			if ctx.Err() != nil {
				return false
			}
			r := results[i]
			if r.err != nil {
				_ = a.store.UpdateTagOrganization(ctx, id, "blocked", "translating_metadata", topicOrganizationErrorCode(r.err))
				return false
			}
			if !unchanged() || a.aiPermission(true) != nil {
				_ = a.store.UpdateTagOrganization(ctx, id, "blocked", "translating_metadata", "AI_SETTINGS_CHANGED")
				return false
			}
			if r.reason != "" {
				if a.store.CompleteOrganizationTranslation(ctx, id, input, "", "failed", r.reason) != nil {
					return false
				}
				continue
			}
			if input.Reused && input.Override == r.text && input.Owner == "ai_translation" {
				if a.store.CompleteOrganizationTranslation(ctx, id, input, r.text, "succeeded", "") != nil {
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
	raw, err := a.topicCompleteAttempt(ctx, prompts.Definition{Text: prompt, Version: organizationTranslationVersion}, map[string]string{"text": input.Source})
	if err != nil {
		return translationResult{err: err}
	}
	return cleanTranslation(input.Kind, raw)
}

func cleanTranslation(kind, raw string) translationResult {
	proposed := sanitizeActionText(raw)
	if proposed == "" {
		return translationResult{reason: "TRANSLATION_EMPTY"}
	}
	if kind == "summary" {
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
	gw := a.ensureToolGateway().WithRegistry(reg)
	args, _ := json.Marshal(map[string]string{"movieId": input.MovieID})
	for {
		a.aiRT.applyMu.Lock()
		result := gw.Invoke(core.WithUserTagTaskGrant(ctx, id), core.Call{Name: core.OrganizationTranslationApplyName, SessionID: id, Channel: core.ChannelAction, Args: args})
		a.aiRT.applyMu.Unlock()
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

const organizationTranslationVersion = "organization-translation-v1"

func (a *App) translationKey(locale, kind, source string) string {
	return a.organizationKey(locale, "translation", kind, organizationTranslationVersion, prompts.OrganizationTranslationPrompt(kind, locale).Version, source)
}

// Map hits and repeated sources back to their own guarded field checkpoints.
// If the window does not fit, unprocessed rows remain pending for the next pass.
func (a *App) organizationTranslationResults(ctx context.Context, inputs []storage.OrganizationTranslationInput, locale string, force bool) ([]translationResult, error) {
	results := make([]translationResult, len(inputs))
	var misses []storage.OrganizationTranslationInput
	positions := map[string]int{}
	cached, err := a.lookupTranslationCache(ctx, inputs, locale, force)
	if err != nil {
		return nil, err
	}
	for i := range inputs {
		in := &inputs[i]
		if !in.Available {
			results[i].reason = "MOVIE_UNAVAILABLE"
			continue
		}
		if !force && in.Owner == "manual" {
			results[i].reason = "TRANSLATION_SOURCE_CHANGED"
			continue
		}
		if cached[i] != "" {
			in.Reused = true
			results[i].text = cached[i]
			continue
		}
		if in.Source == "" {
			results[i].reason = "TRANSLATION_SOURCE_EMPTY"
			continue
		}
		if _, seen := positions[in.CacheKey]; !seen {
			positions[in.CacheKey] = len(misses)
			misses = append(misses, *in)
		}
	}
	generated := a.translateOrganizationWindow(ctx, misses, locale)
	for i, in := range inputs {
		if in.Reused || results[i].reason != "" {
			continue
		}
		idx := positions[in.CacheKey]
		if idx >= len(generated) {
			return results[:i], nil
		}
		results[i] = generated[idx]
		inputs[i].Reused = misses[idx].MovieID != in.MovieID && results[i].text != ""
	}
	return results, nil
}
