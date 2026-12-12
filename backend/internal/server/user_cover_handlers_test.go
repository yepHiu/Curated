package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

// TestUserCover_RefreshDoesNotReplaceAndRestoreReturnsScraped 覆盖设置、刮削刷新和恢复。
func TestUserCover_RefreshDoesNotReplaceAndRestoreReturnsScraped(t *testing.T) {
	h, store, cacheDir := newUserCoverTestHandler(t)
	ctx := context.Background()
	movieID := insertUserCoverMovie(t, store, "ABC-123")
	otherMovieID := insertUserCoverMovie(t, store, "OTHER-1")
	scraped := solidPNG(t, 120, 80, color.RGBA{G: 180, A: 255})
	replaced := solidPNG(t, 120, 80, color.RGBA{R: 180, A: 255})
	thumb := solidPNG(t, 40, 60, color.RGBA{B: 200, A: 255})
	scrapedPath := filepath.Join(cacheDir, "scraped-cover.png")
	replacedPath := filepath.Join(cacheDir, "refreshed-cover.png")
	thumbPath := filepath.Join(cacheDir, "scraped-thumb.png")
	for path, blob := range map[string][]byte{scrapedPath: scraped, replacedPath: replaced, thumbPath: thumb} {
		if err := os.WriteFile(path, blob, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const coverURL = "https://example.test/cover.jpg"
	const thumbURL = "https://example.test/thumb.jpg"
	if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
		MovieID: movieID, Number: "ABC-123", Title: "ABC-123", Studio: "Studio",
		CoverURL: coverURL, ThumbURL: thumbURL,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateMediaAssetLocalPath(ctx, movieID, "cover", coverURL, scrapedPath); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateMediaAssetLocalPath(ctx, movieID, "thumb", thumbURL, thumbPath); err != nil {
		t.Fatal(err)
	}
	frame := solidPNG(t, 300, 450, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	other := solidPNG(t, 80, 80, color.RGBA{R: 255, A: 255})
	insertUserCoverFrame(t, store, "frame-a", movieID, "file-a", frame)
	insertUserCoverFrame(t, store, "frame-b", movieID, "file-b", other)
	insertUserCoverFrame(t, store, "frame-other", otherMovieID, "file-other", other)
	moviePath := "/api/library/movies/" + movieID

	foreign := postUserCoverJSON(t, h, moviePath+"/user-cover", map[string]any{
		"sourceKind": "single_frame",
		"frameId":    "frame-other",
		"crop":       map[string]float64{"x": 0, "y": 0, "width": 1, "height": 1},
	})
	if foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign frame status = %d, want 404", foreign.Code)
	}

	invalid := postUserCoverJSON(t, h, moviePath+"/user-cover", map[string]any{
		"sourceKind": "single_frame",
		"frameId":    "frame-b",
		"crop":       map[string]float64{"x": 0, "y": 0, "width": 1, "height": 1},
	})
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("square crop status = %d, want 400", invalid.Code)
	}

	saved := postUserCoverJSON(t, h, moviePath+"/user-cover", map[string]any{
		"sourceKind": "single_frame",
		"frameId":    "frame-a",
		"crop":       map[string]float64{"x": 0, "y": 0, "width": 1, "height": 1},
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("set cover status = %d body %s", saved.Code, saved.Body)
	}
	var detail contracts.MovieDetailDTO
	if err := json.Unmarshal(saved.Body, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.UserCover == nil || detail.UserCover.SourceKind != "single_frame" {
		t.Fatalf("user cover = %+v", detail.UserCover)
	}
	if detail.CoverURL == "" || detail.ThumbURL == "" {
		t.Fatalf("poster urls missing: cover %q thumb %q", detail.CoverURL, detail.ThumbURL)
	}
	if got := getUserCoverBytes(t, h, moviePath+"/asset/cover"); !bytes.Equal(got, frame) {
		t.Fatal("detail cover should be the original curated frame")
	}
	assertTwoByThreeJPEG(t, getUserCoverBytes(t, h, moviePath+"/asset/thumb"))

	if err := store.UpdateMediaAssetLocalPath(ctx, movieID, "cover", coverURL, replacedPath); err != nil {
		t.Fatal(err)
	}
	if got := getUserCoverBytes(t, h, moviePath+"/asset/cover"); !bytes.Equal(got, frame) {
		t.Fatal("metadata refresh changed the user cover")
	}

	preview := postUserCoverJSON(t, h, moviePath+"/user-cover/preview", map[string]any{
		"canvasWidth":  200,
		"canvasHeight": 300,
		"items": []map[string]any{
			{"frameId": "frame-a", "x": 0, "y": 0, "width": 100, "height": 150, "z": 1},
			{"frameId": "frame-b", "x": 100, "y": 0, "width": 100, "height": 150, "z": 2},
		},
	})
	if preview.Code != http.StatusOK {
		t.Fatalf("preview status = %d body %s", preview.Code, preview.Body)
	}
	var previewDTO contracts.UserCoverPreviewDTO
	if err := json.Unmarshal(preview.Body, &previewDTO); err != nil {
		t.Fatal(err)
	}
	previewBytes := getUserCoverBytes(t, h, previewDTO.ImagePath)
	if usercoverContentType(previewBytes) != "image/jpeg" {
		t.Fatal("baked preview should be a jpeg")
	}
	composed := postUserCoverJSON(t, h, moviePath+"/user-cover", map[string]any{
		"sourceKind":   "composition",
		"previewToken": previewDTO.PreviewToken,
		"crop":         map[string]float64{"x": 0, "y": 0, "width": 1, "height": 1},
	})
	if composed.Code != http.StatusOK {
		t.Fatalf("composition status = %d body %s", composed.Code, composed.Body)
	}
	if got := getUserCoverBytes(t, h, moviePath+"/asset/cover"); bytes.Equal(got, frame) || usercoverContentType(got) != "image/jpeg" {
		t.Fatal("detail image should be the baked composition")
	}
	assertTwoByThreeJPEG(t, getUserCoverBytes(t, h, moviePath+"/asset/thumb"))

	restored := deleteUserCover(t, h, moviePath+"/user-cover")
	if restored.Code != http.StatusOK {
		t.Fatalf("restore status = %d body %s", restored.Code, restored.Body)
	}
	var restoredDetail contracts.MovieDetailDTO
	if err := json.Unmarshal(restored.Body, &restoredDetail); err != nil {
		t.Fatal(err)
	}
	if restoredDetail.UserCover != nil {
		t.Fatal("restored detail still has a user cover")
	}
	if got := getUserCoverBytes(t, h, moviePath+"/asset/cover"); !bytes.Equal(got, replaced) {
		t.Fatal("restore should serve the refreshed scraped cover")
	}
}

// newUserCoverTestHandler 准备带缓存目录的测试服务。
func newUserCoverTestHandler(t *testing.T) (*Handler, *storage.SQLiteStore, string) {
	t.Helper()
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewSQLiteStore(filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{Cfg: config.Config{CacheDir: cacheDir}, Logger: zap.NewNop(), Store: store})
	// Finish background variants before closing SQLite and removing the cache.
	t.Cleanup(h.movieImages.Wait)
	return h, store, cacheDir
}

// insertUserCoverMovie 通过扫描入库创建作品，并返回实际作品 ID。
func insertUserCoverMovie(t *testing.T, store *storage.SQLiteStore, code string) string {
	t.Helper()
	videoPath := filepath.Join(t.TempDir(), code+".mp4")
	if err := os.WriteFile(videoPath, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	outcome, err := store.PersistScanMovie(context.Background(), contracts.ScanFileResultDTO{
		TaskID: "task-" + code, Path: videoPath, FileName: code + ".mp4", Number: code,
	})
	if err != nil {
		t.Fatal(err)
	}
	return outcome.MovieID
}

// insertUserCoverFrame 插入一张属于指定分片的萃取帧。
func insertUserCoverFrame(t *testing.T, store *storage.SQLiteStore, id, movieID, fileID string, blob []byte) {
	t.Helper()
	if err := store.InsertCuratedFrame(context.Background(), storage.CuratedFrameMeta{
		ID: id, MovieID: movieID, FileID: fileID, Title: "frame", Code: "ABC-123",
		Actors: []string{}, PositionSec: 1, CapturedAt: "2026-12-01T00:00:00Z", Tags: []string{},
	}, blob); err != nil {
		t.Fatal(err)
	}
}

type userCoverResponse struct {
	Code int
	Body []byte
}

// postUserCoverJSON 发送封面 JSON 请求。
func postUserCoverJSON(t *testing.T, h *Handler, path string, body any) userCoverResponse {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	response, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatal(err)
	}
	return userCoverResponse{Code: rr.Code, Body: response}
}

// deleteUserCover 调用恢复刮削封面。
func deleteUserCover(t *testing.T, h *Handler, path string) userCoverResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	response, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Fatal(err)
	}
	return userCoverResponse{Code: rr.Code, Body: response}
}

// getUserCoverBytes 读取封面或预览图片字节。
func getUserCoverBytes(t *testing.T, h *Handler, path string) []byte {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body %s", path, rr.Code, rr.Body.String())
	}
	return rr.Body.Bytes()
}

