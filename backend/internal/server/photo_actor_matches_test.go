package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
)

// TestPhotoActorMatchesAfterConfirmation 验证标题命中不产生联系，确认模特后详情与修改响应均能导航到对应演员。
func TestPhotoActorMatchesAfterConfirmation(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	s := newImportTestStore(t, root)
	scan, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "test", Path: filepath.Join(root, "MOV-1.mp4"), FileName: "MOV-1.mp4", Number: "MOV-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveMovieMetadata(ctx, scraper.Metadata{MovieID: scan.MovieID, Number: "MOV-1", Title: "Movie", Actors: []string{"Summer Lake"}}); err != nil {
		t.Fatal(err)
	}
	b, err := s.UpsertPhotoBook(ctx, storage.PhotoBookUpsert{Location: filepath.Join(root, "demo.cbz"), Title: "Summer Lake 写真集「海」"})
	if err != nil {
		t.Fatal(err)
	}
	router := NewHandler(Deps{Cfg: config.Config{PhotoLibraryEnabled: true}, Store: s, Logger: zap.NewNop(), Tasks: tasks.NewManager()}).Routes()
	path := "/api/library/photos/" + b.ID
	// 用三种实际详情响应检查派生字段，确保写入后不会丢掉导航。
	read := func(method, url, body string) contracts.PhotoBookDetailDTO {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
		var d contracts.PhotoBookDetailDTO
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &d) != nil {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		return d
	}
	if d := read(http.MethodGet, path, ""); len(d.ModelActorMatches) != 0 {
		t.Fatal("unconfirmed credit matched")
	}
	before, _ := json.Marshal(contracts.BookMetadataState{Title: b.Title, OriginalTitle: b.OriginalTitle, SourceFileName: b.SourceFileName})
	m := contracts.BookMetadata{CleanTitle: "海", TranslatedTitle: "海", Models: []contracts.BookCredit{{Name: "Summer Lake", Evidence: "Summer Lake 写真集"}}}
	if _, err = s.ApplyBookMetadata(ctx, "photo", b.ID, m, string(before)); err != nil {
		t.Fatal(err)
	}
	for _, d := range []contracts.PhotoBookDetailDTO{read(http.MethodGet, path, ""), read(http.MethodPatch, path, `{"title":"海边"}`), read(http.MethodPatch, "/api/library/photos/books/"+b.ID+"/tags", `{"tags":["海"]}`)} {
		if d.ModelActorMatches["Summer Lake"] != "Summer Lake" {
			t.Fatalf("missing actor link: %+v", d)
		}
	}

	request := func(method, url, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+url, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:8000"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const api = "/api/library/actors/curation"
	const add = `{"name":"Summer Lake","head":0,"tags":["blue","green"]}`
	request("PATCH", api, add, 200)
	request("PATCH", api, add, 409)
	var filtered contracts.ListActorsResponse
	if err = json.Unmarshal(request("GET", "/api/library/actors?actorTag=blue&actorTag=green", "", 200), &filtered); err != nil || filtered.Total != 1 {
		t.Fatal(filtered, err)
	}
	request("GET", "/api/library/actors/tags", "", 200)
	var history contracts.CurationHistory
	if err = json.Unmarshal(request("GET", api+"?photoId="+b.ID+"&model=Summer+Lake", "", 200), &history); err != nil || history.Current.ActorID != filtered.Actors[0].ActorID || len(history.Changes) != 1 {
		t.Fatal(history, err)
	}
	var list contracts.PhotoBooksPageDTO
	query := "/api/library/photos?actorId=" + history.Current.ActorID
	if err = json.Unmarshal(request("GET", query, "", 200), &list); err != nil || list.Total != 1 {
		t.Fatal(list, err)
	}
	edit := contracts.CurationEdit{CurationSubject: contracts.CurationSubject{PhotoID: b.ID, Model: "Summer Lake"}, Head: &history.Head, RestoreID: history.Head, Side: "before"}
	body, _ := json.Marshal(edit)
	request("PATCH", api, string(body), 200)
	request("POST", "/api/library/photos/link-models", "{}", 200)
	if err = json.Unmarshal(request("GET", query, "", 200), &list); err != nil || list.Total != 0 {
		t.Fatal(list, err)
	}
	if d := read("GET", path, ""); len(d.ModelActorMatches) != 0 || len(d.Metadata.Models) != 1 {
		t.Fatal(d)
	}
	remote := httptest.NewRecorder()
	router.ServeHTTP(remote, httptest.NewRequest("POST", "/api/library/photos/link-models", nil))
	if remote.Code != http.StatusForbidden {
		t.Fatal(remote.Code)
	}
}
