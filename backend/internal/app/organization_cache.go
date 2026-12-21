package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"curated-backend/internal/agent/prompts"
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
