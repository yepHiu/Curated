package tasks

import (
	"testing"
	"time"

	"curated-backend/internal/contracts"
)

func TestSubscribeReceivesTaskUpdatedEvents(t *testing.T) {
	t.Parallel()

	m := NewManager()
	subscriptionID, events, unsubscribe := m.Subscribe(8)
	if subscriptionID == "" {
		t.Fatal("subscriptionID is empty")
	}
	defer unsubscribe()

	task := m.Create("scan.library", map[string]any{"trigger": "manual"})
	if event := readTaskEvent(t, events); event.Type != TaskEventTypeTaskUpdated || event.Task.TaskID != task.TaskID {
		t.Fatalf("create event = %+v, want task.updated for %q", event, task.TaskID)
	}

	started := m.Start(task.TaskID, "Scanning")
	if event := readTaskEvent(t, events); event.Type != TaskEventTypeTaskUpdated || event.Task.Status != contracts.TaskRunning || event.Task.Message != started.Message {
		t.Fatalf("start event = %+v, want running task", event)
	}

	completed := m.Complete(task.TaskID, "Scan complete")
	if event := readTaskEvent(t, events); event.Type != TaskEventTypeTaskUpdated || event.Task.Status != contracts.TaskCompleted || event.Task.FinishedAt != completed.FinishedAt {
		t.Fatalf("complete event = %+v, want completed task", event)
	}

	unsubscribe()
	m.Fail(task.TaskID, "SCAN_FAILED", "ignored")
	select {
	case event, ok := <-events:
		if ok {
			t.Fatalf("received event after unsubscribe: %+v", event)
		}
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSubscribeDoesNotBlockOnSlowSubscriber(t *testing.T) {
	t.Parallel()

	m := NewManager()
	_, events, unsubscribe := m.Subscribe(1)
	defer unsubscribe()

	task := m.Create("scan.library", nil)
	// Fill the subscriber buffer and intentionally do not drain it before updates.
	_ = readTaskEvent(t, events)
	m.Progress(task.TaskID, 10, "ten")
	m.Progress(task.TaskID, 20, "twenty")
	m.Progress(task.TaskID, 30, "thirty")
}

func readTaskEvent(t *testing.T, events <-chan TaskEvent) TaskEvent {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task event")
		return TaskEvent{}
	}
}

func TestProgressWithMetadata_MergesPatch(t *testing.T) {
	t.Parallel()

	m := NewManager()
	task := m.Create("scan.library", map[string]any{"paths": []string{"/tmp"}})
	m.Start(task.TaskID, "running")

	_ = m.ProgressWithMetadata(task.TaskID, 50, "half", map[string]any{
		"scanTotal":     10,
		"scanProcessed": 5,
		"scanImported":  2,
	})

	got, ok := m.Get(task.TaskID)
	if !ok {
		t.Fatal("task missing")
	}
	if got.Progress != 50 || got.Message != "half" {
		t.Fatalf("progress/message: %+v", got)
	}
	if got.Metadata["scanTotal"] != 10 || got.Metadata["scanProcessed"] != 5 {
		t.Fatalf("metadata: %+v", got.Metadata)
	}
	if got.Metadata["paths"] == nil {
		t.Fatal("expected original metadata paths preserved")
	}
}

func TestPartialFail_PreservesProgressAndMergesMetadata(t *testing.T) {
	t.Parallel()

	m := NewManager()
	task := m.Create("import.movies", map[string]any{"totalFiles": 2})
	m.Start(task.TaskID, "copying")
	m.ProgressWithMetadata(task.TaskID, 50, "copied one", map[string]any{"completedFiles": 1})

	m.PartialFail(task.TaskID, "IMPORT_PARTIAL_FAILED", "1 file copied, 1 failed", map[string]any{
		"failedFiles": 1,
		"errorItems": []map[string]any{
			{"sourceName": "bad.mp4", "errorCode": "IMPORT_COPY_FAILED"},
		},
	})

	got, ok := m.Get(task.TaskID)
	if !ok {
		t.Fatal("task missing")
	}
	if got.Status != contracts.TaskPartialFailed {
		t.Fatalf("Status = %q, want %q", got.Status, contracts.TaskPartialFailed)
	}
	if got.ErrorCode != "IMPORT_PARTIAL_FAILED" || got.ErrorMessage != "1 file copied, 1 failed" {
		t.Fatalf("error fields: %+v", got)
	}
	if got.Progress != 50 {
		t.Fatalf("Progress = %d, want preserved 50", got.Progress)
	}
	if got.FinishedAt == "" {
		t.Fatal("expected FinishedAt set")
	}
	if got.Metadata["totalFiles"] != 2 || got.Metadata["completedFiles"] != 1 || got.Metadata["failedFiles"] != 1 {
		t.Fatalf("metadata = %+v", got.Metadata)
	}
	if _, ok := got.Metadata["errorItems"].([]map[string]any); !ok {
		t.Fatalf("errorItems type = %T", got.Metadata["errorItems"])
	}
}

func TestListRecentFinished_LimitAndDescendingOrder(t *testing.T) {
	t.Parallel()
	m := NewManager()
	prev := ""
	for i := 0; i < 4; i++ {
		x := m.Create("scan.library", nil)
		m.Start(x.TaskID, "s")
		m.Complete(x.TaskID, "done")
		time.Sleep(time.Millisecond)
		got := m.ListRecentFinished(1)
		if len(got) != 1 {
			t.Fatalf("iteration %d: limit 1 got %d", i, len(got))
		}
		if prev != "" && got[0].FinishedAt < prev {
			t.Fatalf("not descending: %q after %q", got[0].FinishedAt, prev)
		}
		prev = got[0].FinishedAt
	}
	if len(m.ListRecentFinished(2)) != 2 {
		t.Fatal("expected 2 recent")
	}
}

func TestListRecentFinished_SkipsRunning(t *testing.T) {
	t.Parallel()
	m := NewManager()
	r := m.Create("scan.library", nil)
	m.Start(r.TaskID, "run")
	c := m.Create("scrape.movie", nil)
	m.Complete(c.TaskID, "x")
	got := m.ListRecentFinished(10)
	if len(got) != 1 || got[0].TaskID != c.TaskID {
		t.Fatalf("got %+v", got)
	}
	if got[0].Status != contracts.TaskCompleted {
		t.Fatalf("status %q", got[0].Status)
	}
}

func TestRestorePreservesPersistedSnapshotWithoutPublishing(t *testing.T) {
	t.Parallel()
	m := NewManager()
	_, events, unsubscribe := m.Subscribe(1)
	defer unsubscribe()
	snapshot := contracts.TaskDTO{
		TaskID:    "import.movies-restored",
		Type:      contracts.TaskTypeImportMovies,
		Status:    contracts.TaskRunning,
		Progress:  42,
		Message:   "Uploading movies",
		CreatedAt: "2026-07-20T00:00:00Z",
		StartedAt: "2026-07-20T00:00:01Z",
		Metadata:  map[string]any{"uploadId": "upload_restored"},
	}
	if !m.Restore(snapshot) {
		t.Fatal("Restore returned false")
	}
	got, ok := m.Get(snapshot.TaskID)
	if !ok || got.Progress != snapshot.Progress || got.CreatedAt != snapshot.CreatedAt || got.Metadata["uploadId"] != "upload_restored" {
		t.Fatalf("restored snapshot=%+v ok=%v", got, ok)
	}
	select {
	case event := <-events:
		t.Fatalf("Restore published event %+v", event)
	default:
	}
	if m.Restore(contracts.TaskDTO{}) {
		t.Fatal("Restore accepted empty snapshot")
	}
}

func TestTaskImportSnapshotsKeepTheirOriginalStage(t *testing.T) {
	m := NewManager()
	created := m.Create(contracts.TaskTypeImportMovies, map[string]any{"stage": "uploading"})
	running := m.ProgressWithMetadata(created.TaskID, 99, "", map[string]any{"stage": "committing"})
	m.PartialFail(created.TaskID, "code", "error", map[string]any{"stage": "failed"})
	if created.Metadata["stage"] != "uploading" || running.Metadata["stage"] != "committing" {
		t.Fatal("later progress changed a published snapshot")
	}
}
