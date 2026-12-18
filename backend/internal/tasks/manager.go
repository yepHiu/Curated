// Package tasks provides an in-memory task manager with lifecycle tracking, progress updates, and purging.
package tasks

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"curated-backend/internal/contracts"
)

const TaskEventTypeTaskUpdated = "task.updated"

// TaskEvent is emitted whenever a task snapshot changes.
type TaskEvent struct {
	Type string            `json:"type"`
	Task contracts.TaskDTO `json:"task"`
}

// Manager is a thread-safe in-memory task registry with lifecycle tracking and automatic eviction.
type Manager struct {
	mu          sync.RWMutex
	tasks       map[string]contracts.TaskDTO
	subscribers map[string]chan TaskEvent
	nextSubID   atomic.Uint64
}

// NewManager creates an empty task Manager.
func NewManager() *Manager {
	return &Manager{
		tasks:       make(map[string]contracts.TaskDTO),
		subscribers: make(map[string]chan TaskEvent),
	}
}

// Create registers a new pending task with a unique ID and enforces the in-memory cap.
func (m *Manager) Create(taskType string, metadata map[string]any) contracts.TaskDTO {
	now := nowUTC()
	task := contracts.TaskDTO{
		TaskID:    fmt.Sprintf("%s-%d", sanitizeTaskType(taskType), time.Now().UnixNano()),
		Type:      taskType,
		Status:    contracts.TaskPending,
		CreatedAt: now,
		Progress:  0,
		Metadata:  metadata,
	}

	m.mu.Lock()
	m.tasks[task.TaskID] = task
	_ = m.enforceCap()
	m.mu.Unlock()

	m.publishTaskUpdated(task)
	return task
}

// Restore registers a persisted task snapshot without changing its identity or
// timestamps. Restart-recoverable operations use it to rebuild runtime state.
// Restore intentionally does not publish a synthetic task.updated event.
func (m *Manager) Restore(task contracts.TaskDTO) bool {
	if strings.TrimSpace(task.TaskID) == "" || strings.TrimSpace(task.Type) == "" {
		return false
	}
	m.mu.Lock()
	m.tasks[task.TaskID] = task
	_ = m.enforceCap()
	m.mu.Unlock()
	return true
}

// Subscribe registers a listener for future task events. The returned
// unsubscribe function is idempotent and closes the event channel.
func (m *Manager) Subscribe(buffer int) (string, <-chan TaskEvent, func()) {
	if buffer <= 0 {
		buffer = 1
	}
	id := fmt.Sprintf("task-sub-%d", m.nextSubID.Add(1))
	ch := make(chan TaskEvent, buffer)

	m.mu.Lock()
	m.subscribers[id] = ch
	m.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			m.mu.Lock()
			if current, ok := m.subscribers[id]; ok {
				delete(m.subscribers, id)
				close(current)
			}
			m.mu.Unlock()
		})
	}

	return id, ch, unsubscribe
}

// Start transitions a task to running and records the start timestamp.
func (m *Manager) Start(taskID, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskRunning
		task.StartedAt = nowUTC()
		task.Message = message
		return task
	})
}

// Progress updates a running task's progress percentage and status message.
func (m *Manager) Progress(taskID string, progress int, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskRunning
		task.Progress = progress
		task.Message = message
		return task
	})
}

// ProgressWithMetadata updates running progress and shallow-merges patch into task.Metadata (for scan UI counters, etc.).
func (m *Manager) ProgressWithMetadata(taskID string, progress int, message string, patch map[string]any) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskRunning
		task.Progress = progress
		task.Message = message
		// Previously emitted snapshots can still be encoded by SSE or HTTP readers.
		task.Metadata = maps.Clone(task.Metadata)
		if task.Metadata == nil {
			task.Metadata = map[string]any{}
		}
		for k, v := range patch {
			task.Metadata[k] = v
		}
		return task
	})
}

// Complete marks a task as completed with 100% progress and records the finish timestamp.
func (m *Manager) Complete(taskID, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskCompleted
		task.Progress = 100
		task.Message = message
		task.FinishedAt = nowUTC()
		return task
	})
}

// PartialFail marks a task as partially failed and shallow-merges diagnostic metadata.
func (m *Manager) PartialFail(taskID, code, message string, patch map[string]any) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskPartialFailed
		task.ErrorCode = code
		task.ErrorMessage = message
		task.Message = message
		task.FinishedAt = nowUTC()
		// Previously emitted snapshots can still be encoded by SSE or HTTP readers.
		task.Metadata = maps.Clone(task.Metadata)
		if task.Metadata == nil {
			task.Metadata = map[string]any{}
		}
		for k, v := range patch {
			task.Metadata[k] = v
		}
		return task
	})
}

