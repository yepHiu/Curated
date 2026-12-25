package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

func (h *Handler) handleAIModels(w http.ResponseWriter, r *http.Request) {
	if h.aiActionProvider == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "ai provider runtime not available")
		return
	}
	var draft contracts.AIModelsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&draft); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid request body")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, h.aiActionProvider.ListAIModels(r.Context(), draft))
}

// handleAIProviderTest reports whether the configured (or drafted) provider
// answers a minimal chat completion; failures return HTTP 200 with ok=false so
// the settings UI can surface the message (same contract as proxy pings).
func (h *Handler) handleAIProviderTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.aiActionProvider == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "ai provider runtime not available")
		return
	}

	var req contracts.AIProviderTestRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid request body")
			return
		}
	}

	var override *contracts.AIProviderSettingsDTO
	if req.Provider != nil {
		override = &contracts.AIProviderSettingsDTO{
			Kind:    config.NormalizeAIProviderKind(req.Provider.Kind),
			BaseURL: strings.TrimSpace(req.Provider.BaseURL),
			APIKey:  req.Provider.APIKey,
			Model:   strings.TrimSpace(req.Provider.Model),
		}
	}

	resp := h.aiActionProvider.TestAIProvider(r.Context(), override)
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleAIAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.aiActionProvider == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "ai action runtime not available")
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "action name is required")
		return
	}
	var req contracts.AIActionRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid request body")
			return
		}
	}
	dto, err := h.aiActionProvider.RunAIAction(r.Context(), name, req)
	if err != nil {
		writeAIActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (h *Handler) handleAIConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.aiActionProvider == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "ai action runtime not available")
		return
	}
	var req contracts.AIToolApplyRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid request body")
			return
		}
	}
	dto, err := h.aiActionProvider.ApplyAITool(r.Context(), req)
	if err != nil {
		writeAIActionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func writeAIActionError(w http.ResponseWriter, err error) {
	var toolErr *core.ToolError
	if errors.As(err, &toolErr) && (toolErr.Code == "AI_DISABLED" || toolErr.Code == "AI_READ_ONLY" || toolErr.Code == "AI_TOOL_PERMISSION_DENIED") {
		writeAppError(w, http.StatusForbidden, toolErr.Code, toolErr.Message)
		return
	}
	if errors.As(err, &toolErr) && toolErr.Code == "AI_WRITE_CONFLICT" {
		writeAppError(w, http.StatusConflict, toolErr.Code, toolErr.Message)
		return
	}
	if errors.Is(err, llm.ErrInvalidConfig) {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeAIProviderUnavailable, err.Error())
		return
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "unknown action"):
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, msg)
	case strings.Contains(msg, "movie not found"):
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, msg)
	case strings.Contains(msg, "confirm token"):
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeAIConfirmExpired, msg)
	case strings.Contains(msg, "required") || strings.Contains(msg, "empty") || strings.Contains(msg, "too long"):
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, msg)
	default:
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeAIActionFailed, msg)
	}
}
