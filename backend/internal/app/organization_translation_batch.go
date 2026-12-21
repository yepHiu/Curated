package app

import (
	"context"
	"strconv"
	"strings"

	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/storage"
)

const translationBatchLimit = 10

type translationItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type translationBatch struct {
	Items []translationItem `json:"items"`
}

// Never mix field kinds. Reserve space for JSON and translated output as well
// as input. Large individual fields use the existing single-field protocol.
func translationGroupSize(inputs []storage.OrganizationTranslationInput, locale string, window int) int {
	kind := inputs[0].Kind
	limit := translationBatchLimit
	if kind == "summary" {
		limit = 4
	}
	budget, out := organizationBudget(window)
	budget -= organizationInputSize(prompts.OrganizationTranslationPrompt(kind, locale).Text, translationBatch{Items: []translationItem{}})
	for i, input := range inputs[:min(limit, len(inputs))] {
		budget -= organizationElementSize(translationItem{strconv.Itoa(i + 1), input.Source})
		out -= len(input.Source) + 64
		if input.Kind != kind || budget < 0 || out < 0 || !input.Available || strings.TrimSpace(input.Source) == "" || len(input.Source) > 24000 {
			return max(1, i)
		}
	}
	return min(limit, len(inputs))
}

func (a *App) translateOrganizationWindow(ctx context.Context, inputs []storage.OrganizationTranslationInput, locale string) []translationResult {
	results := make([]translationResult, len(inputs))
	offsets := []int{0}
	for n := 0; n < len(inputs) && len(offsets) <= organizationConcurrency; {
		n += translationGroupSize(inputs[n:], locale, a.currentAIProviderConfig().ContextWindow)
		offsets = append(offsets, n)
	}
	runOrganizationWindow(ctx, len(offsets)-1, func(ctx context.Context, i int) {
		lo, hi := offsets[i], offsets[i+1]
		a.translateOrganizationBatch(ctx, inputs[lo:hi], locale, results[lo:hi])
	})
	return results[:offsets[len(offsets)-1]]
}

func (a *App) translateOrganizationBatch(ctx context.Context, inputs []storage.OrganizationTranslationInput, locale string, results []translationResult) {
	if len(inputs) == 1 {
		results[0] = a.translateOrganizationField(ctx, inputs[0], locale)
		return
	}
	batch := translationBatch{}
	index := map[string]int{}
	for i, input := range inputs {
		id := strconv.Itoa(i + 1)
		index[id] = i
		batch.Items = append(batch.Items, translationItem{id, input.Source})
	}
	prompt := prompts.OrganizationTranslationPrompt(inputs[0].Kind, locale)
	raw, err := a.topicCompleteAttempt(ctx, prompt, batch)
	if err != nil && !splittableTopicClassification(err) {
		results[0].err = err
		return
	}
	var output translationBatch
	if err == nil && decodeTopicJSON(raw, &output) == nil {
		seen := map[string]bool{}
		for _, item := range output.Items {
			i, ok := index[item.ID]
			if !ok || seen[item.ID] {
				clear(results)
				break
			}
			seen[item.ID] = true
			results[i] = cleanTranslation(inputs[i].Kind, item.Text)
		}
	}
	// Preserve independent valid fields. Never trust an ambiguous mapping.
	for i, input := range inputs {
		if results[i].text != "" {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		results[i] = a.translateOrganizationField(ctx, input, locale)
		if results[i].err != nil {
			return
		}
	}
}