// assertTwoByThreeJPEG 确认墙卡图是接近 2:3 的 JPEG。
func assertTwoByThreeJPEG(t *testing.T, blob []byte) {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(blob))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" {
		t.Fatalf("wall format = %s", format)
	}
	ratio := float64(img.Bounds().Dx()) / float64(img.Bounds().Dy())
	if ratio < 0.64 || ratio > 0.70 {
		t.Fatalf("wall ratio = %f", ratio)
	}
}

// usercoverContentType 用文件头判断测试图片类型。
func usercoverContentType(blob []byte) string {
	if len(blob) >= 3 && blob[0] == 0xff && blob[1] == 0xd8 {
		return "image/jpeg"
	}
	if len(blob) >= 4 && bytes.Equal(blob[:4], []byte{0x89, 'P', 'N', 'G'}) {
		return "image/png"
	}
	return "unknown"
}

// solidPNG 生成一张纯色 PNG。
func solidPNG(t *testing.T, width, height int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUserCoverIndependentWallLayout(t *testing.T) {
	h, store, _ := newUserCoverTestHandler(t)
	movieID := insertUserCoverMovie(t, store, "FC2-123456")
	path := "/api/library/movies/" + movieID
	request := contracts.PreviewUserCoverRequest{CanvasWidth: 300, CanvasHeight: 225}
	colors := []color.RGBA{{R: 200, A: 255}, {G: 200, A: 255}, {B: 200, A: 255}}
	for i, c := range colors {
		id := []string{"red", "green", "blue"}[i]
		insertUserCoverFrame(t, store, id, movieID, "file-a", solidPNG(t, 160, 90, c))
		request.Items = append(request.Items, contracts.UserCoverLayoutItem{FrameID: id, X: i * 100, Width: 100, Height: 225})
		request.WallItems = append(request.WallItems, contracts.UserCoverLayoutItem{FrameID: id, Y: (2 - i) * 400, Width: 800, Height: 400})
	}
	resp := postUserCoverJSON(t, h, path+"/user-cover/preview", request)
	var preview contracts.UserCoverPreviewDTO
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body, &preview) != nil {
		t.Fatalf("preview failed: %s", resp.Body)
	}
	save := postUserCoverJSON(t, h, path+"/user-cover", contracts.SetUserCoverRequest{SourceKind: "composition", PreviewToken: preview.PreviewToken, Crop: contracts.UserCoverCrop{Width: 1, Height: 1}})
	if save.Code != http.StatusOK {
		t.Fatalf("save failed: %s", save.Body)
	}
	for _, kind := range []string{"cover", "thumb"} {
		img, _, err := image.Decode(bytes.NewReader(getUserCoverBytes(t, h, path+"/asset/"+kind)))
		if err != nil {
			t.Fatal(err)
		}
		width, height := 300, 225
		if kind == "thumb" {
			width, height = 800, 1200
		}
		if img.Bounds() != image.Rect(0, 0, width, height) {
			t.Fatalf("wrong %s size: %v", kind, img.Bounds())
		}
		for i := range colors {
			x, y := i*100+50, 100
			if kind == "thumb" {
				x, y = 400, (2-i)*400+200
			}
			r, g, b, _ := img.At(x, y).RGBA()
			if []uint32{r, g, b}[i]>>8 < 190 {
				t.Errorf("%s lost frame %d at %d,%d", kind, i, x, y)
			}
		}
	}
	request.WallItems[0].FrameID = request.WallItems[1].FrameID
	if result := postUserCoverJSON(t, h, path+"/user-cover/preview", request); result.Code != http.StatusBadRequest {
		t.Fatalf("duplicate wall frame status %d", result.Code)
	}
}
