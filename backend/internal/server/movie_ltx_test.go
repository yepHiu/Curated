package server

import (
	"context"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestLTXHTTP 真实路由下检查请求格式、归属、手动标记和列表筛选。
func TestLTXHTTP(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := storage.NewSQLiteStore(filepath.Join(root, "http.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	out, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "DEMO-123", Path: filepath.Join(root, "DEMO-123.mp4")})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.GetMovieDetail(ctx, out.MovieID)
	if err != nil || len(d.Files) != 1 {
		t.Fatal(d, err)
	}
	h := NewHandler(Deps{Store: s, Tasks: tasks.NewManager(), Logger: zap.NewNop()}).Routes()
	path := "/api/library/movies/" + d.ID + "/files/" + d.Files[0].ID + "/ltx"
	for _, tt := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"PUT", path, `{}`, 400, ""}, {"PUT", path, `{"manual":true,"ltxAuto":true}`, 400, ""},
		{"PUT", strings.Replace(path, "/"+d.ID+"/", "/wrong/", 1), `{"manual":true}`, 404, ""},
		{"PUT", path, `{"manual":true}`, 200, `"hasLtx":true`}, {"GET", "/api/library/movies?ltxOnly=1", "", 200, `"total":1`},
		{"PUT", path, `{"manual":false}`, 200, `"hasLtx":false`}, {"GET", "/api/library/movies?ltxOnly=true", "", 200, `"total":0`}, {"GET", "/api/library/movies?ltxOnly=invalid", "", 400, ""},
	} {
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest(tt.method, tt.url, strings.NewReader(tt.body)))
		if res.Code != tt.status || !strings.Contains(res.Body.String(), tt.want) {
			t.Fatalf("%s %d %s", tt.url, res.Code, res.Body.String())
		}
	}
}
