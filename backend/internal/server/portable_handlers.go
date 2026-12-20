package server

import (
	"net/http"

	"curated-backend/internal/portable"
)

// handleMigration uses the authenticated Server-local management boundary shared with backups.
func (h *Handler) handleMigration(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, 503, "MIGRATION_UNAVAILABLE", "Library storage unavailable")
		return
	}
	var q portable.Request
	action := "status"
	if r.Method == http.MethodPost {
		action = r.PathValue("action")
		if err := decodeStrictJSONBody(w, r, &q); err != nil {
			writeAppError(w, 400, "MIGRATION_INVALID_REQUEST", err.Error())
			return
		}
		if !h.portableMu.TryLock() {
			writeAppError(w, 409, "MIGRATION_BUSY", "A migration operation is running")
			return
		}
		if r.URL.Query().Get("async") == "1" {
			h.startPortableJob(w, action, q)
			return
		}
		defer h.portableMu.Unlock()
		h.portableJobs.mu.Lock()
		closed := h.portableJobs.closed
		h.portableJobs.mu.Unlock()
		if closed {
			writeAppError(w, 503, "MIGRATION_UNAVAILABLE", "Server is stopping")
			return
		}
	}
	result, err := portable.Execute(r.Context(), h.cfg, h.store, action, q)
	if err != nil {
		writeAppError(w, 400, "MIGRATION_FAILED", err.Error())
		return
	}
	writeJSON(w, 200, result)
}
