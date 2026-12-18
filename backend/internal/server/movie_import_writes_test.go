package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/tasks"
)

type blockedChunk struct {
	entered chan struct{}
	release chan struct{}
	src     io.Reader
}

func (b *blockedChunk) Read(p []byte) (int, error) {
	if b.entered != nil {
		close(b.entered)
		b.entered = nil
		<-b.release
	}
	return b.src.Read(p)
}

func TestMovieImportParallelWrites(t *testing.T) {
	for _, action := range []string{"commit", "abort", "retry"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			store := newImportTestStore(t, t.TempDir())
			lib, err := store.AddLibraryPath(t.Context(), root, "movies")
			if err != nil {
				t.Fatal(err)
			}
			h := NewHandler(Deps{Store: store, Logger: zap.NewNop(), Tasks: tasks.NewManager(), DefaultImportLibraryPathCtl: &stubDefaultImportLibraryPathCtl{id: lib.ID}})
			routes := h.Routes()
			srv := httptest.NewServer(routes)
			defer srv.Close()
			u := createMovieImportUploadForTest(t, srv.URL, "TEST-100.mp4", 8)
			if u.MaxParallelChunks != 2 {
				t.Fatal(u)
			}
			base := "/api/import/movies/uploads/" + u.UploadID
			put := func(index, offset, size int, body io.Reader) *http.Request {
				r := httptest.NewRequest("PUT", base+"/files/"+u.Files[0].FileID+"/chunks/"+strconv.Itoa(index)+"?ack=minimal", body)
				r.Header.Set("X-Curated-Offset", strconv.Itoa(offset))
				if size > 0 {
					r.Header.Set("X-Curated-Chunk-Size", strconv.Itoa(size))
				}
				return r
			}
			serve := func(r *http.Request) <-chan int {
				ch := make(chan int, 1)
				go func() { w := httptest.NewRecorder(); routes.ServeHTTP(w, r); ch <- w.Code }()
				return ch
			}
			expect := func(result <-chan int, want int) {
				t.Helper()
				select {
				case got := <-result:
					if got != want {
						t.Fatalf("got %d want %d", got, want)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("handler blocked")
				}
			}
			entered, release := make(chan struct{}), make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			first := serve(put(0, 0, 4, &blockedChunk{entered, release, strings.NewReader("ABCD")}))
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("write not started")
			}
			expect(serve(put(1, 2, 4, strings.NewReader("xxxx"))), 409)
			expect(serve(put(1, 4, 4, strings.NewReader("EFGH"))), 204)
			expect(serve(put(2, 4, 0, strings.NewReader("xxxx"))), 409)
			status := getMovieImportUploadForTest(t, srv.URL, u.UploadID)
			if status.BytesReceived != 4 || len(status.Files[0].Chunks) != 1 || status.Files[0].Chunks[0].Index != 1 {
				t.Fatal(status)
			}
			h.importUploads.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
			if err := h.importUploads.runJanitor(t.Context()); err != nil {
				t.Fatal(err)
			}
			h.importUploads.now = time.Now
			req := httptest.NewRequest("POST", base+"/commit", nil)
			want := 202
			if action == "abort" {
				req = httptest.NewRequest("DELETE", base, nil)
				want = 204
			}
			if action == "retry" {
				req = put(0, 0, 4, strings.NewReader("xxxx"))
				want = 204
			}
			pending := serve(req)
			select {
			case code := <-pending:
				t.Fatalf("premature %s: %d", action, code)
			case <-time.After(20 * time.Millisecond):
			}
			close(release)
			expect(first, 204)
			expect(pending, want)
			if action == "retry" {
				commitMovieImportUploadForTest(t, srv.URL, u.UploadID)
			}
			data, err := os.ReadFile(filepath.Join(root, "TEST-100.mp4"))
			if action == "abort" {
				if !os.IsNotExist(err) {
					t.Fatal("abort published data")
				}
			} else if err != nil || string(data) != "ABCDEFGH" {
				t.Fatalf("file=%q err=%v", data, err)
			}
		})
	}
}

func TestMovieImportUnknownLengthReservation(t *testing.T) {
	s := movieImportUploadSession{}
	f := movieImportUploadFile{size: 12, chunks: map[int]movieImportUploadedChunk{1: {offset: 4, size: 4}}}
	key := chunkKey{"file", 0}
	if _, ok := s.reserveWrite(key, &f, 0, 5); ok {
		t.Fatal("overlapping upload accepted")
	}
	if n, ok := s.reserveWrite(key, &f, 0, 0); !ok || n != 4 {
		t.Fatalf("gap bound %d %t", n, ok)
	}
	s.finishWrite(key)
}
