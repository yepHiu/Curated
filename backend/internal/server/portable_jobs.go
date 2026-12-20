package server

import (
	"context"
	"net/http"
	"sync"

	"github.com/google/uuid"

	"curated-backend/internal/portable"
)

// Job results contain host file paths, so polling has the same local-only access policy as starting a job.
type portableJob struct {
	ID       string            `json:"id"`
	Action   string            `json:"action"`
	Done     bool              `json:"done"`
	Error    string            `json:"error,omitempty"`
	Progress portable.Progress `json:"progress"`
	Result   *portable.Result  `json:"result,omitempty"`
}
type portableJobs struct {
	mu     sync.Mutex
	recent []*portableJob
	cancel context.CancelFunc
	closed bool
}

// startPortableJob takes ownership of the operation mutex until the result is published.
func (h *Handler) startPortableJob(w http.ResponseWriter, action string, q portable.Request) {
	j := &h.portableJobs
	j.mu.Lock()
	if j.closed {
		j.mu.Unlock()
		h.portableMu.Unlock()
		writeAppError(w, 503, "MIGRATION_UNAVAILABLE", "Server is stopping")
		return
	}
	ctx := h.runtimeContext
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	j.cancel = cancel
	job := &portableJob{ID: uuid.NewString(), Action: action}
	j.recent = append(j.recent, job)
	if len(j.recent) > 8 {
		j.recent = j.recent[1:]
	}
	initial := *job
	j.mu.Unlock()
	ctx = portable.WithProgress(ctx, func(p portable.Progress) { j.mu.Lock(); job.Progress = p; j.mu.Unlock() })
	go func() {
		defer h.portableMu.Unlock()
		defer cancel()
		res, err := portable.Execute(ctx, h.cfg, h.store, action, q)
		j.mu.Lock()
		defer j.mu.Unlock()
		job.Done = true
		j.cancel = nil
		if err != nil {
			job.Error = err.Error()
		} else {
			job.Result = &res
		}
	}()
	writeJSON(w, http.StatusAccepted, initial)
}
func (h *Handler) handleMigrationJob(w http.ResponseWriter, r *http.Request) {
	j := &h.portableJobs
	j.mu.Lock()
	for _, job := range j.recent {
		if job.ID == r.PathValue("id") {
			snapshot := *job
			j.mu.Unlock()
			writeJSON(w, 200, snapshot)
			return
		}
	}
	j.mu.Unlock()
	writeAppError(w, 404, "MIGRATION_JOB_UNKNOWN", "Migration job no longer available")
}

// StopMigrations drains the last publication before closing the store or releasing the installation lock.
func (h *Handler) StopMigrations() {
	j := &h.portableJobs
	j.mu.Lock()
	j.closed = true
	if j.cancel != nil {
		j.cancel()
	}
	j.mu.Unlock()
	h.portableMu.Lock()
	h.portableMu.Unlock()
}
