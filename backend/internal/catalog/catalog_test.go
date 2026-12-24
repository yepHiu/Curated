package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// examples 读取交付用的真实描述文件，仅把目标替换为内存测试服务。
func examples(t *testing.T, server string) map[string]*Service {
	t.Helper()
	for _, id := range []string{"TMDB_TV", "TMDB_MOVIE", "BANGUMI", "BANGUMI_LEGACY"} {
		t.Setenv("CURATED_CATALOG_"+id+"_TOKEN", "test-token")
	}
	dir, err := filepath.Abs("../../../examples/metadata")
	if err != nil {
		t.Fatal(err)
	}
	svcs, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]*Service{}
	for _, s := range svcs {
		s.Binding.Origin = server
		s.Binding.ImageOrigin = server
		result[s.Binding.ID] = s
	}
	return result
}

// TestCatalogProfiles 核对实际方法、参数、安全头、异构字段、同名候选和季集定位。
func TestCatalogProfiles(t *testing.T) {
	ctx := context.Background()
	// 三类来源都使用同一客户端，只有声明文件和响应形状不同。
	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/t/p/w342/poster.png" || r.URL.Path == "/images/cover.png" {
			if r.Header.Get("Authorization") != "" {
				t.Error("sent API token to image host")
			}
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 3, 4)))
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing bearer")
		}
		if r.URL.Path != "/v0/search/subjects" && r.Method != "GET" {
			t.Error("method")
		}
		switch r.URL.Path {
		case "/3/search/movie":
			if q.Get("query") != "A & B + C" || q.Get("language") != "zh-CN" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"results":[{"id":42,"title":"Twin"},{"id":43,"title":"Twin"}]}`)
		case "/3/movie/42":
			fmt.Fprint(w, `{"id":42,"title":"Twin","genres":[{"name":"Drama"}],"credits":{"cast":[{"name":"A"}]},"poster_path":"/poster.png"}`)
		case "/3/search/tv":
			fmt.Fprint(w, `{"results":[{"id":42,"name":"Series"}]}`)
		case "/3/tv/42":
			fmt.Fprint(w, `{"id":42,"name":"Series","first_air_date":"2020-05-01"}`)
		case "/3/tv/42/season/2/episode/3":
			fmt.Fprint(w, `{"id":100,"name":"Part III","season_number":2,"episode_number":3}`)
		case "/v0/search/subjects":
			var body struct {
				Keyword string
				Filter  struct{ Type []int }
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Keyword != "示例" || len(body.Filter.Type) != 1 || body.Filter.Type[0] != 2 {
				t.Error("invalid search")
			}
			fmt.Fprint(w, `{"data":[{"type":2,"id":11,"name_cn":"","name":"Example"}]}`)
		case "/v0/subjects/11":
			fmt.Fprint(w, `{"type":2,"id":11,"name_cn":"示例","name":"Example","rating":{"score":8.5},"meta_tags":["动画"],"images":{"medium":"/images/cover.png"}}`)
		case "/subject/11/ep", "/subject/12/ep":
			fmt.Fprint(w, `{"id":11,"eps":[{"type":1,"id":99,"sort":2,"name":"SP"},{"type":0,"id":77,"sort":2,"name":"Part II"}]}`)
		case "/v0/episodes":
			if q.Get("subject_id") != "11" || q.Get("type") != "0" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"data":[{"type":1,"id":50,"ep":2,"name":"special"},{"type":0,"id":51,"name":"First","ep":1,"sort":13},{"type":0,"id":52,"name_cn":"续集","ep":2,"sort":14}]}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()
	services := examples(t, server.URL)
	m, tv, a := services["tmdb_movie"], services["tmdb_tv"], services["bangumi"]
	if items, e := m.Search(ctx, "A & B + C"); e != nil || len(items) != 2 || items[1].ID != "43" {
		t.Fatal(items, e)
	}
	movie, e := m.Details(ctx, "42")
	if e != nil || len(movie.People) != 1 || movie.People[0] != "A" || movie.Tags[0] != "Drama" {
		t.Fatal(movie, e)
	}
	if items, e := tv.Search(ctx, "Series"); e != nil || len(items) != 1 || items[0].Title != "Series" {
		t.Fatal(items, e)
	}
	if v, e := tv.Details(ctx, "42"); e != nil || v.Date != "2020-05-01" {
		t.Fatal(v, e)
	}
	if v, e := tv.Episode(ctx, "42", 2, 3); e != nil || v.ID != "100" || v.Title != "Part III" {
		t.Fatal(v, e)
	}
	if items, e := a.Search(ctx, "示例"); e != nil || len(items) != 1 || items[0].Title != "Example" {
		t.Fatal(items, e)
	}
	anime, e := a.Details(ctx, "11")
	if e != nil || anime.Rating != "8.5" || anime.Title != "示例" {
		t.Fatal(anime, e)
	}
	if v, e := a.Episode(ctx, "11", 0, 2); e != nil || v.ID != "52" || v.Title != "续集" {
		t.Fatal(v, e)
	}
	if _, e := a.Episode(ctx, "11", 0, 14); e != ErrNotFound {
		t.Fatal(e)
	}
	legacy := services["bangumi_legacy"]
	if v, e := legacy.Episode(ctx, "11", 0, 2); e != nil || v.ID != "77" {
		t.Fatal(v, e)
	}
	if _, e := legacy.Episode(ctx, "12", 0, 2); e != ErrMismatch {
		t.Fatal(e)
	}
	for service, item := range map[*Service]Item{m: movie, a: anime} {
		if body, e := service.Poster(ctx, item); e != nil || !bytes.HasPrefix(body, []byte{137, 80, 78, 71}) {
			t.Fatal(e)
		}
	}
}

// TestLookupBoundaries 拒绝错配结果、越界输入与跨来源跳转，响应和错误均有限制。
func TestLookupBoundaries(t *testing.T) {
	// 根据固定测试 ID 生成独立失败场景。
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/3/movie/1":
			fmt.Fprint(w, `{"id":2,"title":"wrong"}`)
		case "/3/movie/2":
			http.Redirect(w, r, "/unexpected", 302)
		case "/3/movie/3":
			w.WriteHeader(401)
			fmt.Fprint(w, "sensitive details")
		case "/3/movie/4":
			w.WriteHeader(429)
		case "/3/movie/5":
			fmt.Fprint(w, strings.Repeat(" ", 4<<20)+"{}")
		case "/3/movie/6":
			fmt.Fprint(w, `{"title":"missing id"}`)
		case "/3/tv/42/season/0/episode/1":
			fmt.Fprint(w, `{"id":11,"name":"wrong season","season_number":1,"episode_number":1}`)
		case "/v0/episodes":
			fmt.Fprint(w, `{"data":[{"type":0,"id":1,"ep":2,"name":"A"},{"type":0,"id":2,"ep":2,"name":"B"}]}`)
		default:
			t.Errorf("unexpected HTTP request %s", r.URL.Path)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()
	services := examples(t, server.URL)
	s := services["tmdb_movie"]
	ctx := context.Background()
	for id, want := range map[string]error{"1": ErrMismatch, "2": ErrOffline, "3": ErrAuth, "4": ErrLimit, "5": ErrResponse, "6": ErrResponse, "../x": ErrInput, "%2f": ErrInput} {
		if _, e := s.Details(ctx, id); e != want {
			t.Errorf("id %s: %v", id, e)
		}
	}
	for _, q := range []string{"", "https://example.invalid/", "/path/movie", "C:\\movie"} {
		if _, e := s.Search(ctx, q); e != ErrInput {
			t.Error(e)
		}
	}
	if _, e := services["tmdb_tv"].Episode(ctx, "42", 0, 1); e != ErrMismatch {
		t.Fatal(e)
	}
	if _, e := services["bangumi"].Episode(ctx, "11", 0, 2); e != ErrMismatch {
		t.Fatal(e)
	}
	if _, e := s.Poster(ctx, Item{image: "https://other.invalid/pic.jpg"}); e != ErrResponse {
		t.Error(e)
	}
	s.token = ""
	if _, e := s.Search(ctx, "A"); e != ErrToken {
		t.Error(e)
	}
}

// TestRejectProfiles 拒绝不受支持的版本、未知字段和携带任意目的地的路径。
func TestRejectProfiles(t *testing.T) {
	dir := t.TempDir()
	b := `[{"id":"demo","profile":"demo","name":"demo","origin":"https://example.invalid"}]`
	if err := os.WriteFile(filepath.Join(dir, "connections.json"), []byte(b), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("../../../examples/metadata/tmdb_movie.json")
	if err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{`"version": 1`: `"version": 2`, `"version": 1` + ",": `"script": "no", "version": 1,`, "/3/search/movie": "//other.invalid/x", "/3/movie/{id}": "/../{id}"} {
		if err = os.WriteFile(filepath.Join(dir, "demo.json"), bytes.Replace(src, []byte(from), []byte(to), 1), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = Load(dir); err == nil {
			t.Fatal(to)
		}
	}
}
