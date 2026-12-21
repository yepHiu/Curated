package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// Only a digest is persisted. Credentials are never part of cache material.
func (a *App) organizationKey(locale, domain string, versions ...any) string {
	cfg := a.currentAIProviderConfig()
	raw, _ := json.Marshal([]any{domain, cfg.Kind, cfg.BaseURL, cfg.Model, cfg.ContextWindow, locale, versions})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (a *App) topicAnalysisKey(locale string, defs []storage.TopicDefinition) string {
	// A job appends new terms. The library reloads them by ID, so canonicalize
	// order for the digest without reordering the model input or its pages.
	ordered := append([]storage.TopicDefinition{}, defs...)
	slices.SortFunc(ordered, func(x, y storage.TopicDefinition) int { return strings.Compare(x.Name, y.Name) })
	return a.organizationKey(locale, "topics-v1", prompts.TopicVocabularyPrompt().Version, prompts.TopicReusePrompt().Version, prompts.TopicBatchReusePrompt().Version, prompts.TopicClassificationPrompt().Version, ordered)
}

// Preview is read-only. Job execution revalidates each field and the final vocabulary.
func (a *App) PreviewTagOrganization(ctx context.Context, req contracts.TagOrganizationRequest) (contracts.OrganizationPreviewDTO, error) {
	var out contracts.OrganizationPreviewDTO
	if err := a.aiPermission(true); err != nil {
		return out, err
	}
	if req.Locale == "" || req.Locale == "zh" {
		req.Locale = "zh-CN"
	}
	if req.Scope != "selected" || len(req.MovieIDs) < 1 || len(req.MovieIDs) > 600 || !slices.Contains([]string{"zh-CN", "ja", "en"}, req.Locale) {
		return out, &core.ToolError{Code: "BAD_REQUEST", Message: "invalid organization preview"}
	}
	defs, err := a.store.TopicVocabulary(ctx)
	if err != nil {
		return out, err
	}
	hits, err := a.store.TopicCacheHits(ctx, "", a.topicAnalysisKey(req.Locale, defs), req.MovieIDs)
	if err != nil {
		return out, err
	}
	out.Tags = len(hits)
	inputs, err := a.store.PreviewTranslationInputs(ctx, req.MovieIDs)
	if err != nil {
		return out, err
	}
	for _, input := range inputs {
		if !input.Available || input.Source == "" || input.Owner == "manual" {
			continue
		}
		input.CacheKey = a.translationKey(req.Locale, input.Kind, input.Source)
		text, err := a.store.CachedTranslation(ctx, input)
		if err != nil {
			return out, err
		}
		if text != "" {
			if input.Kind == "title" {
				out.Title++
			} else {
				out.Summary++
			}
		}
	}
	return out, nil
}