// Fail marks a task as failed with an error code, error message, and finish timestamp.
func (m *Manager) Fail(taskID, code, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		task.Status = contracts.TaskFailed
		task.ErrorCode = code
		task.ErrorMessage = message
		task.FinishedAt = nowUTC()
		return task
	})
}

// Cancel closes a cancelled background task without presenting it as a failure.
func (m *Manager) Cancel(taskID, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		// Cancellation keeps progress already committed by the worker.
		task.Status = contracts.TaskCancelled
		task.FinishedAt = nowUTC()
		task.Message = message
		return task
	})
}

// Get returns the task snapshot for taskID, or false if not found.
func (m *Manager) Get(taskID string) (contracts.TaskDTO, bool) {
	m.mu.RLock()
	task, ok := m.tasks[taskID]
	m.mu.RUnlock()
	return task, ok
}

// ListRecentFinished returns terminal tasks with a non-empty FinishedAt, newest first.
func (m *Manager) ListRecentFinished(limit int) []contracts.TaskDTO {
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	m.mu.RLock()
	out := make([]contracts.TaskDTO, 0, len(m.tasks))
	for _, t := range m.tasks {
		switch t.Status {
		case contracts.TaskCompleted, contracts.TaskFailed, contracts.TaskPartialFailed, contracts.TaskCancelled:
			if t.FinishedAt != "" {
				out = append(out, t)
			}
		default:
		}
	}
	m.mu.RUnlock()

	slices.SortFunc(out, func(a, b contracts.TaskDTO) int {
		if a.FinishedAt > b.FinishedAt {
			return -1
		}
		if a.FinishedAt < b.FinishedAt {
			return 1
		}
		return 0
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

const (
	defaultTaskMaxAge = 24 * time.Hour
	maxInMemoryTasks  = 5000
)

// PurgeOldTasks removes terminal tasks whose FinishedAt is older than maxAge.
// Returns the number of tasks removed.
func (m *Manager) PurgeOldTasks(maxAge time.Duration) int {
	if maxAge <= 0 {
		maxAge = defaultTaskMaxAge
	}
	cutoff := time.Now().UTC().Add(-maxAge).Format(time.RFC3339)

	m.mu.Lock()
	defer m.mu.Unlock()

	removed := 0
	for id, t := range m.tasks {
		switch t.Status {
		case contracts.TaskCompleted, contracts.TaskFailed,
			contracts.TaskPartialFailed, contracts.TaskCancelled:
			if t.FinishedAt != "" && t.FinishedAt < cutoff {
				delete(m.tasks, id)
				removed++
			}
		}
	}
	return removed
}

// enforceCap prunes the oldest terminal tasks when the map exceeds maxInMemoryTasks.
func (m *Manager) enforceCap() int {
	// Called from Create while already holding m.mu.Lock().
	if len(m.tasks) <= maxInMemoryTasks {
		return 0
	}

	type entry struct {
		id         string
		finishedAt string
	}
	var terminal []entry
	for id, t := range m.tasks {
		switch t.Status {
		case contracts.TaskCompleted, contracts.TaskFailed,
			contracts.TaskPartialFailed, contracts.TaskCancelled:
			if t.FinishedAt != "" {
				terminal = append(terminal, entry{id, t.FinishedAt})
			}
		}
	}
	if len(terminal) == 0 {
		return 0
	}

	slices.SortFunc(terminal, func(a, b entry) int {
		if a.finishedAt < b.finishedAt {
			return -1
		}
		if a.finishedAt > b.finishedAt {
			return 1
		}
		return 0
	})

	toRemove := len(m.tasks) - maxInMemoryTasks/2
	if toRemove > len(terminal) {
		toRemove = len(terminal)
	}
	for i := 0; i < toRemove; i++ {
		delete(m.tasks, terminal[i].id)
	}
	return toRemove
}

func (m *Manager) update(taskID string, mutate func(contracts.TaskDTO) contracts.TaskDTO) contracts.TaskDTO {
	m.mu.Lock()
	task := m.tasks[taskID]
	task = mutate(task)
	m.tasks[taskID] = task
	m.mu.Unlock()

	m.publishTaskUpdated(task)
	return task
}

func (m *Manager) publishTaskUpdated(task contracts.TaskDTO) {
	event := TaskEvent{Type: TaskEventTypeTaskUpdated, Task: task}

	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, ch := range m.subscribers {
		select {
		case ch <- event:
		default:
		}
	}
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func sanitizeTaskType(taskType string) string {
	sanitized := make([]rune, 0, len(taskType))
	for _, r := range taskType {
		if r == '.' || r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sanitized = append(sanitized, r)
			continue
		}
		sanitized = append(sanitized, '-')
	}
	return string(sanitized)
}
