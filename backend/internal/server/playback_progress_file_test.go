package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
)

// putProgress 向进度接口提交一次保存，便于断言分片归属。
func putProgress(t *testing.T, serverURL, movieID, query, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPut, serverURL+"/api/playback/progress/"+movieID+query, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response
}

// TestPutPlaybackProgressUsesRequestedFile 确认正文或查询中的 fileId 写入对应分片，而不是当前选中片。
func TestPutPlaybackProgressUsesRequestedFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(root, "progress.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddLibraryPath(ctx, root, "Fixture"); err != nil {
		t.Fatal(err)
	}
	var movieID string
	for _, name := range []string{"ABC-123-CD1.mp4", "ABC-123-CD2.mp4"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
		row, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "ABC-123", Path: path})
		if err != nil {
			t.Fatal(err)
		}
		movieID = row.MovieID
	}
	otherPath := filepath.Join(root, "DEF-123.mp4")
	if err := os.WriteFile(otherPath, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	other, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "DEF-123", Path: otherPath})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := store.GetMovieDetail(ctx, movieID)
	if err != nil || len(detail.Files) != 2 {
		t.Fatalf("files=%v err=%v", detail.Files, err)
	}
	first, second := detail.Files[0].ID, detail.Files[1].ID
	otherDetail, err := store.GetMovieDetail(ctx, other.MovieID)
	if err != nil || len(otherDetail.Files) != 1 {
		t.Fatal(err)
	}
	if err := store.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, first), movieID, 11, 100); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Deps{Cfg: config.Config{}, Store: store, Tasks: tasks.NewManager(), Logger: zap.NewNop()})
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	response := putProgress(t, server.URL, movieID, "", `{"fileId":"`+second+`","positionSec":22,"durationSec":200}`)
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("body file status=%d", response.StatusCode)
	}
	secondRow, err := store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, second), movieID)
	if err != nil || secondRow == nil || secondRow.PositionSec != 22 || secondRow.FileID != second {
		t.Fatalf("second=%v err=%v", secondRow, err)
	}
	firstRow, err := store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, first), movieID)
	if err != nil || firstRow == nil || firstRow.PositionSec != 11 {
		t.Fatalf("first overwritten=%v err=%v", firstRow, err)
	}

	response = putProgress(t, server.URL, movieID, "?fileId="+url.QueryEscape(first), `{"fileId":"`+second+`","positionSec":33,"durationSec":300}`)
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("query file status=%d", response.StatusCode)
	}
	firstRow, err = store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, first), movieID)
	if err != nil || firstRow == nil || firstRow.PositionSec != 33 {
		t.Fatalf("query did not win=%v err=%v", firstRow, err)
	}
	secondRow, err = store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, second), movieID)
	if err != nil || secondRow == nil || secondRow.PositionSec != 22 {
		t.Fatalf("query overwrote body target=%v err=%v", secondRow, err)
	}

	response = putProgress(t, server.URL, movieID, "", `{"positionSec":44,"durationSec":400}`)
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("fallback status=%d", response.StatusCode)
	}
	latest, err := store.GetPlaybackProgress(ctx, movieID)
	if err != nil || latest == nil || latest.FileID != first || latest.PositionSec != 44 {
		t.Fatalf("fallback=%v err=%v", latest, err)
	}

	response = putProgress(t, server.URL, movieID, "", `{"fileId":"`+otherDetail.Files[0].ID+`","positionSec":9,"durationSec":90}`)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("foreign file status=%d", response.StatusCode)
	}
	response = putProgress(t, server.URL, movieID, "", `{"fileId":"`+strings.Repeat("x", 129)+`","positionSec":1,"durationSec":2}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("long fileId status=%d", response.StatusCode)
	}
}
