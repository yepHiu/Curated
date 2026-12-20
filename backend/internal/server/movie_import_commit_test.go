package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
)

type delayedImportScanner struct {
	release chan struct{}
	calls   atomic.Int32
}

func (d *delayedImportScanner) TrackImportFile(kind, path string) func(bool) {
	<-d.release
	return func(bool) {}
}
func (d *delayedImportScanner) StartImportScan(_ context.Context, b contracts.ImportScan) (contracts.TaskDTO, error) {
	d.calls.Add(1)
	return contracts.TaskDTO{TaskID: "scan-" + b.ImportTaskID}, nil
}

func TestMovieImportAsyncCommitReplay(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(map[bool]string{false: "response loss", true: "restart"}[restart], func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			root := t.TempDir()
			store := newImportTestStore(t, t.TempDir())
			lib, err := store.AddLibraryPath(ctx, root, "movies")
			if err != nil {
				t.Fatal(err)
			}
			scans := &delayedImportScanner{release: make(chan struct{})}
			start := func(run context.Context) *httptest.Server {
				h := NewHandler(Deps{Logger: zap.NewNop(), RuntimeContext: run, Store: store, Tasks: tasks.NewManager(), ImportScanner: scans, DefaultImportLibraryPathCtl: &stubDefaultImportLibraryPathCtl{id: lib.ID}})
				srv := httptest.NewServer(h.Routes())
				t.Cleanup(srv.Close)
				return srv
			}
			srv := start(nil)
			created := createMovieImportUploadForTest(t, srv.URL, "ABC-123.mp4", 4)
			putMovieImportUploadChunkForTest(t, srv.URL, created.UploadID, created.Files[0].FileID, 0, 0, "data")
			if restart {
				srv.Close()
				now := time.Now()
				if err := store.TransitionMovieImportUploadState(ctx, created.UploadID, []string{"uploading"}, "committing", now, formatUploadRuntimeTime(now.Add(time.Hour)), "", "", ""); err != nil {
					t.Fatal(err)
				}
				srv = start(ctx)
			} else {
				client := http.Client{Timeout: 2 * time.Second}
				resp, err := client.Post(srv.URL+"/api/import/movies/uploads/"+created.UploadID+"/commit?async=1", "application/json", nil)
				if err != nil {
					close(scans.release)
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusAccepted {
					t.Fatal(resp.StatusCode)
				}
			}
			active := getMovieImportUploadForTest(t, srv.URL, created.UploadID)
			if active.State != "committing" || active.Task.TaskID != created.Task.TaskID {
				t.Fatalf("active %+v", active)
			}
			if !restart {
				if again := commitMovieImportUploadForTest(t, srv.URL, created.UploadID); again.TaskID != created.Task.TaskID || again.Status != "running" {
					t.Fatalf("duplicate %+v", again)
				}
			}
			close(scans.release)
			until := time.Now().Add(5 * time.Second)
			for {
				_, e := store.GetMovieImportUploadSession(ctx, created.UploadID)
				if errors.Is(e, storage.ErrMovieImportUploadNotFound) {
					break
				}
				if time.Now().After(until) {
					t.Fatal("commit did not finish")
				}
				time.Sleep(10 * time.Millisecond)
			}
			srv.Close()
			srv = start(nil)
			result := getMovieImportUploadForTest(t, srv.URL, created.UploadID)
			if result.State != "committed" || result.Task.Metadata["scanTaskId"] != "scan-"+created.Task.TaskID {
				t.Fatal(result)
			}
			replay := commitMovieImportUploadForTest(t, srv.URL, created.UploadID)
			if replay.TaskID != created.Task.TaskID || replay.Status != "completed" || scans.calls.Load() != 1 {
				t.Fatal(replay)
			}
			resp, err := http.Get(srv.URL + "/api/tasks/" + created.Task.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var task contracts.TaskDTO
			if err = json.NewDecoder(resp.Body).Decode(&task); err != nil || task.Status != "completed" {
				t.Fatalf("receipt %+v %v", task, err)
			}
			// Once the upload session is gone, its receipt must still wake the idle janitor.
			manager := newMovieImportUploadSessionStore(store, tasks.NewManager(), zap.NewNop())
			now := time.Now()
			manager.now = func() time.Time { return now }
			next, err := manager.maintainUploads(ctx, now, nil, false)
			if err != nil || next.Before(now.Add(23*time.Hour)) || next.After(now.Add(24*time.Hour)) {
				t.Fatalf("expected receipt expiry deadline, got %v, %v", next, err)
			}
			now = next
			if next, err = manager.maintainUploads(ctx, now, nil, false); err != nil || !next.IsZero() {
				t.Fatalf("expected idle janitor after receipt expiry, got %v, %v", next, err)
			}
			if _, e := store.MovieUploadReceipt(ctx, created.UploadID, "", time.Now()); !errors.Is(e, storage.ErrMovieImportUploadNotFound) {
				t.Fatal(e)
			}
			if data, err := os.ReadFile(filepath.Join(root, "ABC-123.mp4")); err != nil || string(data) != "data" {
				t.Fatal(err)
			}
		})
	}
}

func TestMovieImportSlowCopyShutdownAndRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fallback.mp4")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	done := make(chan error, 1)
	go func() { done <- copyMovieImportFallback(ctx, r, path) }()
	if _, err := w.Write([]byte("half")); err != nil {
		t.Fatal(err)
	}
	if err := copyMovieImportFallback(ctx, r, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("exclusive destination: %v", err)
	}
	cancel()
	_ = w.CloseWithError(context.Canceled)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted copy: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("partial destination left behind: %v", err)
	}
	if err := copyMovieImportFallback(t.Context(), strings.NewReader("halfdone"), path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "halfdone" {
		t.Fatalf("retried copy: %q %v", data, err)
	}
}
