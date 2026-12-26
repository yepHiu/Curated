package server

import (
	"net/http"

	"curated-backend/internal/contracts"
)

// handleAuthStatus returns a fixed unlocked status while PIN App Lock is retired,
// preserving compatibility for Desktop and older clients.
func (h *Handler) handleAuthStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, contracts.AuthStatusDTO{
		PINEnabled:        false,
		Unlocked:          true,
		SetupRequired:     false,
		PINLength:         0,
		SessionTTLMinutes: 60,
		LANRequiresPIN:    false,
		LockOnRestart:     false,
	})
}
