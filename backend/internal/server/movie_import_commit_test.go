package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
			if err = store.PurgeMovieUploadReceipts(ctx, time.Now().Add(25*time.Hour)); err != nil {
				t.Fatal(err)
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
