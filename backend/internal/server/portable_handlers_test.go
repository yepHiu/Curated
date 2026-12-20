package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/storage"
)

// A job survives the initiating HTTP request and publishes its final result to local polling clients.
func TestPortableInventoryJob(t *testing.T) {
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(t.TempDir(), "library.db")
	store, err := storage.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{Store: store, Cfg: cfg})
	defer h.StopMigrations()
	routes := h.Routes()
	request := func(method, path, peer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader("{}"))
		r.RemoteAddr = peer
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		return w
	}
	local := "127.0.0.1:4521"
	w := request(http.MethodPost, "/api/maintenance/migration/inventory?async=1", local)
	var job portableJob
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	if err = json.Unmarshal(w.Body.Bytes(), &job); err != nil || job.ID == "" {
		t.Fatal(job, err)
	}
	path := "/api/maintenance/migration/jobs/" + job.ID
	if w = request(http.MethodGet, path, "192.0.2.2:4521"); w.Code != http.StatusForbidden {
		t.Fatalf("remote polling status %d", w.Code)
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		w = request(http.MethodGet, path, local)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if err = json.Unmarshal(w.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.Done {
			if job.Error != "" || job.Result == nil || job.Result.Library == nil {
				t.Fatalf("incomplete job: %+v", job)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("inventory job did not complete")
}
