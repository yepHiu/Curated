package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/tasks"
)

type importBatchRecorder struct{ calls []contracts.ImportScan }

func (*importBatchRecorder) TrackImportFile(string, string) func(bool) { return func(bool) {} }
func (rec *importBatchRecorder) StartImportScan(ctx context.Context, b contracts.ImportScan) (contracts.TaskDTO, error) {
	rec.calls = append(rec.calls, b)
	return contracts.TaskDTO{TaskID: "child"}, ctx.Err()
}

func TestImportScanAfterMultipartInterruption(t *testing.T) {
	for _, media := range []string{"movies", "comics", "photos"} {
		t.Run(media, func(t *testing.T) {
			store := newImportTestStore(t, t.TempDir())
			root := t.TempDir()
			rec := &importBatchRecorder{}
			deps := Deps{RuntimeContext: t.Context(), Tasks: tasks.NewManager(), Store: store, Logger: zap.NewNop(), ImportScanner: rec}
			name := "book.cbz"
			switch media {
			case "movies":
				p, err := store.AddLibraryPath(t.Context(), root, media)
				if err != nil {
					t.Fatal(err)
				}
				deps.DefaultImportLibraryPathCtl = &stubDefaultImportLibraryPathCtl{id: p.ID}
				name = "ABC-123.mp4"
			case "comics":
				p, err := store.AddComicLibraryPath(t.Context(), root, media)
				if err != nil {
					t.Fatal(err)
				}
				deps.ComicSettingsCtl = &stubComicSettingsCtl{enabled: true, defaultPathID: p.ID}
			case "photos":
				p, err := store.AddPhotoLibraryPath(t.Context(), root, media)
				if err != nil {
					t.Fatal(err)
				}
				deps.PhotoSettingsCtl = &stubPhotoSettingsCtl{enabled: true, defaultPathID: p.ID}
			}
			body := "--cut\r\nContent-Disposition: form-data; name=\"files\"; filename=\"" + name + "\"\r\n\r\ndata\r\n--cut\r\nbroken header\r\n\r\n"
			req := httptest.NewRequest("POST", "/api/import/"+media, strings.NewReader(body))
			req.Header.Set("Content-Type", "multipart/form-data; boundary=cut")
			w := httptest.NewRecorder()
			NewHandler(deps).Routes().ServeHTTP(w, req)
			var task contracts.TaskDTO
			if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil || w.Code != 202 || task.Status != contracts.TaskPartialFailed || task.Metadata["scanTaskId"] != "child" || task.ErrorCode != contracts.ErrorCodeImportSourceUnavailable {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			if len(rec.calls) != 1 || len(rec.calls[0].Files) != 1 || rec.calls[0].Files[0] != filepath.Join(root, name) {
				t.Fatal(rec.calls)
			}
		})
	}
}
