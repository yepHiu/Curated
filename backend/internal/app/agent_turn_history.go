package app

import (
	"context"
	"encoding/json"
	"strings"

	"curated-backend/internal/contracts"
)

// Project only what the user could refer back to. Card order follows the
// renderer (the last nonempty list of each type wins). IDs are lookup hints,
// never imported into the new turn's stores of verified references.
func projectTurnHistory(row contracts.AIChatStoredMessageDTO) string {
	if row.Role != "assistant" {
		return row.Content
	}
	type bookKey struct {
		ComicID string `json:"comicId,omitempty"`
		PhotoID string `json:"photoId,omitempty"`
	}
	var state struct {
		Movies []string  `json:"movieIds,omitempty"`
		Books  []bookKey `json:"books,omitempty"`
		Write  string    `json:"writeTool,omitempty"`
		Status string    `json:"status,omitempty"`
		Reason string    `json:"reasonCode,omitempty"`
	}
	for _, event := range row.Events {
		if len(event.Movies) > 0 {
			state.Movies = state.Movies[:0]
			for _, card := range event.Movies {
				state.Movies = append(state.Movies, card.MovieID)
			}
		}
		if len(event.Books) > 0 {
			state.Books = state.Books[:0]
			for _, card := range event.Books {
				state.Books = append(state.Books, bookKey{card.ComicID, card.PhotoID})
			}
		}
		switch event.Type {
		case "confirm_required":
			state.Write = event.Name
		case "message_done":
			if outcome := event.Outcome; outcome != nil && (outcome.Status != "completed" || outcome.ReasonCode != "") {
				state.Status, state.Reason = outcome.Status, outcome.ReasonCode
			}
		}
	}
	if len(state.Movies)+len(state.Books) == 0 && state.Write == "" && state.Status == "" {
		return row.Content
	}
	data, _ := json.Marshal(state)
	return strings.TrimSpace(row.Content + "\n<historical_turn>" + string(data) + "</historical_turn>")
}

func (a *App) projectModelHistory(ctx context.Context, sessionID string, rows []contracts.AIChatStoredMessageDTO) error {
	if err := a.store.RestoreAIReceiptStates(ctx, sessionID, rows); err != nil {
		return err
	}
	projectAIConfirmationOutcomes(rows)
	for i, row := range rows {
		rows[i].Content = projectTurnHistory(row)
	}
	return nil
}
