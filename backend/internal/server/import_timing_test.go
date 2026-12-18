package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"curated-backend/internal/contracts"
	"curated-backend/internal/tasks"
)

func TestMediaImportTiming(t *testing.T) {
	store := newImportTestStore(t, t.TempDir())
	root := t.TempDir()
	path, err := store.AddLibraryPath(t.Context(), root, "library")
	if err != nil {
		t.Fatal(err)
	}
	core, logs := observer.New(zap.DebugLevel)
	h := NewHandler(Deps{
		Logger: zap.New(core), Store: store, Tasks: tasks.NewManager(),
		DefaultImportLibraryPathCtl: &stubDefaultImportLibraryPathCtl{id: path.ID},
		ScanStarter:                 &recordingScanStarter{},
	})
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()
	upload := createMovieImportUploadForTest(t, srv.URL, "private-name.mp4", 7)
	url := srv.URL + "/api/import/movies/uploads/" + upload.UploadID
	r, err := http.Post(url+"/commit", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("incomplete commit status=%d", r.StatusCode)
	}
	for range 2 {
		putMovieImportUploadChunkForTest(t, srv.URL, upload.UploadID, upload.Files[0].FileID, 0, 0, "payload")
	}
	commitMovieImportUploadForTest(t, srv.URL, upload.UploadID)
	body, ct := multipartMoviesBody(t, map[string]string{"private-small.mp4": "payload"})
	r, err = http.Post(srv.URL+"/api/import/movies", ct, body)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusAccepted {
		t.Fatalf("multipart status=%d", r.StatusCode)
	}

	entries := logs.FilterMessage("media_import_timing").All()
	want := []string{"create/created", "commit/failed", "chunk/stored", "chunk/duplicate", "commit/completed", "multipart/completed"}
	if len(entries) != len(want) {
		t.Fatalf("timing entries=%v", entries)
	}
	for i, entry := range entries {
		m := entry.ContextMap()
		if fmt.Sprint(m["operation"], "/", m["outcome"]) != want[i] || m["taskType"] != contracts.TaskTypeImportMovies || (i < 5 && m["taskId"] != upload.Task.TaskID) {
			t.Fatalf("unexpected timing %d: %v", i, m)
		}
		for _, sensitive := range []string{root, "private-", "payload"} {
			if strings.Contains(fmt.Sprint(m), sensitive) {
				t.Fatalf("sensitive value in timing: %v", m)
			}
		}
		keys := []string{"duration_us"}
		if m["operation"] == "chunk" {
			if entry.Level != zap.DebugLevel {
				t.Fatal("successful chunks should be debug only")
			}
			keys = append(keys, "lock_wait_us", "copy_us", "sync_us", "ledger_us")
			if i == 3 && (m["bytes"] != int64(0) || m["ledger_us"] != int64(0)) {
				t.Fatalf("duplicate reported a new write: %v", m)
			}
		}
		if m["outcome"] == "completed" {
			if m["scanTaskId"] != "scan-after-import" || m["bytes"] != int64(7) {
				t.Fatalf("missing scan handoff: %v", m)
			}
			keys = append(keys, "publish_us", "scan_start_us")
		}
		for _, key := range keys {
			if v, ok := m[key].(int64); !ok || v < 0 {
				t.Fatalf("bad %s: %v", key, m)
			}
		}
	}
}
