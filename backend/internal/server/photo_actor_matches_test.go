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
}
