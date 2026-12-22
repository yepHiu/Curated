package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
	"go.uber.org/zap"
)

type recordingLocalPlayer struct {
	path     string
	position float64
}

func (p *recordingLocalPlayer) Enabled() bool { return true }
func (p *recordingLocalPlayer) Launch(_ context.Context, path string, pos float64, _ string) error {
	p.path = path
	p.position = pos
	return nil
}
func TestLocalLibrariesEndToEnd(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	shared := tasks.NewManager()
	player := &recordingLocalPlayer{}
	h := NewHandler(Deps{LocalPlayer: player, Store: store, Tasks: shared, Logger: zap.NewNop()})
	routes := h.Routes()
	request := func(method, path string, body any, code int) []byte {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://127.0.0.1:8081/api/"+path, bytes.NewReader(data))
		r.RemoteAddr = "127.0.0.1:4123"
		if code == 403 {
			r.RemoteAddr = "192.168.1.25:4123"
		}
		r.Header.Set("Content-Type", "application/json")
		if code == 206 {
			r.Header.Set("Range", "bytes=0-2")
		}
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const base = "local-libraries"
	request("GET", base, nil, 403)
	makeLib := func(profile string, roots ...string) string {
		t.Helper()
		var result struct{ ID string }
		body := contracts.LocalLibraryInput{Name: profile, Roots: roots, Profile: profile, AutoScan: profile == "title-year"}
		if err := json.Unmarshal(request("POST", base, body, 201), &result); err != nil {
			t.Fatal(err)
		}
		return result.ID
	}
	rootA, rootB, extra := t.TempDir(), t.TempDir(), t.TempDir()
	a, b := makeLib("title-year", rootA, extra), makeLib("filename", rootB)
	film := "Same (2021).mp4"
	for root, content := range map[string]string{rootA: "one media", rootB: "two media"} {
		if err := os.WriteFile(filepath.Join(root, film), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	libs, _ := store.LocalLibraries(ctx)
	watchRoots, err := h.localMedia.ListLibraryPathStrings(ctx)
	if err != nil || len(watchRoots) != 2 {
		t.Fatal(watchRoots, err)
	}
	h.localMedia.EnqueueLibraryWatchScanRoots(watchRoots)
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		_, count, err := store.LocalMovies(ctx, a, "", 10, 0)
		if err == nil && count == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("watch did not index", err)
		}
	}
	if _, n, err := store.LocalMovies(ctx, b, "", 10, 0); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	scan := func(id string) {
		t.Helper()
		var task contracts.TaskDTO
		prefix := base + "/" + id
		json.Unmarshal(request("POST", prefix+"/scan", nil, 202), &task)
		if _, ok := shared.Get(task.TaskID); ok {
			t.Fatal("private task exposed")
		}
		if id == a {
			request("GET", base+"/"+b+"/tasks/"+task.TaskID, nil, 404)
		}
		for end := time.Now().Add(4 * time.Second); ; time.Sleep(time.Millisecond * 5) {
			json.Unmarshal(request("GET", prefix+"/tasks/"+task.TaskID, nil, 200), &task)
			if task.Status == contracts.TaskCompleted {
				break
			}
			if task.Status == contracts.TaskFailed || time.Now().After(end) {
				t.Fatal(task)
			}
		}
	}
	scan(a)
	scan(b)
	get := func(id string) contracts.LocalMovie {
		t.Helper()
		var out struct {
			Items []contracts.LocalMovie
			Total int
		}
		json.Unmarshal(request("GET", base+"/"+id+"/movies?q=same&limit=1", nil, 200), &out)
		if out.Total != 1 || len(out.Items) != 1 {
			t.Fatal(out)
		}
		return out.Items[0]
	}
	x, y := get(a), get(b)
	if x.ID == y.ID || x.Year != 2021 || x.Title != "Same" || y.Title != "Same (2021)" || y.Year != 0 {
		t.Fatal(x, y)
	}
	request("GET", "library-views", nil, 403)
	var catalog contracts.LibraryViewCatalog
	if err := json.Unmarshal(request("GET", "library-views", nil, 200), &catalog); err != nil {
		t.Fatal(err)
	}
	var input contracts.LibraryViewInput
	input.Name = "Weekend"
	for _, p := range catalog.Paths {
		if p.Owner == b {
			input.Sources = []string{p.Key}
		}
	}
	request("POST", "library-views", input, 403)
	var saved struct{ ID string }
	if err := json.Unmarshal(request("POST", "library-views", input, 201), &saved); err != nil {
		t.Fatal(err)
	}
	request("POST", "library-views", input, 409)
	var scoped struct {
		Total int
		Items []contracts.LocalMovie
	}
	if err := json.Unmarshal(request("GET", base+"/movies?limit=1&viewId="+saved.ID, nil, 200), &scoped); err != nil || scoped.Total != 1 || len(scoped.Items) != 1 || scoped.Items[0].ID != y.ID {
		t.Fatal(scoped, err)
	}
	input.Name = "Renamed"
	request("PUT", "library-views/"+saved.ID, input, 200)
	request("DELETE", "library-views/"+saved.ID, nil, 204)
	request("DELETE", "library-views/all", nil, 404)
	path := base + "/" + a + "/movies/" + x.ID
	other := base + "/" + b + "/movies/" + x.ID
	relink := contracts.LocalRelinkRequest{Path: filepath.Join(rootA, film)}
	request("POST", path+"/relink", relink, 403)
	request("POST", other+"/relink", relink, 404)
	request("POST", path+"/relink", contracts.LocalRelinkRequest{Path: filepath.Join(rootB, film)}, 400)
	request("POST", path+"/wikidata", contracts.LocalWikidataRequest{EntityID: "Q42", Language: "en"}, 403)
	request("DELETE", path+"/wikidata", nil, 403)
	request("POST", other+"/wikidata", contracts.LocalWikidataRequest{}, 404)
	request("GET", path+"/sequence", nil, 403)
	request("GET", other+"/sequence", nil, 404)
	request("GET", path+"/sequence", nil, 200)
	request("GET", path+"/stream", nil, 403)
	request("GET", other+"/stream", nil, 404)
	request("GET", other, nil, 404)
	request("PATCH", other, map[string]any{"isFavorite": true}, 404)
	if data := request("GET", path+"/stream", nil, 206); string(data) != "one" {
		t.Fatal(string(data))
	}
	request("GET", "library/movies/"+x.ID, nil, 404)
	if page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{}); err != nil || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
	request("PATCH", path, map[string]any{"title": "Same edit", "userRating": 4.5, "isFavorite": true, "positionSec": 42, "durationSec": 300}, 200)
	scan(a)
	confirm := map[string]bool{"confirm": true}
	request("POST", path+"/native-play", confirm, 403)
	request("POST", other+"/native-play", confirm, 404)
	request("POST", path+"/native-play", map[string]any{"confirm": true, "path": film}, 400)
	request("POST", path+"/native-play", map[string]bool{}, 400)
	if player.path != "" {
		t.Fatal("unexpected native playback")
	}
	request("POST", path+"/native-play", confirm, 204)
	want, err := filepath.EvalSymlinks(filepath.Join(rootA, film))
	if err != nil || player.path != want || player.position != 42 {
		t.Fatal(player, err)
	}
	after := get(a)
	if after.ID != x.ID || after.Title != "Same edit" || after.Rating != 4.5 || !after.Favorite || after.Position != 42 || get(b).Favorite {
		t.Fatal(after)
	}
	request("GET", base+"/movies", nil, 403)
	request("GET", base+"/movies?view=invalid", nil, 400)
	request("GET", base+"/missing/movies", nil, 404)
	for endpoint, want := range map[string]int{"/movies?q=Same": 2, "/movies?view=favorites": 1, "/movies?view=continue": 1, "/" + b + "/movies?view=continue": 0, "/" + b + "/movies?view=favorites": 0, "/movies?q=missing": 0} {
		var page struct {
			Items []contracts.LocalMovie
			Total int
		}
		if err := json.Unmarshal(request("GET", base+endpoint, nil, 200), &page); err != nil || page.Total != want || len(page.Items) != want {
			t.Fatal(endpoint, page, err)
		}
		if want == 1 && (page.Items[0].LibraryID != a || page.Items[0].ID != x.ID) {
			t.Fatal(endpoint, page)
		}
		if want == 2 && page.Items[0].LibraryID == page.Items[1].LibraryID {
			t.Fatal(endpoint, page)
		}
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	poster, sub := filepath.Join(rootA, "Same (2021).png"), filepath.Join(rootA, "Same (2021).srt")
	write := func(path string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(poster, imageData.Bytes())
	write(sub, []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"))
	scan(a)
	for _, suffix := range []string{"/poster", "/subtitle", "/subtitles"} {
		request("GET", path+suffix, nil, 404)
		request("GET", path+suffix, nil, 403)
	}
	grant := contracts.LocalLibraryInput{Name: "title-year", Roots: []string{rootA, extra}, Profile: "title-year", ReadSidecars: true}
	request("PUT", base+"/"+a, grant, 200)
	scan(a)
	if item := get(a); !item.HasPoster || !item.HasSubtitle || item.HasNFO {
		t.Fatal(item)
	}
	if !bytes.Equal(request("GET", path+"/poster", nil, 200), imageData.Bytes()) || !bytes.Contains(request("GET", path+"/subtitle", nil, 200), []byte("Hello")) {
		t.Fatal("incorrect sidecar")
	}
	for _, suffix := range []string{"/poster", "/subtitle", "/subtitles"} {
		request("GET", other+suffix, nil, 404)
	}
	fr := filepath.Join(rootA, "Same (2021).fr.vtt")
	write(fr, []byte("WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nBonjour"))
	if !bytes.Contains(request("GET", path+"/subtitles", nil, 200), []byte(`"language":"fr"`)) {
		t.Fatal("missing French track")
	}
	if err := os.Remove(fr); err != nil {
		t.Fatal(err)
	}
	write(poster, []byte("not an image"))
	write(sub, make([]byte, 2<<20+1))
	request("GET", path+"/poster", nil, 404)
	request("GET", path+"/subtitle", nil, 404)
	if err := os.Remove(poster); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(rootA, "other.png"), imageData.Bytes())
	if os.Symlink("other.png", poster) == nil {
		request("GET", path+"/poster", nil, 404)
	}
	write(sub, []byte("1\n00:00:00,000 --> 00:00:01,000\nRestored\n"))
	request("GET", path+"/subtitle", nil, 200)
	grant.ReadSidecars = false
	request("PUT", base+"/"+a, grant, 200)
	request("GET", path+"/subtitle", nil, 404)
	if item := get(a); item.HasPoster || item.HasSubtitle || item.Position != 42 {
		t.Fatal(item)
	}
	request("DELETE", base+"/"+a, nil, 409)
	request("PUT", base+"/"+a, contracts.LocalLibraryInput{Name: "Moved", Roots: []string{extra}, Profile: "filename"}, 409)
	for _, lib := range libs {
		if lib.ID == a {
			request("PUT", base+"/"+a, lib.LocalLibraryInput, 200)
			if err := store.IndexLocalMovies(ctx, lib, nil); err == nil {
				t.Fatal("stale scan accepted")
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(rootA, film))
	if err != nil || string(data) != "one media" {
		t.Fatal(err)
	}
	moved := filepath.Join(extra, "Holiday (2022).mp4")
	if err := os.Rename(filepath.Join(rootA, film), moved); err != nil {
		t.Fatal(err)
	}
	scan(a)
	if item := get(a); item.ID != x.ID || item.Year != 2022 || item.Position != 42 || item.Duration != 300 || item.Title != "Same edit" || !item.Favorite || item.Rating != 4.5 {
		t.Fatal(item)
	}
	if data := request("GET", path+"/stream", nil, 206); string(data) != "one" {
		t.Fatal(string(data))
	}
	if err := os.Rename(moved, filepath.Join(rootA, "unavailable")); err != nil {
		t.Fatal(err)
	}
	scan(a)
	if get(a).Position != 42 {
		t.Fatal("offline progress lost")
	}
	request("GET", path+"/stream", nil, 404)
	if os.Symlink(filepath.Join(rootB, film), moved) == nil {
		request("GET", path+"/stream", nil, 404)
	}
}
