//go:build metadata_lab && no_scraper && !release

package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMetadataLab 验证本机表单、模板转义、令牌隔离、来源撤销和 Server 锁。
func TestMetadataLab(t *testing.T) {
	// 仅模拟上游返回，不读取实际媒体文件。
	upstream := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lab-private" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/3/search/tv":
			fmt.Fprint(w, `{"results":[{"id":77,"name":"<script>test</script>"}]}`)
		case "/3/tv/77":
			fmt.Fprint(w, `{"id":77,"name":"Test Title"}`)
		case "/3/tv/77/season/1/episode/2":
			fmt.Fprint(w, `{"id":99,"name":"Test Episode","season_number":1,"episode_number":2}`)
		default:
			t.Error("unexpected lookup", r.URL.Path)
		}
	}
	remote := httptest.NewServer(http.HandlerFunc(upstream))
	defer remote.Close()
	dir := t.TempDir()
	t.Setenv("CURATED_CATALOG_DIR", dir)
	t.Setenv("CURATED_CATALOG_DEMO_TOKEN", "lab-private")
	data, err := os.ReadFile("../../../examples/metadata/tmdb_tv.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "tv.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "connections.json")
	if err = os.WriteFile(file, []byte(fmt.Sprintf(`[{"name":"TV","id":"demo","profile":"tv","origin":%q}]`, remote.URL)), 0600); err != nil {
		t.Fatal(err)
	}
	srv, store := newAuthTestServer(t)
	// 通过完整的本机路由和鉴权中间件发起请求。
	request := func(action, origin string, forward bool, want int) string {
		t.Helper()
		form := url.Values{"action": {action}, "service": {"demo"}, "keyword": {"Title"}, "id": {"77"}, "season": {"1"}, "episode": {"2"}}
		req, e := http.NewRequest("POST", srv.URL+labPath, strings.NewReader(form.Encode()))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if forward {
			req.Header.Set("Forwarded", "for=proxy")
		}
		res, e := srv.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		raw, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != want || strings.Contains(string(raw), "lab-private") || strings.Contains(string(raw), remote.URL) {
			t.Fatalf("unexpected status %d or exposed config", res.StatusCode)
		}
		return string(raw)
	}
	request("search", srv.URL, true, 403)
	request("search", "http://localhost:3333", false, 403)
	for action, expected := range map[string]string{"search": "&lt;script&gt;test&lt;/script&gt;", "details": "Test Title", "episode": "Test Episode"} {
		if !strings.Contains(request(action, srv.URL, false, 200), expected) {
			t.Fatal(action)
		}
	}
	if err = os.WriteFile(file, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request("details", srv.URL, false, 200), "尚未启用") {
		t.Fatal("stale source still active")
	}
	if err = store.SetAppPIN(context.Background(), "123456"); err != nil {
		t.Fatal(err)
	}
	request("search", srv.URL, false, 423)
}
