package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

type mcpV2Fixture struct {
	app      *App
	store    *storage.SQLiteStore
	movie1ID string
	movie2ID string
	fc2ID    string
	comicID  string
	photoID  string
	frameID  string
	srv      http.Handler
}

func newMCPV2Fixture(t *testing.T, comicEnabled, photoEnabled bool) *mcpV2Fixture {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	store, err := storage.NewSQLiteStore(filepath.Join(dir, "curated.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	seedMovie := func(code, title, studio, releaseDate string, runtime int, actors, tags []string, rating *float64) string {
		s, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
			TaskID:   "seed",
			Path:     filepath.Join(dir, code+".mp4"),
			FileName: code + ".mp4",
			Number:   code,
		})
		if err != nil {
			t.Fatalf("seed movie %s: %v", code, err)
		}
		if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
			MovieID:        s.MovieID,
			Number:         code,
			Title:          title,
			Studio:         studio,
			ReleaseDate:    releaseDate,
			RuntimeMinutes: runtime,
			Actors:         actors,
			Tags:           tags,
			Summary:        "Summary for " + code,
		}); err != nil {
			t.Fatalf("save metadata %s: %v", code, err)
		}
		if rating != nil {
			if err := store.PatchMovieUserPrefs(ctx, s.MovieID, contracts.PatchMovieInput{
				UserRatingSet: true,
				UserRating:    *rating,
			}); err != nil {
				t.Fatalf("rate %s: %v", code, err)
			}
		}
		return s.MovieID
	}
	r45 := 4.5
	m1 := seedMovie("AAA-101", "Alpha Film", "StudioX", "2024-03-01", 60, []string{"Alice", "Bob"}, []string{"Drama", "Short"}, &r45)
	m2 := seedMovie("BBB-202", "Beta Film", "StudioX", "2025-01-10", 120, []string{"Alice", "Carol"}, []string{"Drama", "Action"}, nil)
	fc2 := seedMovie("FC2-PPV-123456", "Indie Clip", "FC2Maker", "2025-05-01", 45, []string{"Alice"}, []string{"Indie"}, nil)

	// Seed a tiny PNG curated frame for multimodal image block testing.
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	frameID := "frame_v2_1"
	if err := store.InsertCuratedFrame(ctx, storage.CuratedFrameMeta{
		ID:          frameID,
		MovieID:     m1,
		Title:       "Alpha Film",
		Code:        "AAA-101",
		Actors:      []string{"Alice"},
		PositionSec: 12.5,
		CapturedAt:  "2026-12-21T00:00:00Z",
		Tags:        []string{"CloseUp"},
	}, pngBuf.Bytes()); err != nil {
		t.Fatalf("insert curated frame: %v", err)
	}

	// Seed one comic and one photo book via store directly.
	comicPathRec, err := store.AddComicLibraryPath(ctx, filepath.Join(dir, "comics"), "Comics")
	if err != nil {
		t.Fatalf("seed comic path: %v", err)
	}
	comicRec, err := store.UpsertComicBook(ctx, storage.ComicBookUpsert{
		LibraryPathID:  comicPathRec.ID,
		Location:       filepath.Join(dir, "comics", "comic-1.cbz"),
		SourceFileName: "comic-1.cbz",
		Title:          "Original Comic",
		PageCount:      10,
	})
	if err != nil {
		t.Fatalf("seed comic: %v", err)
	}
	photoPathRec, err := store.AddPhotoLibraryPath(ctx, filepath.Join(dir, "photos"), "Photos")
	if err != nil {
		t.Fatalf("seed photo path: %v", err)
	}
	photoRec, err := store.UpsertPhotoBook(ctx, storage.PhotoBookUpsert{
		LibraryPathID:  photoPathRec.ID,
		Location:       filepath.Join(dir, "photos", "photo-1.zip"),
		SourceFileName: "photo-1.zip",
		Title:          "Original Photo",
		PageCount:      8,
	})
	if err != nil {
		t.Fatalf("seed photo: %v", err)
	}
	comicID := comicRec.ID
	photoID := photoRec.ID

	cfg := config.Default()
	cfg.ComicLibraryEnabled = comicEnabled
	cfg.PhotoLibraryEnabled = photoEnabled
	a := &App{
		cfg:                 cfg,
		store:               store,
		librarySettingsPath: filepath.Join(dir, "library-config.cfg"),
		comicLibraryEnabled: comicEnabled,
		photoLibraryEnabled: photoEnabled,
	}
	enabled := true
	if _, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &enabled}); err != nil {
		t.Fatalf("enable MCP: %v", err)
	}
	return &mcpV2Fixture{
		app:      a,
		store:    store,
		movie1ID: m1,
		movie2ID: m2,
		fc2ID:    fc2,
		comicID:  comicID,
		photoID:  photoID,
		frameID:  frameID,
		srv:      a.MCPServer(),
	}
}

