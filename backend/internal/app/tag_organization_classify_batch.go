package app

import (
	"context"
	"encoding/json"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/llm"
	"curated-backend/internal/storage"
)

const topicBatchLimit = 10

type classificationRequest struct {
	Vocabulary []storage.TopicDefinition `json:"vocabulary"`
	Movies     []storage.TopicMovieInput `json:"movies"`
}

// Count bytes as in topicCompleteAttempt, including escaping inside a chat message.
func organizationMessages(prompt string, encoded []byte) []llm.ChatMessage {
	return []llm.ChatMessage{{Role: "system", Content: prompt}, {Role: "user", Content: "<source>" + string(encoded) + "</source>"}}
}

func organizationInputSize(prompt string, data any) int {
	encoded, _ := json.Marshal(data)
	serialized, _ := json.Marshal(organizationMessages(prompt, encoded))
	return len(serialized)
}

type classificationBudget struct {
	available int
	weights   []int
}

func newClassificationBudget(window int, defs []storage.TopicDefinition) classificationBudget {
	bytes, _ := organizationBudget(window)
	empty := classificationRequest{[]storage.TopicDefinition{}, []storage.TopicMovieInput{}}
	b := classificationBudget{available: bytes - organizationInputSize(prompts.TopicClassificationPrompt().Text, empty)}
	for _, d := range defs {
		b.weights = append(b.weights, organizationElementSize(d))
	}
	return b
}

func organizationElementSize(v any) int {
	raw, _ := json.Marshal(v)
	quoted, _ := json.Marshal(string(raw))
	return len(quoted) - 2 + 1 // omit enclosing quotes, reserve a comma
}

// Find the best calls per movie among bounded prefixes. A large vocabulary
// alone is no reason to reduce a movie batch to one. Never clip evidence.
func (b classificationBudget) take(inputs []storage.TopicMovieInput) (int, []int) {
	remaining := b.available
	best := 1
	var ends []int
	for i, v := range inputs {
		remaining -= organizationElementSize(v)
		if remaining <= 0 {
			break
		}
		room := remaining
		pages := []int{}
		for k, w := range b.weights {
			if w > remaining {
				return best, ends
			}
			if w > room {
				pages = append(pages, k)
				room = remaining
			}
			room -= w
		}
		pages = append(pages, len(b.weights))
		if ends == nil || len(pages)*best <= len(ends)*(i+1) {
			best = i + 1
			ends = pages
		}
	}
	return best, ends
}

func (a *App) classifyTopicPages(ctx context.Context, defs []storage.TopicDefinition, inputs []storage.TopicMovieInput, ends []int) ([]topicClassification, map[string][]string, error) {
	combined := make([]topicClassification, len(inputs))
	indices := make(map[string]int, len(inputs))
	for i, input := range inputs {
		combined[i] = topicClassification{MovieID: input.MovieID, Matches: []topicMatch{}}
		indices[input.MovieID] = i
	}
	if len(ends) == 0 {
		ends = []int{len(defs)}
	}
	offset := 0
	for len(ends) > 0 {
		end := ends[0]
		page := defs[offset:end]
		data := classificationRequest{page, inputs}
		raw, err := a.topicComplete(ctx, prompts.TopicClassificationPrompt(), data)
		if err != nil {
			if topicOrganizationErrorCode(err) == "AI_CONTEXT_TOO_LARGE" && len(page) > 1 {
				ends = append([]int{offset + len(page)/2}, ends...)
				continue
			}
			return nil, nil, err
		}
		var result struct {
			Movies []topicClassification `json:"movies"`
		}
		if err := decodeTopicJSON(raw, &result); err != nil {
			return nil, nil, &core.ToolError{Code: "AI_ORGANIZATION_INVALID_JSON", Message: "Invalid classification JSON"}
		}
		if _, err := validateTopicClassification(result.Movies, inputs, page); err != nil {
			return nil, nil, &core.ToolError{Code: "AI_ORGANIZATION_INVALID_EVIDENCE", Message: "Invalid classification evidence"}
		}
		for _, movie := range result.Movies {
			target := &combined[indices[movie.MovieID]]
			target.Reason = movie.Reason
			seen := map[string]bool{}
			for _, match := range target.Matches {
				seen[match.Topic] = true
			}
			for _, match := range movie.Matches {
				if !seen[match.Topic] && len(target.Matches) < 12 {
					target.Matches = append(target.Matches, match)
					seen[match.Topic] = true
				}
			}
		}
		offset = end
		ends = ends[1:]
	}
	matches, err := validateTopicClassification(combined, inputs, defs)
	return combined, matches, err
}
