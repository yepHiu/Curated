package server

import (
	"errors"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (h *Handler) handleListFileRecoveryCandidates(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	snap, err := h.store.GetFileRecoverySnapshot(r.Context())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list file recovery candidates failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to list file recovery candidates")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (h *Handler) handleConfirmFileRecoveryCandidate(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	candidateID := strings.TrimSpace(r.PathValue("candidateId"))
	out, err := h.store.ConfirmFileRecoveryCandidate(r.Context(), candidateID)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrRecoveryCandidateNotFound):
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "recovery candidate not found")
		case errors.Is(err, storage.ErrRecoveryCandidateInvalid):
			writeAppError(w, http.StatusConflict, contracts.ErrorCodeConflict, err.Error())
		default:
			if h.logger != nil {
				h.logger.Warn("confirm file recovery candidate failed", zap.Error(err), zap.String("candidateId", candidateID))
			}
			writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to confirm file recovery candidate")
		}
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleRejectFileRecoveryCandidate(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusServiceUnavailable, contracts.ErrorCodeInternal, "storage unavailable")
		return
	}
	candidateID := strings.TrimSpace(r.PathValue("candidateId"))
	if err := h.store.RejectFileRecoveryCandidate(r.Context(), candidateID); err != nil {
		if errors.Is(err, storage.ErrRecoveryCandidateNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "recovery candidate not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("reject file recovery candidate failed", zap.Error(err), zap.String("candidateId", candidateID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to reject file recovery candidate")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": candidateID, "status": "rejected"})
}
