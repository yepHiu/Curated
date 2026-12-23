package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
)

func TestPhotoThumbnailRevalidationAndImageCacheCleanup(t *testing.T) {
	root := t.TempDir()
	store := newImportTestStore(t, root)
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewRGBA(image.Rect(0, 0, 1200, 800))); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "photos.cbz")
	writeServerPhotoZip(t, archivePath, map[string]string{"001.png": source.String()})
	path, err := store.AddPhotoLibraryPath(context.Background(), root, "Photos")
	if err != nil {
		t.Fatal(err)
	}
	book, err := store.UpsertPhotoBook(context.Background(), storage.PhotoBookUpsert{LibraryPathID: path.ID, Location: archivePath, Title: "Photos", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ReplacePhotoPages(context.Background(), book.ID, []storage.PhotoPageInput{{Index: 0, EntryPath: "001.png", FileName: "001.png", ImageExt: ".png"}}); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{Cfg: config.Config{CacheDir: filepath.Join(root, "cache")}, Store: store, Logger: zap.NewNop(), Tasks: tasks.NewManager()})
	url := "http://127.0.0.1/api/library/photos/books/" + book.ID + "/pages/0/thumbnail"
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	imageConfig, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || imageConfig.Width != 420 {
		t.Fatalf("%+v %v", imageConfig, err)
	}
	request := httptest.NewRequest(http.MethodGet, url, nil)
	request.Header.Set("If-None-Match", w.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	h.Routes().ServeHTTP(cached, request)
	if cached.Code != http.StatusNotModified || cached.Body.Len() != 0 {
		t.Fatal("not revalidated")
	}
	comicRoot := t.TempDir()
	comic, sourcePath := indexComicFixture(t, store, comicRoot)
	thumb := httptest.NewRecorder()
	h.Routes().ServeHTTP(thumb, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/library/comics/books/"+comic.ID+"/pages/0/thumbnail", nil))
	if thumb.Code != http.StatusOK {
		t.Fatal(thumb.Body.String())
	}
	checkCache := func(method, action string, count int) {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1/api/library/images/cache/"+action, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		h.Routes().ServeHTTP(resp, req)
		var status contracts.ImageCacheStatusDTO
		if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &status) != nil ||
			status.Disk.EntryCount != count || status.Memory.EntryCount != count || status.Memory.MaxBytes != 32<<20 ||
			(status.Memory.UsedBytes > 0) != (count > 0) || (status.Disk.UsedBytes > 0) != (count > 0) {
			t.Fatalf("image cache %s: %d %s", action, resp.Code, resp.Body.String())
		}
	}
	checkCache(http.MethodGet, "status", 1)
	checkCache(http.MethodPost, "cleanup", 0)
	checkCache(http.MethodGet, "status", 0)
	if _, err := os.Stat(sourcePath); err != nil {
		t.Fatal(err)
	}
	original := httptest.NewRecorder()
	h.Routes().ServeHTTP(original, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/library/photos/books/"+book.ID+"/pages/0/image", nil))
	if !bytes.Equal(original.Body.Bytes(), source.Bytes()) {
		t.Fatal("original modified")
	}
	legacy := NewHandler(Deps{Cfg: config.Config{PhotoLibraryEnabled: false}, Store: store, Logger: zap.NewNop(), Tasks: tasks.NewManager()})
	revalidated := httptest.NewRecorder()
	legacy.Routes().ServeHTTP(revalidated, request)
	if revalidated.Code != http.StatusNotModified {
		t.Fatal("legacy flag blocked cached preview")
	}
}