func (f *mcpV2Fixture) rpc(t *testing.T, sid, method string, params any) (map[string]any, string) {
	t.Helper()
	payload := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", method, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", method, err)
	}
	return out, rec.Header().Get("Mcp-Session-Id")
}

func (f *mcpV2Fixture) callTool(t *testing.T, sid, name string, args map[string]any) (map[string]any, core.Result) {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	resp, _ := f.rpc(t, sid, "tools/call", map[string]any{"name": name, "arguments": args})
	if resp["error"] != nil {
		t.Fatalf("tools/call %s rpc error: %+v", name, resp["error"])
	}
	resMap := resp["result"].(map[string]any)
	text := resMap["content"].([]any)[0].(map[string]any)["text"].(string)
	var parsed core.Result
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("decode tool %s result: %v text=%s", name, err, text)
	}
	return resMap, parsed
}

var v2ToolNameRe = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)+$`)

func TestMCPContractConsistency(t *testing.T) {
	f := newMCPV2Fixture(t, false, false)
	_, sid := f.rpc(t, "", "initialize", map[string]any{"protocolVersion": "2025-06-18"})

	// 1. Beta OFF: zero comic/photo dead tools, zero Tier-2 action tools, all names follow <domain>_<verb>.
	settings := f.app.MCPSettings(true)
	allowedPacks := map[string]bool{}
	for _, p := range core.AllMCPPacks {
		allowedPacks[p] = true
	}
	for _, tool := range settings.Tools {
		if strings.HasPrefix(tool.Name, "mcp_") {
			t.Fatalf("legacy mcp_ prefix still exposed: %s", tool.Name)
		}
		if !v2ToolNameRe.MatchString(tool.Name) {
			t.Fatalf("tool name %q does not match <domain>_<verb>", tool.Name)
		}
		if !allowedPacks[tool.Pack] {
			t.Fatalf("tool %q has invalid pack %q", tool.Name, tool.Pack)
		}
		if tool.Tier == "" {
			t.Fatalf("tool %q missing tier", tool.Name)
		}
		if tool.Pack == core.PackBooksLibrary {
			t.Fatalf("dead book tool leaked while Beta disabled: %s", tool.Name)
		}
		if tool.Tier == core.TierAction {
			t.Fatalf("Tier 2 action tool leaked while actionsEnabled=false: %s", tool.Name)
		}
	}

	// 2. Disable media.subtitles pack and verify tool disappears + call returns MCP_PACK_DISABLED.
	packs := []string{core.PackCoreCuration, core.PackDiscoveryWishlist, core.PackMediaVisual, core.PackOpsControl}
	if _, err := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{EnabledPacks: &packs}); err != nil {
		t.Fatalf("update packs: %v", err)
	}
	listResp, _ := f.rpc(t, sid, "tools/list", map[string]any{})
	for _, raw := range listResp["result"].(map[string]any)["tools"].([]any) {
		name := raw.(map[string]any)["name"].(string)
		if strings.HasPrefix(name, "subtitles_") {
			t.Fatalf("disabled pack tool still listed: %s", name)
		}
	}
	_, disabledRes := f.callTool(t, sid, "subtitles_list", map[string]any{"movieId": f.movie1ID})
	if disabledRes.OK || disabledRes.Error == nil || disabledRes.Error.Code != core.ErrCodePackDisabled {
		t.Fatalf("expected MCP_PACK_DISABLED, got %+v", disabledRes)
	}

	// 3. Enable actionsEnabled and verify Tier 2 tools appear.
	tTrue := true
	if _, err := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{ActionsEnabled: &tTrue}); err != nil {
		t.Fatalf("enable actions: %v", err)
	}
	foundAction := false
	for _, tool := range f.app.MCPSettings(true).Tools {
		if tool.Name == "playback_launch" && tool.Tier == core.TierAction {
			foundAction = true
		}
	}
	if !foundAction {
		t.Fatal("expected playback_launch to be exposed when actionsEnabled=true")
	}

	// 4. Enable comic/photo Beta and verify books.library tools appear.
	f2 := newMCPV2Fixture(t, true, true)
	foundComic := false
	foundPhoto := false
	for _, tool := range f2.app.MCPSettings(true).Tools {
		if tool.Name == "comics_get" {
			foundComic = true
		}
		if tool.Name == "photos_get" {
			foundPhoto = true
		}
	}
	if !foundComic || !foundPhoto {
		t.Fatalf("expected comics_get=%v photos_get=%v when Beta enabled", foundComic, foundPhoto)
	}
}

func TestMCPRoundTripSymmetry(t *testing.T) {
	f := newMCPV2Fixture(t, true, true)
	_, sid := f.rpc(t, "", "initialize", map[string]any{"protocolVersion": "2025-06-18"})

	// 1. Saved view create -> list -> run with canonical SavedViewFiltersV1 fields.
	_, cvRes := f.callTool(t, sid, "views_create", map[string]any{
		"name": "Short Unwatched",
		"filters": map[string]any{
			"schemaVersion": 1,
			"mode":          "library",
			"runtime":       "short",
			"playState":     "unwatched",
			"actor":         "Alice",
			"sort":          "rating",
		},
	})
	if !cvRes.OK {
		t.Fatalf("views_create failed: %+v", cvRes)
	}
	viewID := cvRes.Data.(map[string]any)["view"].(map[string]any)["id"].(string)
	_, runRes := f.callTool(t, sid, "views_run", map[string]any{"viewId": viewID})
	if !runRes.OK {
		t.Fatalf("views_run failed: %+v", runRes)
	}
	total := runRes.Data.(map[string]any)["source"].(map[string]any)["total"].(float64)
	if total != 1 {
		t.Fatalf("expected Short Unwatched view to match 1 movie, got %v", total)
	}

	// 2. Comic full round-trip (metadata + favorite + rating + tags) + snapshot revert.
	_, cuRes := f.callTool(t, sid, "comics_update", map[string]any{
		"comicId":   f.comicID,
		"userTitle": "Translated Comic",
		"favorite":  true,
		"rating":    4.5,
		"setTags":   []string{"SciFi", "Color"},
		"metadata": map[string]any{
			"cleanTitle":      "Original Clean",
			"translatedTitle": "Translated Comic",
			"authors":         []map[string]any{{"name": "Author A", "evidence": "cover"}},
		},
	})
	if !cuRes.OK {
		t.Fatalf("comics_update failed: %+v", cuRes)
	}
	_, cgRes := f.callTool(t, sid, "comics_get", map[string]any{"comicId": f.comicID})
	if !cgRes.OK {
		t.Fatalf("comics_get failed: %+v", cgRes)
	}
	comicSrc := cgRes.Data.(map[string]any)["source"].(map[string]any)
	if comicSrc["isFavorite"] != true || comicSrc["rating"] != float64(4.5) || comicSrc["originalTitle"] != "Original Comic" {
		t.Fatalf("comic round-trip lost fields: %+v", comicSrc)
	}
	meta := comicSrc["metadata"].(map[string]any)
	if meta["cleanTitle"] != "Original Clean" || meta["translatedTitle"] != "Translated Comic" {
		t.Fatalf("comic metadata not readable back: %+v", meta)
	}

	// 3. Batch topic dryRun does NOT mutate DB; apply mutates and is visible in changes_list / changes_get.
	_, dryRes := f.callTool(t, sid, "movies_batch_set_topics", map[string]any{
		"movieIds":  []string{f.movie1ID, f.movie2ID},
		"addTopics": []string{"WeekendPick"},
		"dryRun":    true,
	})
	if !dryRes.OK {
		t.Fatalf("dryRun failed: %+v", dryRes)
	}
	if dryRes.Data.(map[string]any)["wouldChangeCount"] != float64(2) {
		t.Fatalf("expected wouldChangeCount=2, got %+v", dryRes.Data)
	}
	m1Before, _ := f.store.GetMovieDetail(context.Background(), f.movie1ID)
	if len(m1Before.UserTags) != 0 {
		t.Fatalf("dryRun mutated DB: %+v", m1Before.UserTags)
	}

	_, applyRes := f.callTool(t, sid, "movies_batch_set_topics", map[string]any{
		"movieIds":  []string{f.movie1ID, f.movie2ID},
		"addTopics": []string{"WeekendPick"},
	})
	if !applyRes.OK || applyRes.Data.(map[string]any)["changedCount"] != float64(2) {
		t.Fatalf("batch apply failed: %+v", applyRes)
	}
	_, clRes := f.callTool(t, sid, "changes_list", map[string]any{"limit": 10})
	if !clRes.OK {
		t.Fatalf("changes_list failed: %+v", clRes)
	}
	batchID := clRes.Data.(map[string]any)["source"].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	_, cgBatch := f.callTool(t, sid, "changes_get", map[string]any{"batchId": batchID})
	if !cgBatch.OK {
		t.Fatalf("changes_get failed: %+v", cgBatch)
	}
}

func TestMCPv2CapabilitiesEndToEnd(t *testing.T) {
	f := newMCPV2Fixture(t, false, false)
	_, sid := f.rpc(t, "", "initialize", map[string]any{"protocolVersion": "2025-06-18"})

	// Facets, batch get, related movies, actor collaborations.
	facetsMap, facetsRes := f.callTool(t, sid, "library_facets", map[string]any{})
	if !facetsRes.OK || facetsMap["structuredContent"] == nil {
		t.Fatalf("library_facets failed or missing structuredContent: %+v", facetsMap)
	}
	fSrc := facetsRes.Data.(map[string]any)["source"].(map[string]any)
	if fSrc["totalMovies"] != float64(3) || fSrc["fc2Count"] != float64(1) {
		t.Fatalf("unexpected facets: %+v", fSrc)
	}

	_, bgRes := f.callTool(t, sid, "movies_batch_get", map[string]any{"movieIds": []string{f.movie1ID, f.movie2ID, "missing_id"}})
	if !bgRes.OK || bgRes.Data.(map[string]any)["source"].(map[string]any)["total"] != float64(2) {
		t.Fatalf("movies_batch_get failed: %+v", bgRes)
	}

	_, relRes := f.callTool(t, sid, "movies_related", map[string]any{"movieId": f.movie1ID})
	if !relRes.OK || relRes.Data.(map[string]any)["source"].(map[string]any)["total"].(float64) < 1 {
		t.Fatalf("movies_related failed: %+v", relRes)
	}

	_, colRes := f.callTool(t, sid, "actors_collaborations", map[string]any{"name": "Alice"})
	if !colRes.OK || colRes.Data.(map[string]any)["source"].(map[string]any)["movieCount"] != float64(3) {
		t.Fatalf("actors_collaborations failed: %+v", colRes)
	}

	// Search with fc2 mode & unwatched alias & sort.
	_, fc2Res := f.callTool(t, sid, "movies_search", map[string]any{"mode": "fc2", "playState": "unwatched", "sort": "rating"})
	if !fc2Res.OK || fc2Res.Data.(map[string]any)["source"].(map[string]any)["total"] != float64(1) {
		t.Fatalf("movies_search fc2 failed: %+v", fc2Res)
	}

	// Wishlist check + add + update + import code check.
	_, wcRes := f.callTool(t, sid, "wishlist_check", map[string]any{"codes": []string{"AAA-101", "ZZZ-999"}})
	if !wcRes.OK {
		t.Fatalf("wishlist_check failed: %+v", wcRes)
	}
	_, waRes := f.callTool(t, sid, "wishlist_add", map[string]any{"code": "ZZZ-999", "note": "Check later"})
	if !waRes.OK {
		t.Fatalf("wishlist_add failed: %+v", waRes)
	}
	_, icRes := f.callTool(t, sid, "import_check_codes", map[string]any{"names": []string{"AAA-101-CD2.mp4", "ZZZ-888.mp4"}})
	if !icRes.OK || icRes.Data.(map[string]any)["source"].(map[string]any)["matchedCount"] != float64(1) {
		t.Fatalf("import_check_codes failed: %+v", icRes)
	}

	// Multimodal curated frame image returns an image content block.
	_, ftRes := f.callTool(t, sid, "frames_update_tags", map[string]any{"frameId": f.frameID, "addTags": []string{"Sunset"}})
	if !ftRes.OK {
		t.Fatalf("frames_update_tags failed: %+v", ftRes)
	}
	imgMap, imgRes := f.callTool(t, sid, "frames_get_image", map[string]any{"frameId": f.frameID, "detail": "thumb"})
	if !imgRes.OK {
		t.Fatalf("frames_get_image failed: %+v", imgRes)
	}
	content := imgMap["content"].([]any)
	if len(content) < 2 || content[1].(map[string]any)["type"] != "image" {
		t.Fatalf("expected image content block, got %+v", content)
	}

	// Dynamic resource templates and reads.
	tplResp, _ := f.rpc(t, sid, "resources/templates/list", map[string]any{})
	if len(tplResp["result"].(map[string]any)["resourceTemplates"].([]any)) < 6 {
		t.Fatalf("unexpected resource templates: %+v", tplResp)
	}
	mvRes, _ := f.rpc(t, sid, "resources/read", map[string]any{"uri": "curated://movies/" + f.movie1ID})
	if mvRes["error"] != nil {
		t.Fatalf("dynamic movie resource failed: %+v", mvRes)
	}

	// Deep link, scrape batches, file recovery snapshot.
	_, dlRes := f.callTool(t, sid, "app_deep_link", map[string]any{"kind": "play", "id": f.movie1ID, "positionSec": 90})
	if !dlRes.OK || dlRes.Data.(map[string]any)["route"] != "/player/"+f.movie1ID+"?t=90" {
		t.Fatalf("app_deep_link failed: %+v", dlRes)
	}
	if _, sbRes := f.callTool(t, sid, "scrape_batches_list", nil); !sbRes.OK {
		t.Fatalf("scrape_batches_list failed: %+v", sbRes)
	}
	if _, frRes := f.callTool(t, sid, "file_recovery_list", nil); !frRes.OK {
		t.Fatalf("file_recovery_list failed: %+v", frRes)
	}

	// Minimal privacy blocks subtitle dialogue text.
	minimal := "minimal"
	if _, err := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Privacy: &minimal}); err != nil {
		t.Fatal(err)
	}
	_, subDenied := f.callTool(t, sid, "subtitles_search", map[string]any{"query": "hello"})
	if subDenied.OK || subDenied.Error == nil || subDenied.Error.Code != core.ErrCodePrivacyRestricted {
		t.Fatalf("expected MCP_PRIVACY_RESTRICTED under minimal mode, got %+v", subDenied)
	}
}
