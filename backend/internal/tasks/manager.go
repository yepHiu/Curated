// Package tasks provides an in-memory task manager with lifecycle tracking, progress updates, and purging.
package tasks

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"curated-backend/internal/contracts"
	"go.uber.org/zap"
)

const TaskEventTypeTaskUpdated = "task.updated"

// TaskEvent is emitted whenever a task snapshot changes.
type TaskEvent struct {
	Resync bool              `json:"resync,omitempty"`
	Type   string            `json:"type"`
	Task   contracts.TaskDTO `json:"task"`
}

// Manager is a thread-safe in-memory task registry with lifecycle tracking and automatic eviction.
type Manager struct {
	logger      *zap.Logger
	mu          sync.RWMutex
	tasks       map[string]contracts.TaskDTO
	subscribers map[string]chan TaskEvent
	nextSubID   atomic.Uint64
	lastTaskNS  int64
	// 记录同秒内的完成顺序。仅在终态集合改变时重建最近任务索引。
	sequence      uint64
	finishedOrder map[string]uint64
	recent        []string
}

// NewManager creates an empty task Manager.
func NewManager() *Manager {
	return NewManagerWithLogger(nil)
}

// NewManagerWithLogger records lifecycle transitions outside the registry lock.
func NewManagerWithLogger(logger *zap.Logger) *Manager {
	return &Manager{
		logger:        logger,
		finishedOrder: make(map[string]uint64),
		tasks:         make(map[string]contracts.TaskDTO),
		subscribers:   make(map[string]chan TaskEvent),
	}
}

// cloneMetadata 复制任务传输层允许的可变集合，保留数值和诊断条目的 Go 类型。
func cloneMetadata(source map[string]any) map[string]any {
	if source == nil {
		return nil
	}
	result := make(map[string]any, len(source))
	for key, value := range source {
		result[key] = cloneValue(value)
	}
	return result
}

// cloneValue 递归隔离 JSON 容器。业务 DTO 按值发布，调用方不再修改其内部数据。
func cloneValue(value any) any {
	switch data := value.(type) {
	case map[string]any:
		return cloneMetadata(data)
	case map[string]string:
		return maps.Clone(data)
	case []string:
		return slices.Clone(data)
	case []any:
		result := slices.Clone(data)
		for i, v := range data {
			result[i] = cloneValue(v)
		}
		return result
	case []map[string]any:
		result := slices.Clone(data)
		for i, v := range data {
			result[i] = cloneMetadata(v)
		}
		return result
	default:
		return value
	}
}

// snapshot 隔离返回给消费者的任务，防止外部修改污染缓存或其他订阅者。
func snapshot(task contracts.TaskDTO) contracts.TaskDTO {
	task.Metadata = cloneMetadata(task.Metadata)
	return task
}

// Create registers a new pending task with a unique ID and enforces the in-memory cap.
func (m *Manager) Create(taskType string, metadata map[string]any) contracts.TaskDTO {
	return m.CreateContext(context.Background(), taskType, metadata)
}

// CreateContext links the new task to the initiating request without retaining its context.
func (m *Manager) CreateContext(ctx context.Context, taskType string, metadata map[string]any) contracts.TaskDTO {
	now := nowUTC()
	task := contracts.TaskDTO{
		Type:      taskType,
		Status:    contracts.TaskPending,
		CreatedAt: now,
		Progress:  0,
		Metadata:  cloneMetadata(metadata),
	}

	m.mu.Lock()
	// 部分平台时钟精度低于纳秒，同一时刻创建的同类任务也必须独立。
	prefix := sanitizeTaskType(taskType)
	m.lastTaskNS = max(time.Now().UnixNano(), m.lastTaskNS+1)
	for {
		task.TaskID = fmt.Sprintf("%s-%d", prefix, m.lastTaskNS)
		if _, exists := m.tasks[task.TaskID]; !exists {
			break
		}
		m.lastTaskNS++
	}
	m.tasks[task.TaskID] = task
	_ = m.enforceCap()
	m.publishLocked(task)
	m.mu.Unlock()
	m.logTransition(ctx, "", task)
	return snapshot(task)
}

// Restore registers a persisted task snapshot without changing its identity or
// timestamps. Restart-recoverable operations use it to rebuild runtime state.
// Restore intentionally does not publish a synthetic task.updated event.
func (m *Manager) Restore(task contracts.TaskDTO) bool {
	if strings.TrimSpace(task.TaskID) == "" || strings.TrimSpace(task.Type) == "" {
		return false
	}
	m.mu.Lock()
	m.tasks[task.TaskID] = snapshot(task)
	m.indexFinishedLocked(task)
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
		// 在锁内准备本次状态和事件快照。
		task.Status = contracts.TaskRunning
		task.StartedAt = nowUTC()
		task.Message = message
		return task
	})
}

