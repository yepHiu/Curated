package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/llm"
	"curated-backend/internal/mcp"
	"curated-backend/internal/opencode"
)

// OrganizationModel runs the selected item's source and validation feedback in
// a private OpenCode session. Only the host can apply a result or retry a job.
type OrganizationModel struct {
	Engine      *opencode.Session
	Provider    *llm.Client
	InputBudget int
}

var ErrOrganizationEngine = errors.New("OpenCode organization engine unavailable")

type organizationRequest struct {
	Messages []llm.ChatMessage
	Tools    []json.RawMessage
}

// Check the native transcript against the host's selected input before forwarding
// it. On correction, only this item's rejected answer and feedback are expected.
func (r organizationRequest) matches(expected []llm.ChatMessage) bool {
	if len(r.Tools) != 0 || len(r.Messages) != len(expected) || r.Messages[0].Role != "system" || !strings.Contains(r.Messages[0].Content, expected[0].Content) {
		return false
	}
	for i, m := range r.Messages[1:] {
		if m.Role != expected[i+1].Role || m.Content != expected[i+1].Content || len(m.ToolCalls) > 0 || m.ToolCallID != "" {
			return false
		}
	}
	return true
}

func (m OrganizationModel) Complete(ctx context.Context, messages []llm.ChatMessage, maxTokens int) (string, error) {
	if len(messages) < 2 || messages[0].Role != "system" || messages[len(messages)-1].Role != "user" {
		return "", errors.New("invalid organization prompt")
	}
	child, stop := context.WithCancel(ctx)
	defer stop()
	var once sync.Once
	var modelErr error
	mux := http.NewServeMux()
	mux.Handle("/tools", mcp.ChatTools(nil, nil))
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		// The job controls the retry budget, including transient provider errors.
		handled := false
		once.Do(func() {
			handled = true
			modelErr = m.serveModel(child, w, r, messages, maxTokens)
			if modelErr != nil {
				stop()
			}
		})
		if !handled {
			http.Error(w, "model step closed", http.StatusGone)
		}
	})
	correction := len(messages) > 2
	answer, err := m.Engine.RunOrganization(child, messages[len(messages)-1].Content, messages[0].Content, correction, mcp.ChatTools(nil, nil), mux)
	stop()
	// Join any in-flight handler before reading its provider error or dropping the process.
	once.Do(func() {
		if err == nil {
			modelErr = fmt.Errorf("%w: session finished without a model request", ErrOrganizationEngine)
		}
	})
	if err != nil || modelErr != nil {
		m.Engine.Discard()
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if modelErr != nil {
		return "", modelErr
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrOrganizationEngine, err)
	}
	return answer, nil
}

func (m OrganizationModel) serveModel(ctx context.Context, w http.ResponseWriter, r *http.Request, expected []llm.ChatMessage, maxTokens int) error {
	var req organizationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&req); err != nil || !req.matches(expected) {
		return fmt.Errorf("%w: unexpected organization transcript", ErrOrganizationEngine)
	}
	req.Messages[0].Content = cleanEngineInstructions(req.Messages[0].Content)
	if estimatedRequestBytes(req.Messages, nil) > m.InputBudget {
		return &core.ToolError{Code: "AI_CONTEXT_TOO_LARGE", Message: "Organization input exceeds model context budget"}
	}
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	detach := context.AfterFunc(r.Context(), cancel)
	defer detach()
	answer, err := m.Provider.Complete(requestCtx, req.Messages, maxTokens)
	if err != nil {
		return err
	}
	// Keep oversized provider output out of the native event stream.
	if len(answer) > 256<<10 {
		return llm.ErrOutputTruncated
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if err := writeModelChunk(w, map[string]any{"role": "assistant", "content": answer}, nil); err != nil {
		return err
	}
	if err := writeModelChunk(w, map[string]any{}, "stop"); err != nil {
		return err
	}
	_, err = fmt.Fprint(w, "data: [DONE]\n\n")
	return err
}
