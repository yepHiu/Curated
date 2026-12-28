package server

import (
	"context"
	"curated-backend/internal/contracts"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type selectionProvider interface {
	SelectionCapabilities(context.Context) (contracts.SelectionCapabilities, error)
	CreateSelection(context.Context, contracts.SelectionRequest) (contracts.SelectionHeader, error)
	ResolveSelection(context.Context, string, int, int) (contracts.SelectionPage, error)
	RevokeSelection(context.Context, string, string) error
}

func (h *Handler) handleAgentSelections(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc, ok := h.mcp.(selectionProvider)
	if !ok {
		writeAppError(w, 503, "SELECTION_DISABLED", "Selections unavailable")
		return
	}
	ctx := r.Context()
	code := r.PathValue("code")
	var result any
	var err error
	switch r.Method {
	case http.MethodGet:
		if code == "" {
			result, err = svc.SelectionCapabilities(ctx)
		} else {
			result, err = svc.ResolveSelection(ctx, code, 0, 100)
		}
	case http.MethodPost:
		var req contracts.SelectionRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
			err = contracts.ErrSelectionInput
			break
		}
		result, err = svc.CreateSelection(ctx, req)
	case http.MethodDelete:
		err = svc.RevokeSelection(ctx, code, r.Header.Get("X-Selection-Revoke"))
		result = map[string]bool{"revoked": err == nil}
	}
	switch {
	case err == nil:
		writeJSON(w, 200, result)
	case errors.Is(err, contracts.ErrSelectionInput):
		writeAppError(w, 400, "SELECTION_INVALID", err.Error())
	case errors.Is(err, contracts.ErrSelectionDisabled):
		writeAppError(w, 403, "SELECTION_DISABLED", err.Error())
	case errors.Is(err, contracts.ErrSelectionUnavailable):
		writeAppError(w, 404, "SELECTION_UNAVAILABLE", err.Error())
	case errors.Is(err, contracts.ErrSelectionRate):
		writeAppError(w, 429, "SELECTION_RATE_LIMITED", err.Error())
	default:
		writeAppError(w, 500, "SELECTION_FAILED", "Selection operation failed")
	}
}