// Progress updates a running task's progress percentage and status message.
func (m *Manager) Progress(taskID string, progress int, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		// 在锁内准备本次状态和事件快照。
		task.Status = contracts.TaskRunning
		task.Progress = progress
		task.Message = message
		return task
	})
}

// ProgressWithMetadata updates running progress and shallow-merges patch into task.Metadata (for scan UI counters, etc.).
func (m *Manager) ProgressWithMetadata(taskID string, progress int, message string, patch map[string]any) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		// 在锁内准备本次状态和事件快照。
		task.Status = contracts.TaskRunning
		task.Progress = progress
		task.Message = message
		// 写时复制，锁外读取的旧快照保持不变。
		task.Metadata = maps.Clone(task.Metadata)
		if task.Metadata == nil {
			task.Metadata = map[string]any{}
		}
		for k, v := range patch {
			task.Metadata[k] = cloneValue(v)
		}
		return task
	})
}

// Complete marks a task as completed with 100% progress and records the finish timestamp.
func (m *Manager) Complete(taskID, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		// 在锁内准备本次状态和事件快照。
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
		// 在锁内准备本次状态和事件快照。
		task.Status = contracts.TaskPartialFailed
		task.ErrorCode = code
		task.ErrorMessage = message
		task.Message = message
		task.FinishedAt = nowUTC()
		// 写时复制，锁外读取的旧快照保持不变。
		task.Metadata = maps.Clone(task.Metadata)
		if task.Metadata == nil {
			task.Metadata = map[string]any{}
		}
		for k, v := range patch {
			task.Metadata[k] = cloneValue(v)
		}
		return task
	})
}

// Fail marks a task as failed with an error code, error message, and finish timestamp.
func (m *Manager) Fail(taskID, code, message string) contracts.TaskDTO {
	return m.update(taskID, func(task contracts.TaskDTO) contracts.TaskDTO {
		// 在锁内准备本次状态和事件快照。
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
	return snapshot(task), ok
}

// indexFinishedLocked 在恢复、重新启动和完成任务时更新终态索引，调用方持有写锁。
func (m *Manager) indexFinishedLocked(task contracts.TaskDTO) {
	switch task.Status {
	case contracts.TaskCompleted, contracts.TaskFailed, contracts.TaskPartialFailed, contracts.TaskCancelled:
		if task.FinishedAt != "" {
			m.sequence++
			m.finishedOrder[task.TaskID] = m.sequence
			m.recent = nil
			return
		}
	}
	if _, ok := m.finishedOrder[task.TaskID]; ok {
		delete(m.finishedOrder, task.TaskID)
		m.recent = nil
	}
}

// ListRecentFinished 按完成时间及同秒内完成次序返回最近的独立快照。
func (m *Manager) ListRecentFinished(limit int) []contracts.TaskDTO {
	if limit <= 0 {
		limit = 30
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recent == nil {
		m.recent = make([]string, 0, len(m.finishedOrder))
		for id := range m.finishedOrder {
			m.recent = append(m.recent, id)
		}
		// 同秒完成时优先返回后收到的终态。
		slices.SortFunc(m.recent, func(a, b string) int {
			if c := cmp.Compare(m.tasks[b].FinishedAt, m.tasks[a].FinishedAt); c != 0 {
				return c
			}
			return cmp.Compare(m.finishedOrder[b], m.finishedOrder[a])
		})
	}
	count := min(limit, 100, len(m.recent))
	out := make([]contracts.TaskDTO, 0, count)
	for _, id := range m.recent[:count] {
		out = append(out, snapshot(m.tasks[id]))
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
				delete(m.finishedOrder, id)
				m.recent = nil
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
		delete(m.finishedOrder, terminal[i].id)
		m.recent = nil
	}
	return toRemove
}

func (m *Manager) update(taskID string, mutate func(contracts.TaskDTO) contracts.TaskDTO) contracts.TaskDTO {
	m.mu.Lock()
	task := m.tasks[taskID]
	previous := task.Status
	task = mutate(task)
	m.tasks[taskID] = task
	m.indexFinishedLocked(task)
	m.publishLocked(task)
	m.mu.Unlock()
	if previous != task.Status {
		m.logTransition(context.Background(), previous, task)
	}
	return snapshot(task)
}

// publishLocked 在同一写锁内按提交顺序发布。队列满时淘汰最旧事件，并通知订阅方补查。
func (m *Manager) publishLocked(task contracts.TaskDTO) {
	for _, ch := range m.subscribers {
		event := TaskEvent{Type: TaskEventTypeTaskUpdated, Task: snapshot(task)}
		select {
		case ch <- event:
		default:
			select {
			case <-ch:
				event.Resync = true
			default:
			}
			// 所有发送方由写锁串行化，此处至少有一个空位。
			ch <- event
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
