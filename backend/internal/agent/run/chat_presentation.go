package run

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

const maxRecentMessages = 24

type Emitter func(contracts.AIChatSSEEvent)

func providerTitleRows(name string, result core.Result) []contracts.AIAgentProviderTitleDTO {
	if name != core.SearchProviderTitlesName || !result.OK || result.Data == nil {
		return nil
	}
	raw, err := json.Marshal(result.Data)
	if err != nil {
		return nil
	}
	var envelope struct {
		Source struct {
			Items []contracts.AIAgentProviderTitleDTO `json:"items"`
		} `json:"source"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil
	}
	return envelope.Source.Items
}

func entityResolutionFromResult(name string, result core.Result) *contracts.AIEntityResolutionDTO {
	if name != "resolve_entities" || !result.OK || result.Data == nil {
		return nil
	}
	raw, err := json.Marshal(result.Data)
	if err != nil {
		return nil
	}
	var envelope struct {
		Source contracts.AIEntityResolutionDTO `json:"source"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Source.Status == "" {
		return nil
	}
	return &envelope.Source
}

func evidenceForTool(name string, result core.Result) *contracts.AIEvidenceDTO {
	evidence := &contracts.AIEvidenceDTO{
		Source:      evidenceSource(name),
		RetrievedAt: time.Now().UTC().Format(time.RFC3339),
		Truncated:   result.Truncated,
		NextCursor:  result.NextCursor,
	}
	if result.Error != nil {
		evidence.Failed = true
		evidence.ErrorCode = result.Error.Code
	}
	if result.Data != nil {
		evidence.Filters = evidenceFilters(result.Data)
	}
	return evidence
}

// providerFailureReason 把模型调用失败收成稳定原因码，不把供应商原文放进聊天结果。
func providerFailureReason(err error) (string, string) {
	switch llm.ErrorCategory(err) {
	case "timeout":
		return "The model request timed out.", "provider_timeout"
	case "configuration":
		return "The AI provider is not configured.", "provider_unconfigured"
	case "authentication":
		return "The AI provider rejected the saved credentials.", "provider_authentication"
	case "rate_limit":
		return "The AI provider rate limit was reached.", "provider_rate_limited"
	case "stream_interrupted":
		return "The model stream ended before a complete answer.", "provider_stream_interrupted"
	case "network":
		return "The AI provider could not be reached.", "provider_network"
	case "invalid_response":
		return "The model stream could not be read.", "provider_stream_invalid"
	default:
		return "The model response could not be completed.", "provider_failed"
	}
}

func evidenceSource(name string) string {
	switch name {
	case core.SearchProviderTitlesName:
		return "provider"
	case core.GetSourcePageName:
		return "source_page"
	default:
		return "local"
	}
}

func evidenceFilters(data any) map[string]string {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	var envelope struct {
		Source map[string]any `json:"source"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Source == nil {
		return nil
	}
	query, ok := envelope.Source["query"].(map[string]any)
	if !ok || len(query) == 0 {
		return nil
	}
	out := make(map[string]string, len(query))
	for key, value := range query {
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				out[key] = strings.TrimSpace(v)
			}
		case float64:
			out[key] = fmt.Sprintf("%v", v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func buildMessages(history []llm.ChatMessage, page *contracts.AIChatContext, locale string) []llm.ChatMessage {
	return buildMessagesWithBudget(history, page, locale, ContextBudget{History: historyTextBudget, Messages: maxRecentMessages})
}

func buildMessagesWithBudget(history []llm.ChatMessage, page *contracts.AIChatContext, locale string, budget ContextBudget) []llm.ChatMessage {
	return append([]llm.ChatMessage{{Role: "system", Content: prompts.SystemPrompt(locale)}}, publishedHistoryWithBudget(history, page, budget)...)
}

// publishedHistoryWithBudget 仅提供已发布的历史和本轮页面，用于恢复旧聊天及界面事实。
func publishedHistoryWithBudget(history []llm.ChatMessage, page *contracts.AIChatContext, budget ContextBudget) []llm.ChatMessage {
	var memory *llm.ChatMessage
	if len(history) > 0 && strings.HasPrefix(history[0].Content, memoryLabel) && history[0].Role == "assistant" {
		m := history[0]
		memory = &m
		history = history[1:]
	}
	trimmed, omitted := boundedHistoryWithBudget(history, budget.History, budget.Messages)
	out := make([]llm.ChatMessage, 0, len(trimmed)+1)

	if memory != nil {
		out = append(out, *memory)
	}
	// Keep request-scoped context after the reusable history prefix, immediately
	// before the latest user message. System role preserves it during compaction.
	contextText := prompts.PageContextPrompt(page)
	if omitted {
		contextText += "\n" + prompts.HistoryOmittedPrompt()
	}
	latest := len(trimmed)
	for i := len(trimmed) - 1; i >= 0; i-- {
		if trimmed[i].Role == "user" {
			latest = i
			break
		}
	}
	out = append(out, trimmed[:latest]...)
	if strings.TrimSpace(contextText) != "" {
		out = append(out, llm.ChatMessage{Role: "system", Content: contextText})
	}
	out = append(out, trimmed[latest:]...)
	return out
}

func nonzeroJSON(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	return raw
}

func extractConfirmToken(raw string) (string, json.RawMessage) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", json.RawMessage(`{}`)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		return "", json.RawMessage(trimmed)
	}
	token := ""
	if v, ok := obj["confirmToken"].(string); ok {
		token = strings.TrimSpace(v)
		delete(obj, "confirmToken")
	}
	encoded, err := json.Marshal(obj)
	if err != nil {
		return token, json.RawMessage(trimmed)
	}
	return token, encoded
}

func wrapToolContent(payload []byte) string {
	return "<source>\n" + string(payload) + "\n</source>"
}

func toolSummary(name string, result core.Result) string {
	if result.Error != nil {
		return result.Error.Message
	}
	if !result.OK {
		return "failed"
	}
	raw, err := json.Marshal(result.Data)
	if err != nil {
		return name + " ok"
	}
	text := string(raw)
	if utf8.RuneCountInString(text) > 180 {
		runes := []rune(text)
		text = string(runes[:180]) + "…"
	}
	if result.Truncated {
		return name + " truncated: " + text
	}
	return name + ": " + text
}

func presentMovieCards(name string, result core.Result) []contracts.AIAgentMovieCardDTO {
	if name != core.PresentMoviesName || !result.OK {
		return nil
	}
	refs := core.ExtractMovieRefs(result)
	if len(refs) == 0 {
		return nil
	}
	out := make([]contracts.AIAgentMovieCardDTO, 0, len(refs))
	for _, ref := range refs {
		out = append(out, contracts.AIAgentMovieCardDTO{
			MovieID:  ref.ID,
			Title:    ref.Title,
			Code:     ref.Code,
			Actors:   ref.Actors,
			CoverURL: ref.CoverURL,
			ThumbURL: ref.ThumbURL,
			Reason:   ref.Reason,
		})
	}
	return out
}

func presentBookCards(name string, result core.Result) []contracts.AIAgentBookCardDTO {
	if (name != core.PresentComicsName && name != core.PresentPhotosName) || !result.OK {
		return nil
	}
	refs := core.ExtractBookRefs(result)
	if len(refs) == 0 {
		return nil
	}
	out := make([]contracts.AIAgentBookCardDTO, 0, len(refs))
	for _, ref := range refs {
		card := contracts.AIAgentBookCardDTO{
			Kind:     ref.Kind,
			Title:    ref.Title,
			CoverURL: ref.CoverURL,
			Tags:     ref.Tags,
		}
		if ref.Kind == "comic" {
			card.ComicID = ref.ID
		} else {
			card.PhotoID = ref.ID
		}
		out = append(out, card)
	}
	return out
}

func isBookLibraryTool(name string) bool {
	switch name {
	case "search_comics", "get_comic_detail", core.PresentComicsName, core.SaveComicCommentName,
		"search_photos", "get_photo_detail", core.PresentPhotosName, core.SavePhotoCommentName,
		core.UpdateComicTitleName, core.UpdatePhotoTitleName:
		return true
	default:
		return false
	}
}

func confirmChanges(changes []core.Change) []contracts.AIConfirmChangeDTO {
	if len(changes) == 0 {
		return nil
	}
	out := make([]contracts.AIConfirmChangeDTO, 0, len(changes))
	for _, change := range changes {
		out = append(out, contracts.AIConfirmChangeDTO{
			Path:   change.Path,
			Before: change.Before,
			After:  change.After,
		})
	}
	return out
}

func seedTurnEntities(gateway *core.Gateway, sessionID string, page *contracts.AIChatContext) {
	page = core.MoviePageContext(page)
	if gateway == nil || page == nil {
		return
	}
	if id := strings.TrimSpace(page.MovieID); id != "" {
		gateway.RememberMovieRefs(sessionID, []core.MovieRef{{ID: id}})
	}
	if name := strings.TrimSpace(page.ActorName); name != "" {
		gateway.RememberActorNames(sessionID, []string{name})
	}
	for _, rawID := range page.SelectedMovieIDs {
		if id := strings.TrimSpace(rawID); id != "" {
			gateway.RememberMovieRefs(sessionID, []core.MovieRef{{ID: id}})
		}
	}
	gateway.RememberActorNames(sessionID, page.SelectedActors)
	if id := strings.TrimSpace(page.ComicID); id != "" {
		gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "comic", ID: id}})
	}
	if id := strings.TrimSpace(page.PhotoID); id != "" {
		gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "photo", ID: id}})
	}
	for _, rawID := range page.SelectedComicIDs {
		if id := strings.TrimSpace(rawID); id != "" {
			gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "comic", ID: id}})
		}
	}
	for _, rawID := range page.SelectedPhotoIDs {
		if id := strings.TrimSpace(rawID); id != "" {
			gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "photo", ID: id}})
		}
	}
	for _, mention := range page.Mentions {
		kind := strings.ToLower(strings.TrimSpace(mention.Kind))
		switch kind {
		case "movie":
			if id := strings.TrimSpace(mention.ID); id != "" {
				gateway.RememberMovieRefs(sessionID, []core.MovieRef{{ID: id}})
			}
		case "actor":
			names := make([]string, 0, 2)
			if label := strings.TrimSpace(mention.Label); label != "" {
				names = append(names, label)
			}
			if id := strings.TrimSpace(mention.ID); id != "" {
				names = append(names, id)
			}
			gateway.RememberActorNames(sessionID, names)
		case "comic":
			if id := strings.TrimSpace(mention.ID); id != "" {
				gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "comic", ID: id, Title: strings.TrimSpace(mention.Label)}})
			}
		case "photo":
			if id := strings.TrimSpace(mention.ID); id != "" {
				gateway.RememberBookRefs(sessionID, []core.BookRef{{Kind: "photo", ID: id, Title: strings.TrimSpace(mention.Label)}})
			}
		}
	}
}
