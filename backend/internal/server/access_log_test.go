package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"curated-backend/internal/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestWithAccessLog_FailedRead(t *testing.T) {
	core, obs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	h := WithAccessLog(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/library/movies", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	entries := obs.All()
	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d", len(entries))
	}
	if entries[0].Message != "http_access" {
		t.Fatalf("unexpected message: %q", entries[0].Message)
	}
	if entries[0].ContextMap()["status"].(int64) != 418 {
		t.Fatalf("expected status 418, got %v", entries[0].ContextMap()["status"])
	}
}

func TestWithAccessLog_HealthIsDebug(t *testing.T) {
	core, obs := observer.New(zap.DebugLevel)
	logger := zap.New(core)

	h := WithAccessLog(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	entries := obs.All()
	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d", len(entries))
	}
	if entries[0].Level != zap.DebugLevel {
		t.Fatalf("expected debug for /api/health, got %v", entries[0].Level)
	}
}

func TestWithAccessLog_TasksRecentIsDebug(t *testing.T) {
	core, obs := observer.New(zap.DebugLevel)
	logger := zap.New(core)

	h := WithAccessLog(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/recent", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	entries := obs.All()
	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d", len(entries))
	}
	if entries[0].Level != zap.DebugLevel {
		t.Fatalf("expected debug for /api/tasks/recent, got %v", entries[0].Level)
	}
}

func TestPollAccessLogLevels(t *testing.T) {
	for _, path := range []string{"/api/task-center/summary", "/api/subtitle-jobs", "/api/ai/tag-organizations", "/api/dev/performance"} {
		for _, tc := range []struct {
			method string
			status int
			level  zapcore.Level
		}{
			{http.MethodGet, http.StatusOK, zap.DebugLevel},
			{http.MethodGet, http.StatusInternalServerError, zap.WarnLevel},
			{http.MethodPost, http.StatusOK, zap.InfoLevel},
		} {
			core, logs := observer.New(zap.DebugLevel)
			h := WithAccessLog(zap.New(core), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, path, nil))
			entries := logs.All()
			if len(entries) != 1 || entries[0].Level != tc.level {
				t.Errorf("%s %s %d: want one %s entry, got %v", tc.method, path, tc.status, tc.level, entries)
			}
		}
	}
}

func TestBusinessRequestCorrelation(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		logging.ForRequest(r.Context(), logger).Info("item.updated")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {})
	h := WithAccessLog(logger, withMovieFileSelection(mux))
	previous := ""
	for _, method := range []string{"GET", "PATCH"} {
		req := httptest.NewRequest(method, "/items/private?token=secret", nil)
		req.Header.Set("X-Request-ID", "client-input")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		id := w.Header().Get("X-Request-ID")
		if id == "" || id == "client-input" || id == previous {
			t.Fatalf("unexpected request ID %q", id)
		}
		previous = id
	}
	entries := logs.All()
	if len(entries) != 2 || entries[0].Message != "item.updated" || entries[1].ContextMap()["path"] != "/items/{id}" {
		t.Fatalf("unexpected logs %v", entries)
	}
	for _, entry := range entries {
		if entry.ContextMap()["requestId"] != previous {
			t.Fatalf("wrong request ID %v", entry)
		}
	}
}

func TestProgressFailuresKeepCodeWithoutPayload(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/playback/progress/{movieId}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("movieId") == "missing" {
			writeAppError(w, 404, "COMMON_NOT_FOUND", "private")
			return
		}
		w.WriteHeader(204)
	})
	h := WithAccessLog(zap.New(core), withMovieFileSelection(mux))
	for _, id := range []string{"ok", "missing"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/api/playback/progress/"+id, nil))
	}
	entries := logs.All()
	if len(entries) != 1 || entries[0].Level != zap.WarnLevel || entries[0].ContextMap()["errorCode"] != "COMMON_NOT_FOUND" || entries[0].ContextMap()["message"] != nil {
		t.Fatalf("logs: %v", entries)
	}
}
